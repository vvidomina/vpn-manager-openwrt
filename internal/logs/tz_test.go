package logs

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTimezoneService(t *testing.T, tzContent string) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	tzPath := filepath.Join(dir, "TZ")
	if err := os.WriteFile(tzPath, []byte(tzContent), 0o600); err != nil {
		t.Fatal(err)
	}
	svc, err := New(Options{
		LogDir:       dir,
		StatusPath:   filepath.Join(dir, "logrotate.status"),
		TimezoneFile: tzPath,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc, dir
}

func writeStatusForApp(t *testing.T, dir, when string) {
	t.Helper()
	path := filepath.Join(dir, SourceVPNManager)
	body := fmt.Sprintf("logrotate state -- version 2\n\"%s\" %s\n", path, when)
	if err := os.WriteFile(filepath.Join(dir, "logrotate.status"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func rotationFor(t *testing.T, tzContent, when string) string {
	t.Helper()
	svc, dir := newTimezoneService(t, tzContent)
	writeStatusForApp(t, dir, when)
	res, err := svc.Rotation(context.Background())
	if err != nil {
		t.Fatalf("Rotation: %v", err)
	}
	return res.LastRun
}

func requireLastRun(t *testing.T, got, want, wantUTC string, wantOffset int) {
	t.Helper()
	if got != want {
		t.Fatalf("last_run = %q, want %q", got, want)
	}
	parsed, err := time.Parse(time.RFC3339, got)
	if err != nil {
		t.Fatalf("parse last_run %q: %v", got, err)
	}
	if gotUTC := parsed.UTC().Format(time.RFC3339); gotUTC != wantUTC {
		t.Fatalf("last_run UTC instant = %q, want %q", gotUTC, wantUTC)
	}
	if _, offset := parsed.Zone(); offset != wantOffset {
		t.Fatalf("last_run offset = %d, want %d", offset, wantOffset)
	}
}

type countingSpaceReader struct {
	remaining int
	total     int
}

func (r *countingSpaceReader) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, io.EOF
	}
	n := len(p)
	if n > r.remaining {
		n = r.remaining
	}
	for i := 0; i < n; i++ {
		p[i] = ' '
	}
	r.remaining -= n
	r.total += n
	return n, nil
}

func TestRotationLocalTimestampBecomesCorrectInstant(t *testing.T) {
	got := rotationFor(t, "MSK-3\n", "2026-12-16-20:0:0")
	if got != "2026-12-16T20:00:00+03:00" {
		t.Fatalf("last_run = %q, want 2026-12-16T20:00:00+03:00", got)
	}
	parsed, err := time.Parse(time.RFC3339, got)
	if err != nil {
		t.Fatalf("RFC3339 parse: %v", err)
	}
	want := time.Date(2026, 12, 16, 17, 0, 0, 0, time.UTC)
	if !parsed.Equal(want) {
		t.Fatalf("instant = %s, want %s", parsed.UTC().Format(time.RFC3339), want.Format(time.RFC3339))
	}
}

func TestRotationSameWallTimeTwoRouterTimezones(t *testing.T) {
	moscow := rotationFor(t, "MSK-3", "2026-12-16-20:0:0")
	newYork := rotationFor(t, "EST5", "2026-12-16-20:0:0")
	if moscow != "2026-12-16T20:00:00+03:00" {
		t.Fatalf("Moscow last_run = %q", moscow)
	}
	if newYork != "2026-12-16T20:00:00-05:00" {
		t.Fatalf("New York last_run = %q", newYork)
	}
	m, err := time.Parse(time.RFC3339, moscow)
	if err != nil {
		t.Fatal(err)
	}
	ny, err := time.Parse(time.RFC3339, newYork)
	if err != nil {
		t.Fatal(err)
	}
	if m.Equal(ny) {
		t.Fatalf("different router zones produced the same instant: %s", m.UTC())
	}
	if !m.Equal(time.Date(2026, 12, 16, 17, 0, 0, 0, time.UTC)) {
		t.Fatalf("Moscow instant = %s", m.UTC())
	}
	if !ny.Equal(time.Date(2026, 12, 17, 1, 0, 0, 0, time.UTC)) {
		t.Fatalf("New York instant = %s", ny.UTC())
	}
	// Fractional POSIX offset.
	india := rotationFor(t, "IST-5:30", "2026-12-16-20:0:0")
	if india != "2026-12-16T20:00:00+05:30" {
		t.Fatalf("India last_run = %q", india)
	}
}

func TestRotationDSTJulianJRule(t *testing.T) {
	// J60 is March 1 in every year; J300 is October 27. Leap days are not
	// counted by the J form.
	const tz = "STD-1DST,J60,J300/2"
	cases := []struct {
		wall       string
		want       string
		wantUTC    string
		wantOffset int
	}{
		// 2028 is a leap year: February 29 is still standard time.
		{"2028-2-29-3:0:0", "2028-02-29T03:00:00+01:00", "2028-02-29T02:00:00Z", 3600},
		{"2028-3-1-1:30:0", "2028-03-01T01:30:00+01:00", "2028-03-01T00:30:00Z", 3600},
		{"2028-3-1-3:0:0", "2028-03-01T03:00:00+02:00", "2028-03-01T01:00:00Z", 7200},
		{"2028-10-27-1:0:0", "2028-10-27T01:00:00+02:00", "2028-10-26T23:00:00Z", 7200},
		{"2028-10-27-2:30:0", "2028-10-27T02:30:00+01:00", "2028-10-27T01:30:00Z", 3600},
		// Non-leap year: J60 remains March 1.
		{"2027-2-28-3:0:0", "2027-02-28T03:00:00+01:00", "2027-02-28T02:00:00Z", 3600},
		{"2027-3-1-3:0:0", "2027-03-01T03:00:00+02:00", "2027-03-01T01:00:00Z", 7200},
	}
	for _, tc := range cases {
		got := rotationFor(t, tz, tc.wall)
		requireLastRun(t, got, tc.want, tc.wantUTC, tc.wantOffset)
	}
}

func TestRotationDSTJulianNRule(t *testing.T) {
	// N59 is zero-based day 59: February 29 in a leap year and March 1 in a
	// non-leap year. N300 is October 27 in a leap year and October 28 in a
	// non-leap year because leap days are counted.
	const tz = "STD-1DST,59,300/2"
	cases := []struct {
		wall       string
		want       string
		wantUTC    string
		wantOffset int
	}{
		// Leap year: DST starts on February 29 at 02:00 standard time.
		{"2028-2-28-12:0:0", "2028-02-28T12:00:00+01:00", "2028-02-28T11:00:00Z", 3600},
		{"2028-2-29-1:30:0", "2028-02-29T01:30:00+01:00", "2028-02-29T00:30:00Z", 3600},
		{"2028-2-29-3:30:0", "2028-02-29T03:30:00+02:00", "2028-02-29T01:30:00Z", 7200},
		// Non-leap year: N59 starts on March 1, not February 28.
		{"2027-2-28-12:0:0", "2027-02-28T12:00:00+01:00", "2027-02-28T11:00:00Z", 3600},
		{"2027-3-1-1:30:0", "2027-03-01T01:30:00+01:00", "2027-03-01T00:30:00Z", 3600},
		{"2027-3-1-3:0:0", "2027-03-01T03:00:00+02:00", "2027-03-01T01:00:00Z", 7200},
		// Non-leap year: N300 ends on October 28, not October 27.
		{"2027-10-27-1:0:0", "2027-10-27T01:00:00+02:00", "2027-10-26T23:00:00Z", 7200},
		{"2027-10-28-1:0:0", "2027-10-28T01:00:00+02:00", "2027-10-27T23:00:00Z", 7200},
		{"2027-10-28-2:30:0", "2027-10-28T02:30:00+01:00", "2027-10-28T01:30:00Z", 3600},
	}
	for _, tc := range cases {
		got := rotationFor(t, tz, tc.wall)
		requireLastRun(t, got, tc.want, tc.wantUTC, tc.wantOffset)
	}
}

func TestRotationDSTSouthernHemisphere(t *testing.T) {
	// Australia/Sydney rules: DST starts first Sunday in October at 02:00
	// standard time and ends first Sunday in April at 03:00 DST. The interval
	// crosses the calendar year boundary.
	const tz = "AEST-10AEDT,M10.1.0,M4.1.0/3"
	cases := []struct {
		wall       string
		want       string
		wantUTC    string
		wantOffset int
	}{
		// 2026-10-04 is the first Sunday in October.
		{"2026-10-4-1:30:0", "2026-10-04T01:30:00+10:00", "2026-10-03T15:30:00Z", 10 * 3600},
		{"2026-10-4-3:30:0", "2026-10-04T03:30:00+11:00", "2026-10-03T16:30:00Z", 11 * 3600},
		// New Year's Day is inside the DST interval.
		{"2027-1-1-12:0:0", "2027-01-01T12:00:00+11:00", "2027-01-01T01:00:00Z", 11 * 3600},
		// 2027-04-04 is the first Sunday in April.
		{"2027-4-4-1:30:0", "2027-04-04T01:30:00+11:00", "2027-04-03T14:30:00Z", 11 * 3600},
		{"2027-4-4-3:30:0", "2027-04-04T03:30:00+10:00", "2027-04-03T17:30:00Z", 10 * 3600},
	}
	for _, tc := range cases {
		got := rotationFor(t, tz, tc.wall)
		requireLastRun(t, got, tc.want, tc.wantUTC, tc.wantOffset)
	}
}

func TestRotationDSTTransition(t *testing.T) {
	// Europe/Berlin rules in POSIX form: CET-1CEST, last Sunday March/October.
	const berlinTZ = "CET-1CEST,M3.5.0,M10.5.0/3"
	cases := []struct {
		wall string
		want string
	}{
		{"2026-3-29-1:30:0", "2026-03-29T01:30:00+01:00"},
		{"2026-3-29-3:30:0", "2026-03-29T03:30:00+02:00"},
		{"2026-10-25-1:30:0", "2026-10-25T01:30:00+02:00"},
		{"2026-10-25-3:30:0", "2026-10-25T03:30:00+01:00"},
	}
	berlin, berlinErr := time.LoadLocation("Europe/Berlin")
	for _, tc := range cases {
		got := rotationFor(t, berlinTZ, tc.wall)
		if got != tc.want {
			t.Fatalf("wall %s: last_run = %q, want %q", tc.wall, got, tc.want)
		}
		parsed, err := time.Parse(time.RFC3339, got)
		if err != nil {
			t.Fatal(err)
		}
		// Verify the wall clock survives the round trip and the instant is
		// consistent with the system timezone database when one is available.
		wallParsed, err := time.ParseInLocation("2006-1-2-15:4:5", tc.wall, time.UTC)
		if err != nil {
			t.Fatalf("parse test wall %q: %v", tc.wall, err)
		}
		if parsed.Year() != wallParsed.Year() || parsed.Month() != wallParsed.Month() ||
			parsed.Day() != wallParsed.Day() || parsed.Hour() != wallParsed.Hour() ||
			parsed.Minute() != wallParsed.Minute() || parsed.Second() != wallParsed.Second() {
			t.Fatalf("wall %s: parsed local fields = %s", tc.wall, parsed.Format(time.RFC3339))
		}
		if berlinErr == nil {
			want := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), parsed.Hour(),
				parsed.Minute(), parsed.Second(), 0, berlin)
			if !parsed.Equal(want) {
				t.Fatalf("wall %s: instant %s differs from Europe/Berlin %s", tc.wall,
					parsed.UTC().Format(time.RFC3339), want.UTC().Format(time.RFC3339))
			}
		}
	}
}

