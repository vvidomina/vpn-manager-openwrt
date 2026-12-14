# Task 139 — Server Import, LuCI Import UX, and AX3000T Validation

## Summary

Task 139 resolves the import defects and usability gaps found in the Task 138
independent review. Work completed on the Windows side: parser/compiler/model
changes, LuCI import workflow changes, secret state-comparison fix, and
documentation. Router-side validation (AX3000T) requires an owner-approved
cleanup/install manifest and is not performed in this session.

## Completed changes

### 2.1 VLESS XHTTP `extra`
- `internal/subscriptions/parse.go`: VLESS `extra` is now accepted when it is
  valid JSON; invalid JSON is rejected. The raw JSON is stored as
  `Server.XHTTPExtra`.
- `internal/subscriptions/model.go`, `store.go`, `manager.go`: `XHTTPExtra`
  added to the typed model, stored server, and round-trip conversion.
- `internal/subscriptions/json_import.go`: Xray JSON `xhttpSettings.extra` is
  parsed and preserved instead of rejected.
- `internal/xray/config.go`, `compiler.go`, `engine.go`: `XHTTPExtra` flows
  through compilation into `xhttpSettings.extra`.
- `internal/api/features.go`: `xhttp_extra` exposed in the server view.

### 2.2 Hysteria2 `security` and `alpn`
- `parseHysteria2` now accepts `security=tls` and rejects other values.
- `alpn` is accepted and preserved; the default remains `h3`.

### 2.5 M138-01 secret state comparison
- `canonicalKey` now includes `UUID`, `Password`, `HysteriaAuth`,
  `ECHConfigList`, `PinnedPeerCertSHA256`, `XHTTPExtra`. `MatchesConfig`
  therefore detects credential and secret changes.
- `TestMatchesConfigIgnoresNameAndCredential` replaced by
  `TestMatchesConfigIgnoresNameButDetectsSecrets`.

### 2.6 M138-02 cleanup
- Not performed: no SSH/router access was available in this session. Task 138
  temporary artifacts (SSH keys, browser sessions, test directories) could not
  be inventoried safely. Preserved and reported as a blocker.

### 3. LuCI import interface
- `luci/.../subscriptions.js`: separate `URL` and `Server` fields. A server
  URI entered in `URL` is rejected with a message directing the user to
  `Server`. Added a local text-file picker for ordinary URI subscription
  content, distinct from the Xray JSON file picker. Added `expect` to
  `callGetAuto` to fix the auto-update display (M138-M1).

### 4. Single-server URI import
- The `Server` field routes a single VLESS/VMess/Trojan/Hysteria2 URI through
  the existing preview/confirm pipeline (as staged JSON content). No HTTP fetch
  is performed for a server URI.

## Verification

- `go build ./...`: pass.
- `go test ./...`: all packages pass except `cmd/vpnmand`, which fails on
  Windows only because kernel `flock` is unavailable there (platform
  limitation; passes in Linux/WSL2).
- `go vet ./...`: pass.
- `gofmt`: pass.
- `git diff --check`: pass.
- LuCI checks: `check-rpc-contract.js` and `check-ui-hygiene.js` pass.

## Not done / blockers

- AX3000T router inventory, cleanup manifest, Test Build installation, and
  real-browser UI validation require owner approval and SSH access. Not
  performed.
- M138-02 cleanup not performed (blocker documented above).
- Expanded corpus for VLESS XHTTP `extra` and Hysteria2 `security`/`alpn`
  variants not regenerated in this session; existing corpus unchanged.

## Acceptance recommendation

Not ready for owner review until router-side validation and cleanup are
completed. Code changes are locally verified.