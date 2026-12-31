package model

import (
	"testing"
	"time"
)

// A limit's level is the worse of the agent's word and the figure: either
// can come without the other.
func TestLimitLevel(t *testing.T) {
	for _, tc := range []struct {
		status string
		used   float64 // -1 is not told
		want   LimitLevel
	}{
		{"", -1, LimitUnknown}, {"half-baked", -1, LimitUnknown}, {"allowed", -1, LimitOK}, {"", 0, LimitOK}, {"half-baked", 0.5, LimitOK},
		{"allowed", 0.79, LimitOK}, {"allowed", 0.8, LimitNear}, {"allowed_warning", 0.3, LimitNear}, {"allowed_warning", -1, LimitNear},
		{"allowed", 1, LimitReached}, {"allowed_warning", 1.2, LimitReached}, {"rejected", 0.4, LimitReached}, {"rejected", -1, LimitReached},
	} {
		l := Limit{Status: tc.status}
		if tc.used >= 0 {
			l.Utilization = &tc.used
		}
		if got := l.Level(); got != tc.want {
			t.Errorf("%q, %v used: level %d, want %d", tc.status, tc.used, got, tc.want)
		}
	}
}

// A limit counts for a while that goes by its window's length, and never
// once the window has reset; one that is reached or nearly so until then.
func TestLimitStaleAt(t *testing.T) {
	seen := time.Date(2027, 3, 8, 6, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		window, resets, want time.Duration
	}{
		{0, 0, 30 * time.Minute}, {time.Hour, 0, 15 * time.Minute}, {5 * time.Hour, 0, 30 * time.Minute}, {24 * time.Hour, 0, 144 * time.Minute},
		{7 * 24 * time.Hour, 0, 6 * time.Hour}, {7 * 24 * time.Hour, 48 * time.Hour, 6 * time.Hour},
		{5 * time.Hour, 10 * time.Minute, 10 * time.Minute}, {0, -time.Hour, -time.Hour},
	} {
		l := Limit{Window: tc.window, Seen: seen}
		if tc.resets != 0 {
			l.ResetsAt = seen.Add(tc.resets)
		}
		if got := l.StaleAt().Sub(seen); got != tc.want {
			t.Errorf("a window of %v that resets in %v counts for %v, want %v", tc.window, tc.resets, got, tc.want)
		}
	}
	const week = 7 * 24 * time.Hour
	for _, tc := range []struct {
		l            Limit
		resets, want time.Duration
	}{
		{Limit{Status: LimitRejected}, week, week}, {Limit{Utilization: new(0.8)}, week, week}, {Limit{Status: LimitAllowed, Utilization: new(0.79)}, week, 6 * time.Hour},
		{Limit{Status: LimitWarning, Utilization: new(0.5)}, week, 6 * time.Hour}, // a warning of the pace, which can slow down
		{Limit{Status: LimitRejected}, 0, 6 * time.Hour},                          // until who knows when
	} {
		tc.l.Window, tc.l.Seen = week, seen
		if tc.resets != 0 {
			tc.l.ResetsAt = seen.Add(tc.resets)
		}
		if got := tc.l.StaleAt().Sub(seen); got != tc.want {
			t.Errorf("%+v counts for %v, want %v", tc.l, got, tc.want)
		}
	}
	l := Limit{ResetsAt: seen}
	if l.Reset(seen.Add(-time.Second)) || !l.Reset(seen) || (Limit{}).Reset(seen) {
		t.Error("a window is over from its reset on, and one with none told never")
	}
}
