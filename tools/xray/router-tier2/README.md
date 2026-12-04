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

1. **Plan structure and approval.** The plan file names this exact token
   (`TOKEN: <token>`), declares `BIND: 127.0.0.1`, has a non-empty `ROLLBACK:` step
   and an `APPROVED-BY-OWNER:` line that references the owner's decision in one of
   two forms:

   ```text
   APPROVED-BY-OWNER: commit <7-40 lowercase hex>
   APPROVED-BY-OWNER: message "<owner text, at least 8 characters>"
   ```

   `PENDING`, TBD/TODO-style values, an empty value, this template's `<...>`
   placeholders and free prose that names no decision are all refused. The line is
   still only a *record*: nothing here verifies a signature, the commit's content
   or who wrote the file, and a passing check never substitutes for the owner's
   explicit permission for Stage 2B.
2. **Binary architecture.** The ELF header is read directly (`hexdump`, with `od`
   as the fallback — `od` is absent from the OpenWrt base image and `hexdump` is
   part of it): magic,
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
7. **No leftover PID record.** `/tmp/task78dl-<token>.pid` must not exist, because
   the PID it names may belong to a live process from an earlier run. Run
   `cleanup.sh <token>` first; the record is never overwritten silently.

On success it copies only the binary, the client config and the plan into
`/tmp/task78-<token>`, writes an ownership marker
(`task78-owner-v1`, token, binary SHA-256, creation time) and starts **no**
process. It installs nothing into `/usr/bin`, `/usr/sbin`, `/etc` or `/overlay`.

Modes are set explicitly and then read back with `ls` (`stat` is not part of the
OpenWrt base image), so the result does not depend on the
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
* The PID record `/tmp/task78dl-<token>.pid` (one PID per line, written by the run
  that starts the client) is read first. A record that is a symlink, is not a
  regular file, belongs to another user, contains anything that is not a PID or is
  empty stops the run: an unidentified process is never guessed at.
* A process is considered this test's only if **all** of these match: the
  kernel-resolved `/proc/<pid>/exe` is exactly `<dir>/xray`, and its start time
  derived from `/proc/<pid>/stat` plus `/proc/stat` `btime` is not earlier than the
  recorded creation time minus two seconds. `argv[0]` is deliberately not
  consulted — `./xray`, `xray` and the absolute path resolve to the same
  executable, and a client started with a relative path must not be able to
  survive cleanup. A process that merely mentions the path, or a `xray` binary
  elsewhere, is left alone.
* A PID taken from the record that is running but does not resolve this way (a
  reused or foreign PID) stops the run: nothing is signalled and nothing is
  removed. A PID from the record that has already exited is reported as stale and
  the run continues.
* Several processes for one token (the record lists more than one PID, or the
  scan finds more) are all stopped before anything is removed.
* Termination is by PID only (`kill`, then `SIGKILL` after a grace period with the
  identity re-verified, because a PID may be reused). No `killall`, no pattern
  matching.
* If any process still matches afterwards, the script fails and removes nothing.
* The listening sockets of the stopped processes are captured before the stop and
  re-checked afterwards: a socket that is still listening means the directory is
  kept for inspection instead of being removed.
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
  of being deleted. The PID record is removed together with the directory, and a
  second cleanup of the same token reports that there is nothing to clean.

## selftest.sh

`router-tier2/selftest.sh` exercises the rules above on the build host.

Plan and approval: a missing approval line, a missing `BIND`, a missing rollback
step, a foreign token, `PENDING`, an empty value, a template placeholder, prose
that names no decision, and the two accepted forms (`commit <sha>`,
`message "<text>"`).

Preparation: a wrong-architecture binary, a non-loopback inbound, a config without
a socks inbound, an existing directory, a leftover PID record, and the five file
modes.

Cleanup identity and lifecycle: an unmarked directory, an unexpected
`important.log`, a hidden `..important`, a FIFO in place of `plan.txt`, an
unexpected directory, an unexpected symbolic link, a decoy process that only
mentions the path, a process whose start time precedes the recorded creation time
(the PID-reuse guard), a client started as `./xray` (the `argv[0]` case), a corrupt
PID record, an empty PID record, a running PID that belongs to another program, a
stale record of an exited process, two processes for one token, a repeated
cleanup, and a stand-in client whose listening socket must disappear with it.

Address preflight: no hard-coded LAN address, the reported address is accepted, a
stale address is refused.

It uses only `/tmp/task78-selftest-*`, `/tmp/task78dl-*` and its own PIDs. The only
socket it opens is a loopback listener (`127.0.0.1:18455`) created for the socket
check; it contacts no device and changes no system setting. It requires the real
AArch64 build and the AMD64 build:

```sh
ARM64=~/work/task78-work/build/openwrt-arm64/xray \
AMD64=~/work/task78-work/build/wsl2-amd64/xray \
  sh tools/xray/router-tier2/selftest.sh
```

The repository stores the helper scripts without the executable bit; invoke them
through `sh` (as with the other Task 78 scripts).
