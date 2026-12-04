# Stage 2 (router) helpers — conditional, not executed against the device

These helpers exist so that a router test can be prepared and cleaned up
reproducibly **only after** the owner has approved a concrete plan with exact IPs,
ports, bind addresses, firewall rules and rollback. Nothing here has been run
against the device by the Task 78 implementation; only the local self-test
(`selftest.sh`) has been executed, on the build host.

## Bind addresses and the client certificate

These helpers only prepare the **router-side client**:

* `BIND: 127.0.0.1` in the plan file describes that client's inbound, and it is the
  only bind `prepare.sh` can check. The server side of a Stage-2 run executes in
  WSL2 and listens on the WSL2 LAN address; it is never copied to the device and is
  deliberately outside the scope of these helpers.
* `plan-template.txt` is the plan file structure `prepare.sh` enforces, to be filled
  in and kept with the test record.
* A TLS client config has to be rendered with
  `render-configs.py --inline-client-certs`, because the generated certificate file
  exists only on the build host. Copying the certificate next to the config would
  add a fifth name that `cleanup.sh` refuses (by design), and `prepare.sh` copies
  exactly one config.

## prepare.sh — what it actually checks

It refuses to create anything unless all of the following hold:

1. **Plan structure.** The plan file names this exact token (`TOKEN: <token>`),
   declares `BIND: 127.0.0.1`, has a non-empty `ROLLBACK:` step and a filled-in
   `APPROVED-BY-OWNER:` line. The approval line is only a record of the owner's
   decision — the script cannot verify a signature or the plan's content, and it
   does not treat the line as sufficient on its own; the structural checks and
   the checks below are what it enforces.
2. **Binary architecture.** The ELF header is read directly (`od`): magic,
   `EI_CLASS == 2` (64-bit), `EI_DATA == 1` (little-endian) and
   `e_machine == 0xb7` (AArch64). An x86-64 or 32-bit binary is rejected, so the
   wrong build cannot be copied to the device.
3. **Listener addresses.** Every inbound in the client config must have
   `"listen": "127.0.0.1"` and a `socks` inbound must exist. Inspection uses
   `python3` when present, otherwise OpenWrt's `jsonfilter`; if neither exists the
   script stops instead of assuming a safe config (`0.0.0.0` is not accepted, and
   an inbound without `listen` is rejected because it would default to all
   interfaces).
4. **Resources.** `/tmp` must have at least `MIN_FREE_KB` (default 32768 kB) free
   and `MemAvailable` must be at least `MIN_MEM_KB` (default 65536 kB).
5. **No running `xray`.** Processes are identified by the kernel `comm` value
   (`/proc/*/comm == xray`), not by a substring of a command line, so the check
   cannot be fooled by an unrelated path that happens to contain "xray".
6. **Free target path.** `/tmp/task78-<token>` must not exist.

On success it copies only the binary, the client config and the plan into
`/tmp/task78-<token>`, writes an ownership marker
(`task78-owner-v1`, token, binary SHA-256, creation time) and starts **no**
process. It installs nothing into `/usr/bin`, `/usr/sbin`, `/etc` or `/overlay`.

Modes are set explicitly and then read back, so the result does not depend on the
caller's `umask`:

| Path | Mode |
|---|---|
| `/tmp/task78-<token>/` | `0700` |
| `xray` | `0700` |
| `client.json` | `0600` |
| `plan.txt` | `0600` |
| `.task78-owner` | `0600` |

If a mode cannot be set or does not read back as expected, the preparation fails
and removes only the directory it has just created.

## cleanup.sh — what it actually checks

The token alone is never treated as proof.

* The directory must exist, not be a symlink, be owned by the current user, and
  carry the ownership marker with the same token and a valid creation time.
* A process is considered this test's only if **all** of these match: the PID
  resolves to an executable whose path is exactly `<dir>/xray`, the first
  `cmdline` argument is exactly `<dir>/xray`, and its start time derived from
  `/proc/<pid>/stat` plus `/proc/stat` `btime` is not earlier than the recorded
  creation time minus two seconds. A process that merely mentions the path, or a
  `xray` binary elsewhere, is left alone.
* Termination is by PID only (`kill`, then `SIGKILL` after a grace period with the
  identity re-verified, because a PID may be reused). No `killall`, no pattern
  matching.
* If any process still matches afterwards, the script fails and removes nothing.
* The directory is removed only when the marker is valid and every entry is one
  of the exact names `xray`, `client.json`, `plan.txt` or `.task78-owner`. There is
  no wildcard: a foreign file is not accepted because of its extension, so
  `important.log` (or any other unknown file), any sub-directory and any symbolic
  link stops the run and the data is preserved.
* The contents are enumerated with
  `find "$dir" -mindepth 1 -maxdepth 1 ! -name … -print`, not with shell globs,
  so hidden names are covered even when they begin with two dots
  (`..important`): `"$dir"/* "$dir"/.[!.]*` would miss such a name and `rm -rf`
  would then delete it with the directory. `-mindepth 1 -maxdepth 1` never lists
  the directory itself, never descends into a sub-directory and never follows a
  symbolic link, so the check cannot leave `$dir`.
* An allowed name is only removable when the object is a regular file. Symbolic
  links are refused explicitly; FIFOs, sockets, devices and directories are
  refused because they are not regular files, and the data is left in place.
* Removal itself uses the four exact names plus `rmdir` (recursive `rm -rf` is
  not used), so an entry that appears after the check makes `rmdir` fail instead
  of being deleted.

## selftest.sh

`router-tier2/selftest.sh` exercises the rules above on the build host: missing
approval, missing `BIND`, missing rollback, wrong token, wrong architecture,
non-loopback inbound, missing socks inbound, an existing directory, an unmarked
directory, an unexpected `important.log`, a hidden `..important`, a FIFO in place
of `plan.txt` (allowed name, non-regular object), an unexpected directory, an
unexpected symbolic link, a decoy process that only mentions the path, a process whose start
time precedes the recorded creation time (the PID-reuse guard), the five file
modes, and the positive termination case with a verified stand-in process. It uses
only `/tmp/task78-selftest-*` and its own PIDs, opens no socket and contacts no
device. It requires the real AArch64 build and the AMD64 build:

```sh
ARM64=~/work/task78-work/build/openwrt-arm64/xray \
AMD64=~/work/task78-work/build/wsl2-amd64/xray \
  sh tools/xray/router-tier2/selftest.sh
```

The repository stores the helper scripts without the executable bit; invoke them
through `sh` (as with the other Task 78 scripts).
