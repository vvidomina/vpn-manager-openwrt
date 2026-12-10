package subscriptions

import (
	"testing"
	"time"
)

// TestScheduleFirstRunIsNotImmediate is the REQ-134 first-run check: after
// enabling, the managed entry has no execution before the anchor, and the
// anchor is one interval after the enable instant (within the one-minute
// resolution of crond).
func TestScheduleFirstRunIsNotImmediate(t *testing.T) {
	base := time.Date(2027, 1, 15, 4, 10, 0, 0, time.UTC)
	for _, interval := range []int{6, 12, 24} {
		for _, offset := range []time.Duration{
			0,
			37 * time.Second,
			59*time.Second + 900*time.Millisecond,
			5 * time.Hour,
			23*time.Hour + 59*time.Minute,
		} {
			now := base.Add(offset)
			want := now.Truncate(time.Minute).Add(time.Duration(interval) * time.Hour)
			sched := scheduleFor(firstRun(now, interval), interval)
			got := sched.next(now)
			if got.IsZero() {
				t.Fatalf("interval %d offset %s: no execution found", interval, offset)
			}
			if !got.Equal(want) {
				t.Fatalf("interval %d offset %s: first run = %s, want %s", interval, offset, got, want)
			}
			if !got.After(now) {
				t.Fatalf("interval %d offset %s: an immediate run was scheduled at %s", interval, offset, got)
			}
			if got.Sub(now) < time.Duration(interval)*time.Hour-time.Minute {
				t.Fatalf("interval %d offset %s: first run is %s after enabling", interval, offset, got.Sub(now))
			}
		}
	}
}

// TestScheduleKeepsTheInterval checks that the following runs repeat the
// selected interval, including across midnight.
func TestScheduleKeepsTheInterval(t *testing.T) {
	base := time.Date(2027, 1, 15, 21, 40, 0, 0, time.UTC)
	for _, interval := range []int{6, 12, 24} {
		now := base
		anchor := firstRun(now, interval)
		sched := scheduleFor(anchor, interval)
		if first := sched.next(now); !first.Equal(anchor) {
			t.Fatalf("interval %d: first run = %s, want %s", interval, first, anchor)
		}
		next := anchor
		for i := 0; i < 6; i++ {
			got := sched.next(next.Add(time.Minute))
			want := next.Add(time.Duration(interval) * time.Hour)
			if !got.Equal(want) {
				t.Fatalf("interval %d step %d: run = %s, want %s", interval, i, got, want)
			}
			next = got
		}
	}
}

func TestScheduleMinutesAndHours(t *testing.T) {
	anchor := time.Date(2027, 1, 16, 2, 7, 0, 0, time.UTC)
	if got := scheduleFor(anchor, 6).String(); got != "7 2,8,14,20 * * *" {
		t.Fatalf("6-hour schedule = %q", got)
	}
	if got := scheduleFor(anchor, 12).String(); got != "7 2,14 * * *" {
		t.Fatalf("12-hour schedule = %q", got)
	}
	if got := scheduleFor(anchor, 24).String(); got != "7 2 * * *" {
		t.Fatalf("24-hour schedule = %q", got)
	}
	if got := scheduleFor(anchor, 5).String(); got != "7 2 * * *" {
		t.Fatalf("an unsupported interval must fall back to 24 hours, got %q", got)
	}
}

func TestScheduleNextRejectsEmptyHours(t *testing.T) {
	if got := (autoupdateSchedule{Minute: 5}).next(time.Now()); !got.IsZero() {
		t.Fatalf("an empty schedule returned %s", got)
	}
}
