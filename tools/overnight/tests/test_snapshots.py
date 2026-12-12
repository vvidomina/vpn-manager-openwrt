import unittest

from vpmon.redact import IpPolicy
from vpmon.snapshots import build_snapshot, classify_update, compare


def server(server_id, host="vpn.example.org", port=443, order=1, name="node"):
    return {
        "id": server_id,
        "subscription_id": "sub_1",
        "protocol": "vless",
        "host": host,
        "port": port,
        "transport": "tcp",
        "security": "reality",
        "name": name,
        "order": order,
        "enabled": True,
        "restricted": False,
        "has_credentials": True,
    }


def snapshot(servers):
    return {"servers": servers}


class CompareTest(unittest.TestCase):
    def test_unchanged(self):
        result = compare(snapshot([server("srv_1")]), snapshot([server("srv_1")]))
        self.assertEqual(result["outcome"], "unchanged")

    def test_reordered_is_not_add_remove(self):
        result = compare(
            snapshot([server("srv_1", order=1), server("srv_2", order=2)]),
            snapshot([server("srv_2", order=1), server("srv_1", order=2)]),
        )
        self.assertEqual(result["outcome"], "reordered")
        self.assertEqual(result["added"], [])
        self.assertEqual(result["removed"], [])
        self.assertEqual(sorted(result["order_changed"]), ["srv_1", "srv_2"])

    def test_metadata_only(self):
        result = compare(
            snapshot([server("srv_1", name="old")]),
            snapshot([server("srv_1", name="new")]),
        )
        self.assertEqual(result["outcome"], "metadata_only")
        self.assertEqual(result["metadata_changed"], ["srv_1"])

    def test_added_and_removed(self):
        result = compare(snapshot([server("srv_1")]), snapshot([server("srv_2")]))
        self.assertEqual(result["outcome"], "server_set_changed")
        self.assertEqual(result["added"], ["srv_2"])
        self.assertEqual(result["removed"], ["srv_1"])

    def test_connection_change_is_not_metadata(self):
        result = compare(
            snapshot([server("srv_1", port=443)]),
            snapshot([server("srv_1", port=8443)]),
        )
        self.assertEqual(result["outcome"], "server_set_changed")
        self.assertEqual(result["connection_changed"], ["srv_1"])


class BuildSnapshotTest(unittest.TestCase):
    def test_ip_host_is_pseudonymized_and_domain_kept(self):
        document = build_snapshot(
            "2026-12-12T00:00:00Z",
            {"selection": {"strategy": "random", "application_state": "applied"}},
            [server("srv_1", host="198.51.100.7"), server("srv_2", host="vpn.example.org")],
            [{"id": "sub_1", "name": "main", "state": "ok", "servers": 2}],
            {"enabled": False, "interval_hours": 3},
            {"strategy": "random"},
            {"items": [], "assignments": [{"server_id": "srv_1", "profile_id": "prf_default"}]},
            IpPolicy(),
        )
        hosts = [item["host"] for item in document["servers"]]
        self.assertTrue(hosts[0].startswith("server-ip-"))
        self.assertEqual(hosts[1], "vpn.example.org")
        self.assertEqual(document["assignments"][0]["profile_id"], "prf_default")
        self.assertEqual(document["autoupdate"]["interval_hours"], 3)


class ClassifyUpdateTest(unittest.TestCase):
    def test_download_failed(self):
        outcome = classify_update(
            {"state": "ok"},
            {"state": "failed", "last_error": "download failed: timeout"},
            None,
            None,
        )
        self.assertEqual(outcome, "download_failed")

    def test_persistence_failed(self):
        outcome = classify_update(
            {"state": "ok"},
            {"state": "failed", "last_error": "storage write failed"},
            None,
            None,
        )
        self.assertEqual(outcome, "persistence_failed")

    def test_validation_rejected(self):
        outcome = classify_update(
            {"state": "ok"},
            {"state": "failed", "last_error": "validation rejected: empty response"},
            None,
            None,
        )
        self.assertEqual(outcome, "validation_rejected")

    def test_rejected_all(self):
        outcome = classify_update(
            {"state": "ok"},
            {"state": "ok"},
            {"accepted": 0, "rejected": [{"index": 1, "reason": "unsupported scheme"}]},
            None,
        )
        self.assertEqual(outcome, "rejected_all")

    def test_partial_rejection(self):
        outcome = classify_update(
            {"state": "ok"},
            {"state": "ok"},
            {"accepted": 2, "rejected": [{"index": 3, "reason": "unsupported scheme"}]},
            {"outcome": "unchanged"},
        )
        self.assertEqual(outcome, "partial_rejection")

    def test_unchanged_and_changed(self):
        self.assertEqual(
            classify_update({"state": "ok"}, {"state": "ok"}, {"accepted": 1, "rejected": []},
                            {"outcome": "unchanged"}),
            "unchanged",
        )
        self.assertEqual(
            classify_update({"state": "ok"}, {"state": "ok"}, {"accepted": 2, "rejected": []},
                            {"outcome": "server_set_changed"}),
            "server_set_changed",
        )


if __name__ == "__main__":
    unittest.main()