func TestRotationInvalidAndMissingStatusPreserveBehavior(t *testing.T) {
	ctx := context.Background()
	svc, dir := newTimezoneService(t, "MSK-3")
	res, err := svc.Rotation(ctx)
	if err != nil || res.ThresholdMB != ThresholdMB || res.LastRun != "" {
		t.Fatalf("missing status: %+v err=%v", res, err)
	}

	bad := fmt.Sprintf("logrotate state -- version 2\n\"%s\" not-a-date\n\"%s\" 2026-13-40-99:99:99\n\"/etc/other\" 2027-1-1-0:0:0\n",
		filepath.Join(dir, SourceVPNManager), filepath.Join(dir, SourceVPNManager))
	if err := os.WriteFile(filepath.Join(dir, "logrotate.status"), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err = svc.Rotation(ctx)
	if err != nil || res.LastRun != "" {
		t.Fatalf("invalid status entries: %+v err=%v", res, err)
	}

	// Missing or malformed /etc/TZ must keep the previous time.Local behavior.
	for _, tc := range []struct {
		name    string
		content string
		missing bool
	}{
		{"invalid", "not a timezone\n", false},
		{"missing", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tzPath := filepath.Join(dir, "TZ")
			if !tc.missing {
				if err := os.WriteFile(tzPath, []byte(tc.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			svc, err := New(Options{
				LogDir:       dir,
				StatusPath:   filepath.Join(dir, "logrotate.status"),
				TimezoneFile: tzPath,
			})
			if err != nil {
				t.Fatal(err)
			}
			writeStatusForApp(t, dir, "2026-12-16-4:0:0")
			res, err := svc.Rotation(ctx)
			if err != nil {
				t.Fatal(err)
			}
			want := time.Date(2026, 12, 16, 4, 0, 0, 0, time.Local).Format(time.RFC3339)
			if res.LastRun != want {
				t.Fatalf("fallback last_run = %q, want %q", res.LastRun, want)
			}
		})
	}
}

func TestRouterZoneBoundedReadAndFallback(t *testing.T) {
	const valid = "MSK-3"
	atLimit := valid + strings.Repeat(" ", maxTZBytes-len(valid))
	if len(atLimit) != maxTZBytes {
		t.Fatalf("at-limit fixture length = %d, want %d", len(atLimit), maxTZBytes)
	}
	overLimit := valid + strings.Repeat(" ", maxTZBytes-len(valid)+1)
	if len(overLimit) != maxTZBytes+1 {
		t.Fatalf("over-limit fixture length = %d, want %d", len(overLimit), maxTZBytes+1)
	}

	// Input exactly at the limit still follows normal parser rules.
	requireLastRun(t, rotationFor(t, atLimit, "2026-12-16-20:0:0"),
		"2026-12-16T20:00:00+03:00", "2026-12-16T17:00:00Z", 3*3600)

	dir := t.TempDir()
	overPath := filepath.Join(dir, "TZ-over")
	if err := os.WriteFile(overPath, []byte(overLimit), 0o600); err != nil {
		t.Fatal(err)
	}
	if zone := loadRouterZone(overPath); zone != nil {
		t.Fatal("oversized timezone file accepted")
	}

	// Missing and unreadable paths return nil and keep the time.Local fallback.
	missingPath := filepath.Join(dir, "missing-TZ")
	if zone := loadRouterZone(missingPath); zone != nil {
		t.Fatal("missing timezone file accepted")
	}
	unreadablePath := filepath.Join(dir, "TZ-dir")
	if err := os.Mkdir(unreadablePath, 0o700); err != nil {
		t.Fatal(err)
	}
	if zone := loadRouterZone(unreadablePath); zone != nil {
		t.Fatal("unreadable timezone path accepted")
	}
	for _, tc := range []struct {
		name string
		path string
	}{
		{"missing", missingPath},
		{"unreadable", unreadablePath},
		{"oversized", overPath},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svcDir := t.TempDir()
			svc, err := New(Options{
				LogDir:       svcDir,
				StatusPath:   filepath.Join(svcDir, "logrotate.status"),
				TimezoneFile: tc.path,
			})
			if err != nil {
				t.Fatal(err)
			}
			writeStatusForApp(t, svcDir, "2026-12-16-4:0:0")
			res, err := svc.Rotation(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			want := time.Date(2026, 12, 16, 4, 0, 0, 0, time.Local).Format(time.RFC3339)
			if res.LastRun != want {
				t.Fatalf("fallback last_run = %q, want %q", res.LastRun, want)
			}
		})
	}

	// A reader with far more than the limit must not be consumed past the
	// bounded read window.
	r := &countingSpaceReader{remaining: maxTZBytes * 16}
	if zone := readRouterZone(r); zone != nil {
		t.Fatal("oversized reader accepted")
	}
	if r.total != maxTZBytes+1 {
		t.Fatalf("read %d bytes, want exactly %d bounded bytes", r.total, maxTZBytes+1)
	}
}

func TestParsePosixTZ(t *testing.T) {
	for _, tc := range []struct {
		in        string
		stdOffset int
		dstOffset int
		hasDST    bool
	}{
		{"UTC0", 0, 0, false},
		{"MSK-3", 3 * 3600, 0, false},
		{"EST5", -5 * 3600, 0, false},
		{"IST-5:30", 5*3600 + 30*60, 0, false},
		{"CET-1CEST,M3.5.0,M10.5.0/3", 3600, 7200, true},
		{"EST5EDT,M3.2.0,M11.1.0", -5 * 3600, -4 * 3600, true},
		{"<+03>-3", 3 * 3600, 0, false},
	} {
		z, err := parsePosixTZ(tc.in)
		if err != nil {
			t.Fatalf("%q: %v", tc.in, err)
		}
		if z.stdOffset != tc.stdOffset || z.hasDST != tc.hasDST {
			t.Fatalf("%q: got std=%d dst=%v, want std=%d dst=%v", tc.in, z.stdOffset, z.hasDST, tc.stdOffset, tc.hasDST)
		}
		if tc.hasDST && z.dstOffset != tc.dstOffset {
			t.Fatalf("%q: dst offset = %d, want %d", tc.in, z.dstOffset, tc.dstOffset)
		}
	}
	for _, bad := range []string{"", "MSK", "MSK-99", "CET-1CEST", "EST5EDT,M3.2.0", "EST5EDT,BAD", "UTC0junk"} {
		if _, err := parsePosixTZ(bad); err == nil {
			t.Fatalf("invalid timezone %q accepted", bad)
		}
	}
}
