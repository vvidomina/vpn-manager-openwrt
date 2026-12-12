import tempfile
import unittest
from pathlib import Path

from vpmon.events import EventRecorder, read_events

UUID = "11111111-2222-3333-4444-555555555555"


class RecorderTest(unittest.TestCase):
    def test_append_only_and_sequence(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "events.jsonl"
            with EventRecorder(path) as recorder:
                recorder.record("first", value=1)
                recorder.record("second", value=2)
            events = read_events(path)
            self.assertEqual([event["seq"] for event in events], [1, 2])
            self.assertEqual(events[0]["event"], "first")

    def test_secret_is_redacted_before_write(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "events.jsonl"
            with EventRecorder(path) as recorder:
                recorder.record("probe", detail=f"uuid={UUID}", uuid=UUID)
            text = path.read_text(encoding="utf-8")
            self.assertNotIn(UUID, text)
            self.assertIn("[redacted", text)

    def test_reopen_appends(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "events.jsonl"
            with EventRecorder(path) as recorder:
                recorder.record("first")
            with EventRecorder(path) as recorder:
                recorder.record("second")
            self.assertEqual(len(read_events(path)), 2)


if __name__ == "__main__":
    unittest.main()
