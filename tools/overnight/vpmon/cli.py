"""Command line interface: preflight, run, cleanup, verify."""

from __future__ import annotations

import argparse
import json
import signal
import sys
from pathlib import Path

from . import __version__
from .cleanup import execute_cleanup, plan_cleanup
from .duration import (DEFAULT_DURATION_SECONDS, DURATION_PRESETS, DurationError,
                       format_duration, parse_duration)
from .storage import (DEFAULT_BASE_DIR, create_timestamped_dir, ensure_storage,
                      windows_to_wsl)
from .events import EventRecorder, iso, read_events, utc_now
from .harness import HarnessError, HarnessPaths, verify as verify_harness
from .package import build_manifest, finalize_package, scan_package
from .probes import ProbeError, SocksEndpoint, check_endpoint_reachable, run_probe
from .redact import sanitize_obj
from .report import build_report
from .router import ReadSession, Router, RouterUnavailable, Ssh, Ubus
from .runner import Config, Runner, cleanup_work_dir, read_probes, write_json

DEFAULT_ENDPOINTS = ("https://api.ipify.org", "https://ifconfig.me/ip")

# Cleanup needs exactly one write method; the observation session never has it.
CLEANUP_METHODS = (("vpnmanager.subscriptions", "remove"),)


class OptionError(Exception):
    """A command option is missing or inconsistent."""


def _common(sp: argparse.ArgumentParser) -> None:
    sp.add_argument("--ssh-target", default="ax3000t", help="SSH host or alias of the router")
    sp.add_argument("--process-mode", choices=("vpnmand", "harness"), default="vpnmand",
                    help="process owner to observe: product vpnmand (default) or vpmtestctl harness")
    sp.add_argument("--harness-state", help="harness state file (required with --process-mode harness)")
    sp.add_argument("--harness-pid",
                    help="ProcessManager PID file with the Xray child PID (required with harness mode)")
    sp.add_argument("--harness-lock", help="ProcessManager lock path (required with harness mode)")
    sp.add_argument("--harness-config", help="test configuration passed to the harness")
    sp.add_argument("--harness-runtime", help="harness runtime directory")
    sp.add_argument("--xray-binary", default="/usr/bin/xray",
                    help="expected managed Xray binary path")
    sp.add_argument("--ssh", default="ssh", help="SSH client binary")
    sp.add_argument("--out", default=DEFAULT_BASE_DIR, help="evidence base/output directory")
    sp.add_argument("--socks", default="127.0.0.1:1080",
                    help="loopback SOCKS5 endpoint of the test overlay (HOST:PORT)")
    sp.add_argument("--endpoint", action="append", dest="endpoints",
                    help="HTTPS control endpoint (repeatable)")
    sp.add_argument("--timeout", type=float, default=20.0, help="probe timeout in seconds")
    sp.add_argument("--status-interval", type=float, default=15.0)
    sp.add_argument("--probe-interval", type=float, default=60.0)
    sp.add_argument("--snapshot-interval", type=float, default=600.0)
    sp.add_argument("--heartbeat-interval", type=float, default=300.0)
    sp.add_argument("--retries", type=int, default=3)
    sp.add_argument("--marker", default="vpmon-", help="test marker for cleanup")
    sp.add_argument("--curl", default="curl", help="curl binary with SOCKS5h support")
    sp.add_argument("--config", help="JSON file with option defaults")


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="vpmon",
        description="Overnight VPN tunnel integration test runner (test-only tooling).",
    )
    parser.add_argument("--version", action="version", version=f"vpmon {__version__}")
    sub = parser.add_subparsers(dest="command", required=True)

    pre = sub.add_parser("preflight", help="check the environment and write the baseline")
    _common(pre)
    pre.add_argument("--no-probe", action="store_true", help="skip the test probe")

    run = sub.add_parser("run", help="run the overnight test")
    _common(run)
    run.add_argument("--duration", help="test duration, e.g. 5m, 30m, 1h, 3h, 6h, 10h, 12h, 24h, or seconds")
    run.add_argument("--no-timestamp", action="store_true",
                     help="use --out directly instead of creating a timestamped run directory")
    run.add_argument("--yes", action="store_true", help="skip the interactive confirmation")
    run.add_argument("--skip-preflight", action="store_true")

    clean = sub.add_parser("cleanup", help="remove only marked test-created objects")
    _common(clean)
    clean.add_argument("--yes", action="store_true", help="execute the plan")

    verify = sub.add_parser("verify", help="scan an existing evidence directory")
    verify.add_argument("--out", default="overnight-evidence")
    return parser


