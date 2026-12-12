import unittest

from vpmon.cleanup import execute_cleanup, plan_cleanup

BASELINE = {"subscriptions": ["sub_keep"]}


class FakeUbus:
    def __init__(self):
        self.calls = []

    def call(self, obj, method, params=None, timeout=None):
        self.calls.append((obj, method, dict(params or {})))
        return {"ok": True}


class FakeRouter:
    def __init__(self):
        self.ubus = FakeUbus()


class PlanTest(unittest.TestCase):
    def test_baseline_is_preserved(self):
        plan = plan_cleanup(BASELINE, [{"id": "sub_keep", "name": "main"}], "vpmon-")
        self.assertTrue(plan.safe)
        self.assertEqual(plan.remove, [])
        self.assertEqual(plan.keep, ["sub_keep"])

    def test_marked_object_is_removed(self):
        plan = plan_cleanup(
            BASELINE,
            [{"id": "sub_keep", "name": "main"}, {"id": "sub_test", "name": "vpmon-test"}],
            "vpmon-",
        )
        self.assertTrue(plan.safe)
        self.assertEqual([item["id"] for item in plan.remove], ["sub_test"])

    def test_foreign_object_is_refused(self):
        plan = plan_cleanup(
            BASELINE,
            [{"id": "sub_other", "name": "owner subscription"}],
            "vpmon-",
        )
        self.assertFalse(plan.safe)
        self.assertTrue(plan.refusals)
        self.assertEqual(plan.remove, [])

    def test_idempotent_second_plan(self):
        current = [{"id": "sub_keep", "name": "main"}]
        first = plan_cleanup(BASELINE, current, "vpmon-")
        second = plan_cleanup(BASELINE, current, "vpmon-")
        self.assertEqual(first.describe(), second.describe())
        self.assertEqual(second.remove, [])


class ExecuteTest(unittest.TestCase):
    def test_execute_removes_only_marked(self):
        router = FakeRouter()
        plan = plan_cleanup(
            BASELINE,
            [{"id": "sub_keep", "name": "main"}, {"id": "sub_test", "name": "vpmon-test"}],
            "vpmon-",
        )
        result = execute_cleanup(plan, router)
        self.assertTrue(result["executed"])
        self.assertEqual(result["removed"], ["sub_test"])
        self.assertEqual(len(router.ubus.calls), 1)
        self.assertEqual(router.ubus.calls[0][1], "remove")
        self.assertTrue(router.ubus.calls[0][2]["confirm"])

    def test_execute_refuses_ambiguous_plan(self):
        router = FakeRouter()
        plan = plan_cleanup(BASELINE, [{"id": "sub_other", "name": "owner"}], "vpmon-")
        result = execute_cleanup(plan, router)
        self.assertFalse(result["executed"])
        self.assertEqual(router.ubus.calls, [])


if __name__ == "__main__":
    unittest.main()
