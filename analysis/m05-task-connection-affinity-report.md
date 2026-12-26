# Task M-05 — Connection-affinity policy application report

Date: 2026-12-26. Status: implemented and host/WSL-namespace/ARM64-build verified; **not merged, Phase 6 not complete, AX3000T target verification NOT TESTED**. No router operation was performed.

## 1. Git state

- Branch: `work` (existing branch; `main` untouched at `4ce3471c5468049f7b92ef388629e0520783b4af`).
- Starting commit: `8f0d09dc3aa16dd9b53a54cb426789368514d73d` (M05-Lab-01 documentation).
- Final verified implementation/test commit: `1e5bababacb6bbeaa6c68dc6a600a15272eab09b` (push `origin/work` normal fast-forward; no force push, reset, rebase, amend or merge).
- Final documentation/report commit: the commit that adds this report on `work`; the exact pushed branch HEAD is recorded in the owner-facing completion message.
- Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` were never read, hashed, copied, staged or modified.
- The M05-Lab-01 prototype under `tools/experiments/m05-ctnetlink/` was not modified or integrated.

## 2. Changed files

Normative/docs: `ROADMAP.md`, `analysis/00-README.md`, `analysis/10-stage2-architecture.md`, `analysis/11-stage2-component-contracts.md`, `analysis/12-stage2-ubus-api.md`, `analysis/13-stage2-data-models.md`, `analysis/14-stage2-decisions.md`, `analysis/17-requirements-matrix.md`, `analysis/18-priority-model.md`, `analysis/20-state-machines.md`, `analysis/21-conflicts-risks-open-questions.md`, `analysis/22-scope-v1.md`, `analysis/23-test-plan.md`, `analysis/m05-task-connection-affinity-report.md`.

Production/tests/UI: `cmd/vpnmand/main.go`, `cmd/vpnmand/policy_integration.go`, `cmd/vpnmand/policy_integration_test.go`, `internal/policy/affinity.go`, `internal/policy/affinity_test.go`, `internal/policy/backend.go`, `internal/policy/backend_test.go`, `internal/policy/coordinator.go`, `internal/policy/exec.go`, `internal/policy/fake_test.go`, `internal/policy/namespace_affinity_linux_test.go`, `internal/policy/namespace_linux_test.go`, `internal/policy/nft_test.go`, `internal/policy/plan.go`, `internal/policy/task202_test.go`, `internal/policy/task203_test.go`, `luci/htdocs/luci-static/resources/view/vpnmanager/devices.js`, `luci/htdocs/luci-static/resources/view/vpnmanager/overview.js`.

## 3. Design and ownership rationale

- D-56 replaces D-28 exact selective termination. A committed policy generation is effective for new connections immediately. Established TCP/UDP flows retain their `DIRECT`/`PROXY`/`BLOCK` class until natural termination or conntrack expiry. No connection is terminated for policy application; there is no global flush, per-flow deletion, automatic Xray restart or reboot.
- Policy Manager owns conntrack mark bits `0x30000000` in `inet vpnmanager`: `DIRECT=0x10000000`, `PROXY=0x20000000`, `BLOCK=0x30000000`; writes preserve non-project bits (`ct mark set ct mark & 0xCFFFFFFF | <class>`), matches use `ct mark & 0x30000000 == <class>`. The TPROXY packet fwmark `0x1000` is a separate kernel namespace and is not reused for connection state.
- Base chain order: IPv4/ingress/router-local/DNS exclusions; fail-closed `ct state invalid` and `ct state untracked` drops; saved-class branch; legacy unmarked `ct state established` marked DIRECT; current-policy classification. The two TPROXY chains, ip rule and local route remain present in Capture, DIRECT and BLOCK so saved PROXY flows keep their class or fail closed; BLOCK never implicitly falls back to DIRECT.
- `BLOCK` drops occur in prerouting before conntrack confirmation. A blocked attempt therefore has no confirmed saved entry; while BLOCK is active it is dropped, and after leaving BLOCK the same tuple is classified anew under the new policy (never implicitly DIRECT). Existing confirmed DIRECT/PROXY flows retain their class.
- Untracked/invalid packets cannot store a connection class (`ct mark set` is a no-op for untracked traffic). After universal exclusions they are dropped fail-closed, preventing a fallthrough to DIRECT; DNS/local/router/other-ingress exclusions still return first.
- NAT preserves the same conntrack entry and mark. Related flows are separate conntrack entries classified under the current policy; the isolated FTP ALG test confirms no parent DIRECT class inheritance.
- Preflight refuses any foreign nftables rule using `ct mark` (whole namespace ownership), missing conntrack-mark support (`CONFIG_NF_CONNTRACK_MARK`; OS probe reads `/proc/sys/net/netfilter/nf_conntrack_max` as a presence/format check and `nft -c` validates the exact expression). No `conntrack` userspace tool, module or package is added.
- Transaction safety is unchanged: Stage has no kernel effect; failed Apply restores the previous verified generation; failed rollback keeps D-23 emergency behavior; rollback does not rewrite/delete conntrack marks.
- `Coordinator.Reapply` refreshes an active policy generation with resolved device/UDP state. Device `set_mode` reconciles only when a policy is active; on failure it restores the previous device mode and returns the policy error. `config.set` reconciles when the UDP allowlist changes; on failure it restores the previous saved settings/revision. Xray profile/routing-rule changes remain saved/PendingReconnect because hot rule reload/automatic restart is not implemented or authorized; no live profile-rule migration is claimed.
- UI shows the approved Russian D-56 warning in `window.confirm` before `set_mode` and before Overview enable/disable; cancel makes no call and resets the select. English source and Russian localization are recorded in D-56.

## 4. Explicit exclusions kept

No CTA_ID compare-and-delete, tuple-only deletion, global conntrack flush, automatic Xray restart/recovery, reboot mechanism, conntrack monitoring/polling/counters/dashboard/timeout tuning, new dependency/kernel module/package, IPv6 interception, DNS Manager/router-global DNS policy, or M05-Lab-01 integration. The model does not claim to prevent conntrack table exhaustion or diagnose earlier conntrack growth.

## 5. Tests and verification evidence

Status vocabulary is kept separate; none of this is target verification.

### Host / unit

- Windows: `go vet ./...` PASS; `gofmt -l .` no Go output; `go test ./...` all packages PASS except four existing `cmd/vpnmand` startup tests that fail on Windows because kernel flock for `xray.lock` is unavailable on that platform (environmental baseline, not changed logic).
- Targeted host tests PASS: `internal/policy` full package and `cmd/vpnmand -run TestPolicy` (including plan canonical JSON, mark preservation, foreign `ct mark` refusal, missing conntrack-mark capability, `TestConntrackMarkProbeStates`, `TestRuleUsesCtMarkDetectsAllForms`, `TestCoordinatorReapplyPreservesModeAndGenerationFailure`, device wrapper reconcile/rollback/inactive path, UDP SaveConfig reapply/rollback, repeated generations no accumulation).
- WSL2 exact code commit `1e5bababacb6bbeaa6c68dc6a600a15272eab09b`: `go vet ./...` exit 0; `gofmt -l cmd internal tools` empty; `git diff --check` exit 0.
- WSL2 exact commit `1e5babab...`: `go test ./internal/policy -count=1` PASS (`ok 26.059s`); `go test ./cmd/vpnmand -run TestPolicy -count=1` PASS.
- WSL2 race: `go test -race ./internal/policy -count=1` PASS (`ok 121.402s`, at `a72aaf9`; `internal/policy` code/tests unchanged afterward except no production policy change) and `go test -race ./cmd/vpnmand -run TestPolicy -count=1` PASS (`ok 1.021s`, exact commit `1e5baba`).
- WSL2 full `go test ./... -count=1` at `be01bb0`: `internal/policy` PASS (`ok 26.043s`), all packages except `cmd/vpnmand` PASS. `cmd/vpnmand` has three pre-existing environment failures (`TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown/enabled`) because the WSL root environment has no `br-lan` interface (and `br_netfilter` enabled) so production preflight degrades startup; the same failures were reproduced at starting commit `8f0d09d` on WSL2. They are not caused by this task.

### Linux namespace / kernel tests (WSL2 Ubuntu 24.04, kernel 6.18.58.1, nft 1.0.9)

All `internal/policy` namespace tests PASS at exact code commit `1e5babab...`, including existing packet/rollback/foreign/fw4/Task-202 tests and new tests:

- `TestNamespaceAffinityDirectToProxyAndProxyToDirect` — persistent DIRECT TCP/UDP stay DIRECT after DIRECT→PROXY; new TCP/UDP use PROXY; persistent PROXY TCP/UDP stay PROXY after PROXY→DIRECT; new flows use DIRECT.
- `TestNamespaceAffinityDeviceChangesAndMultipleDevices` — devices A/B isolation; changing A's policy does not alter B's established flow; new flows follow each device's current policy; AlwaysDirect changes preserve established classes.
- `TestNamespaceAffinityBlockTransitions` — new blocked TCP/allowlisted UDP drop while BLOCK; existing DIRECT/PROXY retain class; blocked unconfirmed flow has no saved entry after leaving BLOCK and same tuple is classified under the new policy, never DIRECT.
- `TestNamespaceAffinityTransactionFailureAndRollback` — failed staging changes nothing; failed Apply restores previous generation and keeps existing/new class; retry succeeds; failed Apply from BLOCK remains fail-closed.
- `TestNamespaceAffinityNATAndUntrackedTraffic` — masquerade NAT keeps established DIRECT class across changes; existing PROXY retained; raw `notrack` untracked UDP dropped fail-closed in Capture/BLOCK; raw invalid-checksum UDP dropped fail-closed before allowlist/proxy path.
- `TestNamespaceAffinityRelatedFTPFlow` — FTP control under DIRECT creates a related expectation; after switch to Capture the new data flow is classified as current PROXY (no parent DIRECT inheritance).
- `TestNamespaceAffinityRepeatedChangesNoStaleInheritance` — DIRECT→PROXY→BLOCK→DIRECT with holds from each generation; old classes retained; new tuples get current class; no stale class inheritance.
- `TestNamespaceTPROXYForeignAndFW4Refusal` extended with a live foreign nftables `ct mark set` table refusal (`VM_ERR_MARK_BUSY`), no project resources, foreign table preserved.

Namespace tests use isolated network namespaces, synthetic veth/bridge clients and upstream servers; no home router or household traffic was used.

### ARM64 build

- OpenWrt SDK 25.12.6 mediatek/filogic toolchain present: `aarch64-openwrt-linux-musl-gcc (OpenWrt GCC 14.3.0 r33311-981c978eff) 14.3.0`; Go `go1.27.4 linux/amd64`.
- Exact code commit `1e5bababacb6bbeaa6c68dc6a600a15272eab09b`, WSL2:
  `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -buildvcs=false -ldflags "-s -w" -o /home/user/m05-vpnmand-linux-arm64-final ./cmd/vpnmand` — exit 0.
- Artifact: `/home/user/m05-vpnmand-linux-arm64-final` (outside the repository, not committed), 13,107,360 bytes, SHA-256 `a1032f50c611d0fefe98b7c7609131baa2bc4cb38e58b4fda65fcc5b459627c6`; ELF64 LSB executable, AArch64, statically linked, stripped, no dynamic section.
- `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build ./...` — exit 0.
- Build evidence only; package was not installed or run on AX3000T.

## 6. Self-audit findings and resolution

An independent reviewer agent was not available in this environment (only web research subagent). A read-only self-audit reviewed the full diff, tests, source strings and scope; this is a limitation, not independent review.

Findings found and resolved during task verification:
1. Canonical kernel readback mismatches: port 53 match needed numeric JSON, and `iifname` needed a `meta` expression (fixed in `6676f19`, `035b309`; verified by namespace Apply readback).
2. Untracked UDP allowlist classification fell through to DIRECT because `ct mark set` is a no-op for untracked packets (found by namespace test; fixed by fail-closed `ct state invalid`/`untracked` drop rules and updated tests/docs).
3. BLOCK drops before conntrack confirmation: test expectation corrected and normative docs explicitly state that a blocked attempt has no confirmed saved entry and same-tuple reuse after leaving BLOCK is classified anew, never DIRECT.
4. Device mode wrapper initially required device-state resolution even when policy was inactive (found during audit; fixed in `1e5baba` to skip reconciliation/resolution when inactive and default unseen device comparison to follow-routing).

No open Critical/Major self-audit finding. Accepted limitations/residual risks are listed below.

## 7. Remaining risks and unverified behavior

- AX3000T target hardware/kernel (OpenWrt 25.12.6 Linux 6.12 / real br-lan/AP bridge / fw4) packet behavior, conntrack-mark occupancy/foreign-writer check and activation are **NOT TESTED** (`TV-06`, target activation gate); Phase 6 acceptance and Pre-deployment Safety Gate remain incomplete.
- Host/namespace evidence is WSL2 kernel 6.18.58.1, nft 1.0.9, synthetic veth/bridge; not target firewall4 rendering, real AP bridge or target br_netfilter path.
- UI warning source and pre-call confirm guard were verified by source review only; no browser/LuCI DOM or cancel/accept interaction test was executed (scenario 331 PARTIAL).
- Failed-rollback emergency is covered by existing host/backend and namespace tests, but live mark inspection during a failed rollback was not performed (scenario 327 PARTIAL).
- Xray profile/routing-rule changes remain saved/PendingReconnect under the explicit-reconnect contract; no hot Xray rule reload or automatic Xray restart is claimed.
- Unmarked unidirectional UDP at first activation is exposed as `ct state new` by the kernel and cannot be distinguished from a new flow; noted limitation retained.
- Forwarded untracked/invalid traffic is intentionally dropped fail-closed after universal exclusions; deployments using foreign `notrack` on forwarded LAN IPv4 traffic would be affected by design.
- Related-flow testing covers FTP ALG; other conntrack helpers/ALGs were not individually tested.
- No conntrack-exhaustion prevention or root-cause diagnosis is claimed.
- Existing `cmd/vpnmand` environment-sensitive startup tests fail on the WSL root host and on Windows due missing `br-lan`/flock respectively; baseline failures reproduced at starting commit on WSL and are outside this task's changed logic.

## 8. Router operations statement

**No router operations were performed.** No SSH/router connection, package install/remove, activation/deactivation, reboot/service restart, UCI/firewall/routing/DNS/sysctl/Flow Offload change, VPN interception change, or test traffic through the home router occurred. AX3000T target behavior remains NOT TESTED; this report does not claim Phase 6 acceptance or target hardware verification.
