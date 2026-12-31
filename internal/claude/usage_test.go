package claude

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

const week = 7 * 24 * time.Hour

// Claude's rate limit is read however it came, and leniently: what claude
// adds is ignored, a field of another type left out; without a status
// there's none.
func TestLimits(t *testing.T) {
	noon := time.Unix(1700000000, 0)
	for _, tc := range []struct {
		name string
		v    any
		want []model.Limit
	}{
		{"the SDK's example, off the wire", map[string]any{"resetsAt": 1700000000.0, "status": "allowed_warning", "utilization": 0.9},
			[]model.Limit{{Status: "allowed_warning", Utilization: new(0.9), ResetsAt: noon}}},
		{"in-process, with more than Nushi reads", json.RawMessage(`{"status":"allowed","rateLimitType":"five_hour","overageStatus":"rejected","isUsingOverage":false,"surpassedThreshold":0.5}`),
			[]model.Limit{{Status: "allowed", Kind: "five_hour", Window: 5 * time.Hour}}},
		{"a field of another type", map[string]any{"status": "rejected", "utilization": "90%", "resetsAt": "soon", "rateLimitType": 7},
			[]model.Limit{{Status: "rejected"}}},
		{"a week of one model", map[string]any{"status": "rejected", "rateLimitType": "seven_day_opus"},
			[]model.Limit{{Status: "rejected", Kind: "seven_day_opus", Name: "Opus", Window: week}}},
		{"each of the plan's windows", json.RawMessage(`{"status":"allowed_warning","rateLimitType":"five_hour","utilization":0.91,"resetsAt":1700000000,"unifiedWindows":{` +
			`"seven_day":{"status":"allowed","utilization":0.44},"five_hour":{"status":"allowed_warning","utilization":0.91,"resetsAt":1700000000,"surpassedThreshold":0.9}}}`),
			[]model.Limit{{Kind: "five_hour", Window: 5 * time.Hour, Status: "allowed_warning", Utilization: new(0.91), ResetsAt: noon},
				{Kind: "seven_day", Window: week, Status: "allowed", Utilization: new(0.44)}}},
		{"the limit that counts isn't among the windows", json.RawMessage(`{"status":"rejected","rateLimitType":"seven_day_opus","unifiedWindows":{"seven_day":{"utilization":0.44}}}`),
			[]model.Limit{{Kind: "seven_day", Window: week, Utilization: new(0.44)}, {Status: "rejected", Kind: "seven_day_opus", Name: "Opus", Window: week}}},
		{"windows of another shape", json.RawMessage(`{"status":"allowed","rateLimitType":"five_hour","unifiedWindows":{"seven_day":"most of it","one_day":{},"five_hour":null}}`),
			[]model.Limit{{Status: "allowed", Kind: "five_hour", Window: 5 * time.Hour}}},
		{"no windows but another type", json.RawMessage(`{"status":"allowed","unifiedWindows":["seven_day"]}`), []model.Limit{{Status: "allowed"}}},
		{"extra usage is no window", map[string]any{"status": "allowed", "rateLimitType": "overage", "utilization": 0.2}, nil},
		{"no status", map[string]any{"utilization": 0.5}, nil},
		{"not an object", "allowed", nil},
	} {
		got, ok := (Harness{}).Limits(map[string]any{"_claude/rateLimit": tc.v, "_claude/account": "b4ker"})
		want := model.LimitsReport{State: model.LimitsRead, Login: "b4ker", Limits: tc.want}
		if ok != (tc.want != nil) || ok && !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, %v", tc.name, got, ok)
		}
	}
	if got, ok := (Harness{}).Limits(map[string]any{"_claude/model": "claude-opus-5-5"}); ok {
		t.Errorf("no rate limit: %+v", got)
	}
	if got, ok := (Harness{}).Limits(map[string]any{"_claude/rateLimit": map[string]any{"status": "allowed"}}); !ok || got.Login != "" {
		t.Errorf("an adapter that names no login: %+v, %v", got, ok)
	}
	if got := (Harness{}).UsageModel(map[string]any{"_claude/model": "claude-opus-5-5"}); got != "claude-opus-5-5" {
		t.Errorf("model %q", got)
	}
}
