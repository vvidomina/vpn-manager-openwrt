import unittest

from vpmon.duration import (
    DEFAULT_DURATION_SECONDS,
    DURATION_PRESETS,
    DurationError,
    format_duration,
    parse_duration,
)


class DurationParseTests(unittest.TestCase):
    def test_presets(self):
        self.assertEqual(parse_duration("5m"), 5 * 60)
        self.assertEqual(parse_duration("30m"), 30 * 60)
        self.assertEqual(parse_duration("1h"), 3600)
        self.assertEqual(parse_duration("3h"), 3 * 3600)
        self.assertEqual(parse_duration("6h"), 6 * 3600)
        self.assertEqual(parse_duration("10h"), 10 * 3600)
        self.assertEqual(parse_duration("12h"), 12 * 3600)
        self.assertEqual(parse_duration("24h"), 24 * 3600)

    def test_default_duration_is_ten_hours(self):
        self.assertEqual(DEFAULT_DURATION_SECONDS, 10 * 60 * 60)

    def test_custom_seconds(self):
        self.assertEqual(parse_duration("3600"), 3600)
        self.assertEqual(parse_duration(120), 120)
        self.assertEqual(parse_duration(90.0), 90)

    def test_compound(self):
        self.assertEqual(parse_duration("1h30m"), 3600 + 1800)
        self.assertEqual(parse_duration("2h 15m"), 2 * 3600 + 15 * 60)

    def test_invalid_rejected(self):
        for value in ("", "abc", "0", "-5", "10x", None):
            with self.assertRaises((DurationError, ValueError)):
                parse_duration(value)

    def test_negative_rejected(self):
        for value in ("-5", "-1", "-1h", "-1h30m", "-30m", -5, -1.0):
            with self.assertRaises((DurationError, ValueError)):
                parse_duration(value)

    def test_format(self):
        self.assertEqual(format_duration(3600), "1h")
        self.assertEqual(format_duration(600), "10m")
        self.assertEqual(format_duration(90), "1m30s")

    def test_presets_contains_all_required(self):
        for key in ("5m", "30m", "1h", "3h", "6h", "10h", "12h", "24h"):
            self.assertIn(key, DURATION_PRESETS)


if __name__ == "__main__":
    unittest.main()