def _apply_config_file(argv: list[str]) -> list[str]:
    """Load --config defaults before the main parse."""
    if "--config" not in argv:
        return argv
    index = argv.index("--config")
    if index + 1 >= len(argv):
        return argv
    path = Path(argv[index + 1])
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        raise SystemExit(f"cannot read config file {path}: {exc}")
    if not isinstance(data, dict):
        raise SystemExit(f"config file {path} must contain a JSON object")
    _CONFIG_DEFAULTS.update(data)
    return argv


_CONFIG_DEFAULTS: dict = {}


def _config_from_args(args: argparse.Namespace) -> Config:
    endpoints = list(args.endpoints or DEFAULT_ENDPOINTS)
    harness = None
    if args.process_mode == "harness":
        missing = [
            name for name, value in (
                ("--harness-state", args.harness_state),
                ("--harness-pid", args.harness_pid),
                ("--harness-lock", args.harness_lock),
                ("--harness-config", args.harness_config),
                ("--harness-runtime", args.harness_runtime),
            ) if not value
        ]
        if missing:
            raise OptionError(
                "harness mode requires " + ", ".join(missing)
            )
        harness = HarnessPaths(
            state=args.harness_state,
            pid_file=args.harness_pid,
            lock=args.harness_lock,
            config=args.harness_config,
            runtime=args.harness_runtime,
            xray_binary=args.xray_binary,
        )
    duration_seconds = 0.0
    if getattr(args, "duration", None):
        try:
            duration_seconds = float(parse_duration(args.duration))
        except (DurationError, ValueError) as exc:
            raise OptionError(str(exc))
    return Config(
        out_dir=windows_to_wsl(args.out),
        duration=duration_seconds,
        socks=SocksEndpoint.parse(args.socks),
        endpoints=endpoints,
        status_interval=args.status_interval,
        probe_interval=args.probe_interval,
        snapshot_interval=args.snapshot_interval,
        heartbeat_interval=args.heartbeat_interval,
        probe_timeout=args.timeout,
        max_retries=args.retries,
        curl=args.curl,
        marker=args.marker,
        process_mode=args.process_mode,
        harness=harness,
    )


def _config_dict(config: Config) -> dict:
    return {
        "version": config.version,
        "process_mode": config.process_mode,
        "harness": config.harness.as_dict() if config.harness else None,
        "socks": config.socks.label(),
        "endpoints": list(config.endpoints),
        "status_interval": config.status_interval,
        "probe_interval": config.probe_interval,
        "snapshot_interval": config.snapshot_interval,
        "duration": config.duration,
    }


def _collect_build(router: Router) -> dict:
    info: dict = {}
    commands = {
        "vpnmand_version": "/usr/sbin/vpnmand -version 2>&1 | head -n 1",
        "xray_version": "/usr/bin/xray version 2>&1 | head -n 1",
        "test_manifest": "cat /etc/vpnmanager-test/manifest.json 2>/dev/null",
    }
    for key, command in commands.items():
        try:
            info[key] = router.shell(command, timeout=15).strip()
        except RouterUnavailable:
            info[key] = ""
    build: dict = {}
    raw = info.get("test_manifest") or ""
    if raw.startswith("{"):
        try:
            document = json.loads(raw)
            build["build_id"] = document.get("build_id") or document.get("build", {}).get("id")
            build["source_commit"] = document.get("source_commit")
        except json.JSONDecodeError:
            pass
    build["vpnmand_version"] = info.get("vpnmand_version", "")
    build["xray_version"] = info.get("xray_version", "")
    return build


