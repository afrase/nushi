package api

import (
	"reflect"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// An app before API 209 has only an agent and a window's name to tell two
// limits apart by, and Claude's words for how one stands.
func TestLimitsForAnOlderApp(t *testing.T) {
	const day = 24 * time.Hour
	now := time.UnixMilli(1_800_000_000_000)
	limits := []model.Limit{
		{Agent: "claude", Kind: "five_hour", Window: 5 * time.Hour, Status: "allowed", Utilization: new(0.85), ResetsAt: now.Add(time.Hour), Seen: now},
		{Agent: "claude", Kind: "seven_day", Window: 7 * day, Status: "allowed", Utilization: new(0.2), ResetsAt: now, Seen: now.Add(-day)},
		{Agent: "claude", Kind: "seven_day_opus", Name: "Opus", Window: 7 * day, Status: "rejected", Seen: now},
		{Agent: "claude", ID: "Rye 2", Kind: "model_scoped", Name: "Rye 2", Window: 7 * day, Utilization: new(0.1), Seen: now},
		{Agent: "codex", ID: "codex", Kind: "primary", Window: 5 * time.Hour, Utilization: new(0.0), Seen: now},
		{Agent: "codex", ID: "codex", Kind: "secondary", Window: 7 * day, Seen: now},
		{Agent: "codex", ID: "codex", Kind: "individual", Utilization: new(1.0), Seen: now},
		{Agent: "codex", ID: "codex_month", Kind: "primary", Window: 30 * day, Seen: now},
		{Agent: "codex", ID: "codex_rye", Name: "Rye", Kind: "primary", Window: 3 * time.Hour, Seen: now},
		{Agent: "codex", ID: "codex_rye", Name: "Rye", Kind: "secondary", Seen: now},
		{Agent: "codex", ID: "codex_rye", Name: "Rye", Status: "rejected", Seen: now},
		{Agent: "codex", ID: "codex_malt", Kind: "primary", Window: 5 * time.Hour, Utilization: new(0.9), Seen: now}, // no name of its own: a second "5-hour"
		{Agent: "codex", ID: "codex_oats", Name: "Oats", Status: "rejected", Seen: now.Add(-time.Hour)},              // for how long, nobody said
		{Agent: "codex", ID: "codex_oats", Name: "Oats", Kind: "primary", Window: 7 * day, Utilization: new(0.4), ResetsAt: now.Add(day), Seen: now.Add(-day)},
	}
	type row struct {
		agent, kind, status string
		used                float64
	}
	var got []row
	for _, l := range reportProto(model.UsageReport{Limits: limits}, now).GetLimits() {
		used := -1.0
		if l.Utilization != nil {
			used = l.GetUtilization()
		}
		got = append(got, row{l.GetAgent(), l.GetKind(), l.GetStatus(), used})
		if l.GetSeen() == 0 {
			t.Errorf("no time seen: %v", l)
		}
	}
	want := []row{
		{"claude", "five_hour", "allowed_warning", 0.85}, {"claude", "seven_day", "", -1}, {"claude", "seven_day_opus", "rejected", -1}, {"claude", "weekly, Rye 2", "allowed", 0.1},
		{"codex", "five_hour", "allowed", 0}, {"codex", "seven_day", "", -1}, {"codex", "individual", "rejected", 1}, {"codex", "30-day", "", -1},
		{"codex", "3-hour, Rye", "", -1}, {"codex", "secondary, Rye", "", -1}, {"codex", "Rye", "rejected", -1},
		{"codex", "Oats", "", -1}, {"codex", "weekly, Oats", "allowed", 0.4},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("limits\n%+v, want\n%+v", got, want)
	}
}
