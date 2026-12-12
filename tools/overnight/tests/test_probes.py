import subprocess
import tempfile
import unittest
from pathlib import Path

from vpmon.probes import (
    ProbeError,
    SocksEndpoint,
    classify,
    curl_argv,
    extract_exit_ip,
    parse_curl_output,
    run_probe,
)

SOCKS = SocksEndpoint("127.0.0.1", 1080)


class ClassifyTest(unittest.TestCase):
    def test_success(self):
        self.assertEqual(classify(0, 200), "ok")

    def test_http_error(self):
        self.assertEqual(classify(0, 503), "http_error")

    def test_dns_failure(self):
        self.assertEqual(classify(6, 0), "dns_failure")

    def test_connect_failure(self):
        self.assertEqual(classify(7, 0), "connect_failure")

    def test_tls_failure(self):
        self.assertEqual(classify(35, 0), "tls_failure")

    def test_timeout(self):
        self.assertEqual(classify(28, 0), "timeout")

    def test_proxy_failure(self):
        self.assertEqual(classify(97, 0), "proxy_failure")

    def test_unknown_code(self):
        self.assertEqual(classify(42, 0), "curl_error")


class EndpointTest(unittest.TestCase):
    def test_loopback_accepted(self):
        self.assertEqual(SocksEndpoint.parse("127.0.0.1:1080").port, 1080)

    def test_non_loopback_refused(self):
        with self.assertRaises(ProbeError):
            SocksEndpoint("192.168.1.1", 1080)

    def test_bad_port_refused(self):
        with self.assertRaises(ProbeError):
            SocksEndpoint.parse("127.0.0.1:notaport")


class CurlCommandTest(unittest.TestCase):
    def test_uses_socks5h_and_loopback(self):
        argv = curl_argv("curl", SOCKS, "https://api.ipify.org", 20, "/tmp/body")
        self.assertIn("--socks5-hostname", argv)
        self.assertIn("127.0.0.1:1080", argv)
        self.assertIn("--max-time", argv)
        self.assertIn("https://api.ipify.org", argv)
        self.assertEqual(argv[-1], "https://api.ipify.org")

    def test_parse_output(self):
        status, latency, size, remote = parse_curl_output("200\n0.250\n12\n203.0.113.9\n")
        self.assertEqual(status, 200)
        self.assertEqual(latency, 0.25)
        self.assertEqual(size, 12)
        self.assertEqual(remote, "203.0.113.9")

    def test_parse_output_incomplete(self):
        with self.assertRaises(ProbeError):
            parse_curl_output("200\n")


class ExitIpTest(unittest.TestCase):
    def test_plain_text(self):
        self.assertEqual(extract_exit_ip("203.0.113.9\n"), "203.0.113.9")

    def test_json(self):
        self.assertEqual(extract_exit_ip('{"ip":"203.0.113.9"}'), "203.0.113.9")

    def test_garbage(self):
        self.assertIsNone(extract_exit_ip("<html>blocked</html>"))


class FakeCompleted:
    def __init__(self, returncode, stdout="", stderr=""):
        self.returncode = returncode
        self.stdout = stdout
        self.stderr = stderr


def fake_runner(body="203.0.113.9\n", returncode=0, stdout="200\n0.100\n12\n203.0.113.9\n",
                stderr=""):
    def run(argv, **kwargs):
        output = argv[argv.index("--output") + 1]
        Path(output).write_text(body, encoding="utf-8")
        return FakeCompleted(returncode, stdout, stderr)

    return run


class RunProbeTest(unittest.TestCase):
    def test_success_records_exit_ip(self):
        with tempfile.TemporaryDirectory() as tmp:
            outcome = run_probe("curl", SOCKS, "https://api.ipify.org", 5, tmp,
                                runner=fake_runner())
            self.assertTrue(outcome.ok)
            self.assertEqual(outcome.category, "ok")
            self.assertEqual(outcome.exit_ip, "203.0.113.9")
            self.assertEqual(outcome.http_status, 200)

    def test_http_error_is_not_success(self):
        with tempfile.TemporaryDirectory() as tmp:
            outcome = run_probe("curl", SOCKS, "https://api.ipify.org", 5, tmp,
                                runner=fake_runner(stdout="503\n0.100\n0\n\n"))
            self.assertFalse(outcome.ok)
            self.assertEqual(outcome.category, "http_error")

    def test_dns_failure(self):
        with tempfile.TemporaryDirectory() as tmp:
            outcome = run_probe("curl", SOCKS, "https://api.ipify.org", 5, tmp,
                                runner=fake_runner(returncode=6, stdout="000\n0.000\n0\n\n",
                                                   stderr="Could not resolve host"))
            self.assertEqual(outcome.category, "dns_failure")
            self.assertIn("resolve", outcome.detail)

    def test_hard_timeout(self):
        def runner(argv, **kwargs):
            raise subprocess.TimeoutExpired(argv, 5)

        with tempfile.TemporaryDirectory() as tmp:
            outcome = run_probe("curl", SOCKS, "https://api.ipify.org", 5, tmp, runner=runner)
            self.assertEqual(outcome.category, "timeout")
            self.assertFalse(outcome.ok)


if __name__ == "__main__":
    unittest.main()