def _preflight(router: Router, config: Config, probe: bool = True) -> dict:
    checks: dict = {}
    try:
        identity = router.identity()
        checks["router_reachable"] = True
    except RouterUnavailable as exc:
        return {"ok": False, "checks": {"router_reachable": False, "kind": exc.kind},
                "identity": {}, "build": {}}
    checks["identity"] = identity
    build = _collect_build(router)

    try:
        status = router.status()
    except RouterUnavailable as exc:
        return {"ok": False, "checks": {"daemon_reachable": False, "kind": exc.kind},
                "identity": identity, "build": build}
    checks["daemon_reachable"] = True
    checks["daemon_state"] = status.get("state")
    checks["process_mode"] = config.process_mode
    process = status.get("process") or {}
    checks["product_xray_running"] = bool(process.get("running"))

    if config.process_mode == "vpnmand":
        checks["xray_running"] = bool(process.get("running"))
        checks["xray_pid"] = process.get("pid")
        listener = router.listener_pid(config.socks.port)
        checks["socks_listener"] = list(listener) if listener else None
        checks["socks_owner_matches"] = bool(
            listener and process.get("running")
            and int(listener[0]) == int(process.get("pid") or -1)
        )
    else:
        checks["xray_running"] = False
        checks["xray_pid"] = 0
        try:
            harness_identity = verify_harness(
                router, config.harness, config.socks.port, status
            )
            checks["harness_ok"] = True
            checks["harness"] = harness_identity.as_dict()
            checks["socks_listener"] = [
                harness_identity.listener_address, harness_identity.xray_pid, "xray"
            ]
            checks["socks_owner_matches"] = True
        except HarnessError as exc:
            checks["harness_ok"] = False
            checks["harness_error"] = {"kind": exc.kind, "detail": str(exc)[:200]}
            checks["socks_owner_matches"] = False
            checks["socks_listener"] = None

    checks["socks_reachable_from_wsl"] = check_endpoint_reachable(
        config.socks.host, config.socks.port
    )

    try:
        checks["servers"] = len(router.servers())
        checks["subscriptions"] = len(router.subscriptions())
        checks["autoupdate"] = router.autoupdate()
        checks["strategy"] = router.strategy()
    except RouterUnavailable as exc:
        checks["api_read_error"] = exc.kind

    probes = []
    if probe:
        for endpoint in config.endpoints:
            outcome = run_probe(
                config.curl, config.socks, endpoint, config.probe_timeout, config.out_dir
            )
            probes.append(
                {
                    "endpoint": outcome.endpoint,
                    "ok": outcome.ok,
                    "category": outcome.category,
                    "http_status": outcome.http_status,
                    "latency_ms": outcome.latency_ms,
                }
            )
    checks["probes"] = probes

    mandatory = [
        checks.get("daemon_reachable"),
        checks.get("socks_owner_matches"),
        checks.get("socks_reachable_from_wsl"),
    ]
    if config.process_mode == "vpnmand":
        mandatory.append(checks.get("xray_running"))
    else:
        mandatory.append(checks.get("harness_ok"))
    if probe:
        mandatory.append(any(item["ok"] for item in probes))
    return {
        "ok": all(mandatory),
        "checks": checks,
        "identity": identity,
        "build": build,
    }


def _baseline(router: Router) -> dict:
    return {
        "captured_at": iso(utc_now()),
        "subscriptions": [str(item.get("id")) for item in router.subscriptions()],
        "servers": [str(item.get("id")) for item in router.servers()],
        "profiles": [
            str(item.get("id")) for item in (router.profiles().get("items") or [])
            if isinstance(item, dict)
        ],
    }


def _install_signals(runner: Runner) -> None:
    def handler(signum, _frame):
        if runner.summary.stopped_by:
            print("vpmon: finishing the current operation, please wait", file=sys.stderr)
            return
        runner.request_stop("sigint" if signum == signal.SIGINT else "sigterm")

    signal.signal(signal.SIGINT, handler)
    signal.signal(signal.SIGTERM, handler)


def _command_preflight(args: argparse.Namespace, router: Router) -> int:
    config = _config_from_args(args)
    result = _preflight(router, config, probe=not args.no_probe)
    if result["ok"]:
        baseline = _baseline(router)
        write_json(config.out_dir / "baseline.json", baseline)
        result["baseline"] = baseline
    print(json.dumps(sanitize_obj(result), indent=2, sort_keys=True))
    return 0 if result["ok"] else 3


def _select_duration_interactive() -> int:
    print("Select test duration:")
    presets = list(DURATION_PRESETS.items())
    for index, (label, seconds) in enumerate(presets, 1):
        print(f"  {index}. {label} ({format_duration(seconds)})")
    print(f"  {len(presets) + 1}. custom (e.g. 90m, 2h30m, 5400)")
    print(f"Default: 10h ({format_duration(DEFAULT_DURATION_SECONDS)})")
    try:
        choice = input("Choice or duration: ").strip()
    except EOFError:
        choice = ""
    if not choice:
        return DEFAULT_DURATION_SECONDS
    if choice.isdigit() and 1 <= int(choice) <= len(presets) + 1:
        idx = int(choice)
        if idx <= len(presets):
            return presets[idx - 1][1]
        # custom: ask again
        try:
            custom = input("Custom duration: ").strip()
        except EOFError:
            custom = ""
        return parse_duration(custom or "10h")
    return parse_duration(choice)


