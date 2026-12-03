# Stage 2 (router) helpers — conditional, not executed by default

These helpers exist so that a router test can be prepared and cleaned up
reproducibly **only after** the owner has approved a concrete plan with exact IPs,
ports, bind addresses, firewall rules and rollback. Nothing here has been run
against the device by the Task 78 implementation.

Rules enforced by the scripts:

- one unique test directory under `/tmp`, named with a random token;
- the Xray binary and configs are copied there only; nothing is installed into
  `/usr/bin`, `/usr/sbin`, `/etc` or `/overlay`;
- no APK is built, no package is installed, no system file is modified;
- the client SOCKS inbound binds `127.0.0.1` only; no TUN, TPROXY, nftables,
  `ip rule`, `ip route`, UCI, DNS or traffic redirection;
- no existing Xray process is stopped or modified: if one is found, the test
  aborts and reports to the owner;
- processes are identified by PID **and** executable path **and** command line
  **and** start time **and** the test token before anything is signalled;
- cleanup removes only the files created by this test, and never a pre-existing
  directory.

`prepare.sh` refuses to run without a plan file that the owner has approved.
