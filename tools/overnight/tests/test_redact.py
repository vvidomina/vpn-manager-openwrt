import tempfile
import unittest
from pathlib import Path

from vpmon.redact import (
    IpPolicy,
    SanitizationError,
    assert_clean,
    pseudonym,
    sanitize_obj,
    sanitize_text,
    scan_paths,
)

UUID = "11111111-2222-3333-4444-555555555555"


class SanitizeTextTest(unittest.TestCase):
    def test_redacts_vless_uri(self):
        clean, rules = sanitize_text(f"link vless://{UUID}@example.org:443?security=reality")
        self.assertNotIn(UUID, clean)
        self.assertIn("vless-uri", rules)

    def test_redacts_subscription_url_with_token(self):
        text = "GET https://provider.example/sub?token=abcdef123456"
        clean, rules = sanitize_text(text)
        self.assertNotIn("abcdef123456", clean)
        self.assertIn("subscription-url", rules)

    def test_redacts_private_key_and_bearer(self):
        text = 'privateKey: "AAAABBBBCCCCDDDDEEEEFFFF" Authorization: Bearer abcdef'
        clean, rules = sanitize_text(text)
        self.assertNotIn("AAAABBBBCCCCDDDDEEEEFFFF", clean)
        self.assertNotIn("Bearer abcdef", clean)
        self.assertIn("reality-private-key", rules)
        self.assertIn("bearer-token", rules)

    def test_redacts_session_id(self):
        clean, rules = sanitize_text("sid=0123456789abcdef0123456789abcdef")
        self.assertNotIn("0123456789abcdef0123456789abcdef", clean)
        self.assertIn("session-id", rules)

    def test_keeps_ordinary_text(self):
        text = "state=applied strategy=leastPing servers=3"
        clean, rules = sanitize_text(text)
        self.assertEqual(clean, text)
        self.assertEqual(rules, [])


class SanitizeObjectTest(unittest.TestCase):
    def test_redacts_sensitive_keys_only(self):
        document = {
            "uuid": UUID,
            "password": "hunter2",
            "url": "https://provider.example/sub?token=x",
            "host": "example.org",
            "port": 443,
            "enabled": True,
        }
        clean = sanitize_obj(document)
        self.assertEqual(clean["uuid"], "[redacted]")
        self.assertEqual(clean["password"], "[redacted]")
        self.assertEqual(clean["url"], "[redacted]")
        self.assertEqual(clean["host"], "example.org")
        self.assertEqual(clean["port"], 443)
        self.assertTrue(clean["enabled"])

    def test_redacts_nested_values(self):
        clean = sanitize_obj({"items": [{"name": f"node {UUID}"}]})
        self.assertNotIn(UUID, str(clean))


class PseudonymTest(unittest.TestCase):
    def test_stable_and_distinct(self):
        self.assertEqual(pseudonym("public-ip", "203.0.113.9"),
                         pseudonym("public-ip", "203.0.113.9"))
        self.assertNotEqual(pseudonym("public-ip", "203.0.113.9"),
                            pseudonym("public-ip", "203.0.113.10"))
        self.assertNotIn("203.0.113.9", pseudonym("public-ip", "203.0.113.9"))


class IpPolicyTest(unittest.TestCase):
    def test_private_address_is_not_exposed(self):
        label = IpPolicy().label("192.168.1.132")
        self.assertTrue(label.startswith("private-ip-"))
        self.assertNotIn("192.168.1.132", label)

    def test_public_address_is_pseudonymized(self):
        label = IpPolicy().label("93.184.216.34")
        self.assertTrue(label.startswith("public-ip-"))
        self.assertNotIn("93.184.216.34", label)

    def test_domain_host_is_kept(self):
        self.assertEqual(IpPolicy().host_label("vpn.example.org"), "vpn.example.org")

    def test_ip_host_is_pseudonymized(self):
        label = IpPolicy().host_label("198.51.100.7")
        self.assertTrue(label.startswith("server-ip-"))
        self.assertNotIn("198.51.100.7", label)


class ScanTest(unittest.TestCase):
    def test_clean_file_passes(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "clean.txt"
            path.write_text("state=applied probes=3\n", encoding="utf-8")
            self.assertEqual(scan_paths([str(path)]), [])
            assert_clean([str(path)])

    def test_injected_secret_is_found(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "leak.txt"
            path.write_text(f"first line\nuuid={UUID}\n", encoding="utf-8")
            findings = scan_paths([str(path)])
            self.assertTrue(findings)
            self.assertEqual(findings[0].line, 2)
            with self.assertRaises(SanitizationError) as caught:
                assert_clean([str(path)])
            self.assertNotIn(UUID, str(caught.exception))

    def test_known_literal_is_found(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "literal.txt"
            path.write_text("value s3cr3t-value-123\n", encoding="utf-8")
            findings = scan_paths([str(path)], known_secrets=["s3cr3t-value-123"])
            self.assertEqual(findings[0].rule, "known-secret")


if __name__ == "__main__":
    unittest.main()