def _command_run(args: argparse.Namespace, router: Router) -> int:
    # Storage handling.
    base_out = getattr(args, "out", DEFAULT_BASE_DIR)
    resolved_base, storage_error = ensure_storage(base_out)
    if storage_error:
        print(f"vpmon: WARNING: {storage_error}", file=sys.stderr)

    # Timestamped run directory.
    if getattr(args, "no_timestamp", False):
        run_dir = resolved_base
        run_dir.mkdir(parents=True, exist_ok=True)
    else:
        run_dir = create_timestamped_dir(resolved_base)

    print("vpmon: starting long-running VPN tunnel test", file=sys.stderr)

    # Build an initial config (duration defaults to 0) so that mandatory harness
    # safety checks run before duration validation. A missing duration must not
    # mask or bypass those checks.
    args.out = str(run_dir)
    config = _config_from_args(args)
    config.out_dir = run_dir

    # Harness identity is mandatory even with --skip-preflight.
    if not getattr(args, "skip_preflight", False) or config.process_mode == "harness":
        result = _preflight(router, config)
        write_json(config.out_dir / "preflight.json", result)
        if not result["ok"]:
            print(json.dumps(sanitize_obj(result), indent=2, sort_keys=True))
            print("vpmon: BLOCKED — preflight failed; no test was started", file=sys.stderr)
            return 3
    else:
        result = {"identity": {}, "build": {}}
    baseline = _baseline(router)
    write_json(config.out_dir / "baseline.json", baseline)

    # Duration selection (after harness safety checks).
    if getattr(args, "duration", None):
        try:
            duration_seconds = parse_duration(args.duration)
        except (DurationError, ValueError) as exc:
            print(f"vpmon: invalid duration: {exc}", file=sys.stderr)
            return 2
    elif sys.stdin.isatty():
        try:
            duration_seconds = _select_duration_interactive()
        except (DurationError, ValueError) as exc:
            print(f"vpmon: invalid duration: {exc}", file=sys.stderr)
            return 2
    else:
        print("vpmon: --duration is required in non-interactive mode", file=sys.stderr)
        return 2

    args.duration = format_duration(duration_seconds)  # keep for display

    print(f"  duration: {format_duration(duration_seconds)} ({duration_seconds}s)", file=sys.stderr)
    print(f"  router: {args.ssh_target}", file=sys.stderr)
    print(f"  mode: {config.process_mode}", file=sys.stderr)
    print(f"  output directory: {run_dir}", file=sys.stderr)
    print("  harness limitation: static Xray config; changes to servers/profiles/",
          file=sys.stderr)
    print("  subscriptions during the test do not change the running config.", file=sys.stderr)

    if not getattr(args, "yes", False):
        if not sys.stdin.isatty():
            print("vpmon: confirmation required; pass --yes in non-interactive mode",
                  file=sys.stderr)
            return 2
        try:
            answer = input("Start the test now? [y/N] ").strip().lower()
        except EOFError:
            answer = ""
        if answer not in ("y", "yes"):
            print("vpmon: test not started", file=sys.stderr)
            return 0

    # Finalize config with resolved run dir and duration.
    args.out = str(run_dir)
    args.duration = str(duration_seconds)
    config.out_dir = run_dir
    config.duration = float(duration_seconds)
    config.out_dir.mkdir(parents=True, exist_ok=True)

    recorder = EventRecorder(config.out_dir / "events.jsonl")
    runner = Runner(config, router, recorder)
    runner.summary.identity = result.get("identity") or {}
    runner.summary.build = result.get("build") or {}
    if storage_error:
        runner.summary.storage_error = storage_error
    _install_signals(runner)
    try:
        summary = runner.run()
    finally:
        recorder.close()

    summary_dict = summary.as_dict()
    write_json(config.out_dir / "summary.json", summary_dict)
    events = read_events(config.out_dir / "events.jsonl")
    probes = read_probes(config.out_dir / "probes.csv")
    pre_scan = scan_package(config.out_dir)
    manifest = build_manifest(config.out_dir, summary_dict, _config_dict(config))
    report_text = build_report(
        summary_dict, events, probes, pre_scan, manifest, _config_dict(config)
    )
    package = finalize_package(config.out_dir, summary_dict, _config_dict(config), report_text)
    cleanup_work_dir(config.out_dir)
    print(json.dumps(sanitize_obj({"summary": summary_dict, "package": package,
                                 "output_dir": str(config.out_dir)}),
                     indent=2, sort_keys=True))
    ok = package["ok"] and not summary_dict.get("harness_failures")
    return 0 if ok else 1
    write_json(config.out_dir / "baseline.json", baseline)

    recorder = EventRecorder(config.out_dir / "events.jsonl")
    runner = Runner(config, router, recorder)
    runner.summary.identity = result.get("identity") or {}
    runner.summary.build = result.get("build") or {}
    if storage_error:
        runner.summary.storage_error = storage_error
    _install_signals(runner)
    try:
        summary = runner.run()
    finally:
        recorder.close()

    summary_dict = summary.as_dict()
    write_json(config.out_dir / "summary.json", summary_dict)
    events = read_events(config.out_dir / "events.jsonl")
    probes = read_probes(config.out_dir / "probes.csv")
    pre_scan = scan_package(config.out_dir)
    manifest = build_manifest(config.out_dir, summary_dict, _config_dict(config))
    report_text = build_report(
        summary_dict, events, probes, pre_scan, manifest, _config_dict(config)
    )
    package = finalize_package(config.out_dir, summary_dict, _config_dict(config), report_text)
    cleanup_work_dir(config.out_dir)
    print(json.dumps(sanitize_obj({"summary": summary_dict, "package": package,
                                 "output_dir": str(config.out_dir)}),
                     indent=2, sort_keys=True))
    ok = package["ok"] and not summary_dict.get("harness_failures")
    return 0 if ok else 1


