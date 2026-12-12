"""Overnight VPN tunnel integration test runner.

Test-only tooling. It observes the installed VPN Manager through the existing
ubus API, sends real HTTPS traffic through a test-only loopback SOCKS endpoint,
and writes a sanitized evidence package. It never changes router configuration
and never starts, stops or restarts VPN Manager or Xray.
"""

__version__ = "1.0.0"

EVIDENCE_SCHEMA = 1
