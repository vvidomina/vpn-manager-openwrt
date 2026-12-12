"""Narrow, explicit cleanup of test-created objects.

Cleanup is a separate command. It never runs on Ctrl+C. It removes only
subscriptions that are absent from the baseline snapshot and carry the explicit
test marker. If any current object is neither in the baseline nor marked, the
plan refuses everything and asks the owner.
"""

from __future__ import annotations

from dataclasses import dataclass, field

from .router import Router, RouterUnavailable


@dataclass
class CleanupPlan:
    remove: list[dict] = field(default_factory=list)
    keep: list[str] = field(default_factory=list)
    refusals: list[str] = field(default_factory=list)

    @property
    def safe(self) -> bool:
        return not self.refusals

    def describe(self) -> dict:
        return {
            "safe": self.safe,
            "remove": [item.get("id") for item in self.remove],
            "keep": self.keep,
            "refusals": self.refusals,
        }


def plan_cleanup(baseline: dict, current: list[dict], marker: str) -> CleanupPlan:
    baseline_ids = {str(item) for item in baseline.get("subscriptions") or []}
    plan = CleanupPlan()
    for item in current:
        sub_id = str(item.get("id") or "")
        name = str(item.get("name") or "")
        if not sub_id:
            plan.refusals.append("a subscription record has no id")
            continue
        if sub_id in baseline_ids:
            plan.keep.append(sub_id)
            continue
        if name.startswith(marker):
            plan.remove.append(item)
            continue
        plan.refusals.append(
            f"subscription {sub_id} is not in the baseline and has no test marker"
        )
    return plan


def execute_cleanup(plan: CleanupPlan, router: Router) -> dict:
    if not plan.safe:
        return {"executed": False, "removed": [], "reason": "ambiguous objects; owner input required"}
    removed = []
    for item in plan.remove:
        sub_id = str(item.get("id"))
        try:
            router.ubus.call(
                "vpnmanager.subscriptions", "remove", {"id": sub_id, "confirm": True}
            )
        except RouterUnavailable as exc:
            return {
                "executed": False,
                "removed": removed,
                "reason": f"remove failed for {sub_id}: {exc.kind}",
            }
        removed.append(sub_id)
    return {"executed": True, "removed": removed, "reason": ""}