def _command_cleanup(args: argparse.Namespace, router: Router) -> int:
    config = _config_from_args(args)
    baseline_path = config.out_dir / "baseline.json"
    if not baseline_path.exists():
        print(f"vpmon: baseline not found: {baseline_path}", file=sys.stderr)
        return 3
    baseline = json.loads(baseline_path.read_text(encoding="utf-8"))
    plan = plan_cleanup(baseline, router.subscriptions(), config.marker)
    print(json.dumps(sanitize_obj(plan.describe()), indent=2, sort_keys=True))
    if not plan.safe:
        print("vpmon: cleanup refused; an object cannot be identified unambiguously",
              file=sys.stderr)
        return 3
    if not args.yes:
        print("vpmon: dry run; pass --yes to remove the listed objects", file=sys.stderr)
        return 0
    result = execute_cleanup(plan, router)
    print(json.dumps(sanitize_obj(result), indent=2, sort_keys=True))
    return 0 if result["executed"] else 1


def _command_verify(args: argparse.Namespace) -> int:
    out_dir = Path(args.out)
    if not out_dir.is_dir():
        print(f"vpmon: not a directory: {out_dir}", file=sys.stderr)
        return 3
    scan = scan_package(out_dir)
    print(json.dumps(scan, indent=2, sort_keys=True))
    return 0 if scan["ok"] else 1


def main(argv: list[str] | None = None) -> int:
    argv = list(sys.argv[1:] if argv is None else argv)
    argv = _apply_config_file(argv)
    parser = build_parser()
    if _CONFIG_DEFAULTS:
        parser.set_defaults(**_CONFIG_DEFAULTS)
    args = parser.parse_args(argv)

    if args.command == "verify":
        return _command_verify(args)

    try:
        config = _config_from_args(args)
    except (ProbeError, OptionError) as exc:
        print(f"vpmon: {exc}", file=sys.stderr)
        return 2

    ssh = Ssh(args.ssh_target, ssh=args.ssh)
    ubus = Ubus(ssh)
    session = ReadSession(ubus)
    try:
        session.open()
    except RouterUnavailable as exc:
        print(f"vpmon: cannot open a read session: {exc}", file=sys.stderr)
        return 3
    router = Router(ssh, ubus)
    try:
        if args.command == "preflight":
            return _command_preflight(args, router)
        if args.command == "run":
            return _command_run(args, router)
        if args.command == "cleanup":
            # Cleanup needs one write method; grant it only for this command.
            from .router import READ_METHODS

            ubus.raw_call(
                "session",
                "grant",
                {
                    "ubus_rpc_session": ubus.sid,
                    "scope": "ubus",
                    "objects": [list(pair) for pair in READ_METHODS + CLEANUP_METHODS],
                },
                timeout=10,
                allow_empty=True,
            )
            return _command_cleanup(args, router)
        parser.error("unknown command")
        return 2
    finally:
        session.close()


if __name__ == "__main__":
    raise SystemExit(main())
