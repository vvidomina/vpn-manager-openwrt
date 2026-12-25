# Task 202 — Explicit DIRECT Fallback and Interrupted AX3000T Validation

Date: 2026-12-24. Branch: `work`. Implementation commit: `72a069355978e49070ac71ea8727af4f543ec78c`. `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af`. Protected untracked `.wsl_tmp_config` and `task77-documentation-corrections.patch` were preserved.

## 1. Implemented and host-verified behavior

Task 202 implements the approved D-22/D-26 behavior for unexpected Xray termination:

- Policy Manager gained an explicit `ModeDirect` generation. DIRECT is an applied, verified project table with the same table/sets/ownership and explicit classification/`accept` rules; it is not created by deleting TPROXY rules, clearing marks, deleting a route table or falling through to WAN.
- `direct_on_failure=true`: an unexpected Xray exit produces explicit DIRECT fallback with truthful status/reason and events; no automatic Xray restart.
- `direct_on_failure=false`: the capture policy is preserved and verified as fail-closed `DEGRADED/ENGINE_DOWN`.
- Configuration read error, Policy Manager failure, transaction failure, rollback failure and unknown state never trigger DIRECT; they preserve the protective policy or expose `POLICY_EMERGENCY`.
- Only an explicit enable with a fresh Xray process identity/readiness and verified new capture generation recovers PROXY.

Host/namespace evidence on `72a0693` in WSL2: full `go test -count=1 ./...`, race tests for policy/vpnmand/xray, `go vet ./...`, gofmt, Linux arm64 cross-build and namespace tests passed, including `TestNamespaceTask202DirectFallbackAndRecovery`.

Test Build built from `72a0693`: build ID `20261224T144538Z-72a0693`, version `0.2.0-task202`; `vpnmand` SHA-256 `54abdf5adf8e3641ce11ba540a486946cee38f66ce16719bb826387bfd9031e0`; Xray SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.

## 2. Target validation result — FAILED/INCOMPLETE

The Task 202 Test Build was installed on AX3000T with data preserved. Samsung SM-A500F PROXY traffic worked while capture was active, but target validation could not complete:

1. Activating the capture policy intercepted LAN TCP traffic addressed to the router itself. New SSH and LuCI connections to `192.168.1.1` were accepted and then closed; the router became unreachable for remote administration.
2. After a controlled power cycle, SSH/LuCI were reachable and no VPN Manager process/policy was active, but persisted `intent=enabled` caused a subsequent daemon start to reactivate capture before API registration and without management-plane protection, locking out administration again.
3. A detached recovery helper did not restore access; another controlled power cycle was required. The installed build was then removed in Task 203.

These are failed acceptance evidence for Task 202 target validation, not a target PASS. They exposed defects in the Policy Manager rule set and daemon startup ordering; Task 203 fixes them offline. Task 202 behavior remains host/namespace verified and was re-run after the Task 203 change.

Report: `analysis/209-phase6-task203-management-plane-protection-and-remediation.md`.
