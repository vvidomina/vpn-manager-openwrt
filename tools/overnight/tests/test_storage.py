import tempfile
import unittest
from pathlib import Path

from vpmon.storage import (
    DEFAULT_BASE_DIR,
    create_timestamped_dir,
    ensure_storage,
    windows_to_wsl,
)


class StorageTests(unittest.TestCase):
    def test_windows_path_conversion(self):
        self.assertEqual(str(windows_to_wsl("D:\\foo\\bar")), "/mnt/d/foo/bar")
        self.assertEqual(str(windows_to_wsl("C:\\VPN-Manager-Test-Results\\")),
                         "/mnt/c/VPN-Manager-Test-Results")
        # POSIX paths unchanged
        self.assertEqual(str(windows_to_wsl("/tmp/x")), "/tmp/x")

    def test_default_base_dir(self):
        from pathlib import Path
        self.assertEqual(DEFAULT_BASE_DIR, str(Path.home() / "VPN-Manager-Test-Results"))
        self.assertNotIn("/mnt/", DEFAULT_BASE_DIR)
        self.assertNotIn("D:\\", DEFAULT_BASE_DIR)

    def test_create_timestamped_dir_separate(self):
        with tempfile.TemporaryDirectory() as tmp:
            d1 = create_timestamped_dir(tmp)
            # ensure distinct even if called quickly
            import time
            time.sleep(1.1)
            d2 = create_timestamped_dir(tmp)
            self.assertNotEqual(d1, d2)
            self.assertTrue(d1.is_dir())
            self.assertTrue(d2.is_dir())

    def test_create_timestamped_dir_never_overwrites(self):
        with tempfile.TemporaryDirectory() as tmp:
            d1 = create_timestamped_dir(tmp)
            (d1 / "marker.txt").write_text("hello", encoding="utf-8")
            d2 = create_timestamped_dir(tmp)
            self.assertTrue((d1 / "marker.txt").exists())
            self.assertNotEqual(d1, d2)

    def test_create_timestamped_dir_collision_is_atomic(self):
        from datetime import datetime as _dt, timezone as _tz
        import vpmon.storage as storage_mod
        fixed = _dt(2026, 1, 1, 12, 0, 0, tzinfo=_tz.utc)

        class FixedDateTime:
            @staticmethod
            def now(tz=None):
                return fixed

        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            stamp = fixed.strftime("%Y%m%dT%H%M%SZ")
            (base / stamp).mkdir()
            (base / (stamp + "-1")).mkdir()
            orig = storage_mod.datetime
            storage_mod.datetime = FixedDateTime
            try:
                created = create_timestamped_dir(tmp)
            finally:
                storage_mod.datetime = orig
            self.assertEqual(created.name, stamp + "-2")
            self.assertTrue(created.is_dir())

    def test_ensure_storage_ok(self):
        with tempfile.TemporaryDirectory() as tmp:
            resolved, err = ensure_storage(tmp)
            self.assertIsNone(err)
            self.assertTrue(resolved.is_dir())

    def test_ensure_storage_failure_no_fallback(self):
        # Point at an unwritable path; no fallback directory is used.
        bad = "/proc/cannot/create/here"
        resolved, err = ensure_storage(bad)
        self.assertIsNotNone(err)
        self.assertFalse(resolved.exists())


if __name__ == "__main__":
    unittest.main()
