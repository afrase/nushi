package claude

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/afrase/claude-acp-go/claudeacp"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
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

// The plan's usage is asked of the chat's own session, and each figure is
// told as claude gave it: one it leaves out stays unknown.
func TestAccountLimits(t *testing.T) {
	ask := func(answer string, err error) (model.LimitsReport, error) {
		return Harness{}.AccountLimits(t.Context(), func(_ context.Context, method string, params, result any) error {
			if p, ok := params.(claudeacp.PlanUsageRequest); !ok || p.SessionID != "s1" || method != "_session/planUsage" {
				t.Errorf("asked %s of %+v", method, params)
			}
			if err != nil {
				return err
			}
			return json.Unmarshal([]byte(answer), result)
		}, "s1")
	}
	r, err := ask(`{"status":"ok","account":"b4ker","windows":[{"kind":"five_hour","usedPercent":47,"resetsAt":1699999979},
		{"kind":"seven_day","usedPercent":0},{"kind":"seven_day_opus"},{"kind":"model_scoped","name":"Rye 2","usedPercent":100,"resetsAt":1700000040}]}`, nil)
	testcheck.NoErr(t, err)
	want := model.LimitsReport{State: model.LimitsRead, Login: "b4ker", Whole: true, Age: time.Minute, Limits: []model.Limit{
		{Kind: "five_hour", Window: 5 * time.Hour, Utilization: new(0.47), ResetsAt: time.Unix(1699999980, 0)}, // a full minute, as the events say it
		{Kind: "seven_day", Window: week, Utilization: new(0.0)},
		{Kind: "seven_day_opus", Name: "Opus", Window: week},
		{Kind: "model_scoped", ID: "Rye 2", Name: "Rye 2", Window: week, Utilization: new(1.0), ResetsAt: time.Unix(1700000040, 0)}}}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("read\n%+v, want\n%+v", r, want)
	}
	for status, want := range map[string]model.LimitsState{"signedOut": model.LimitsSignedOut, "none": model.LimitsNone, "unsupported": model.LimitsUnsupported} {
		if r, err := ask(`{"status":"`+status+`","windows":[]}`, nil); err != nil || r.State != want || !r.Whole || len(r.Limits) != 0 {
			t.Errorf("%s: %+v, %v", status, r, err)
		}
	}
	// claude's old copy doesn't say how old it is; and a word this Nushi
	// doesn't know is no reading.
	for _, status := range []string{"stale", "half-baked"} {
		if r, err := ask(`{"status":"`+status+`","windows":[{"kind":"five_hour","usedPercent":47}]}`, nil); err == nil {
			t.Errorf("%s: %+v", status, r)
		}
	}
	down := errors.New("the mill is closed")
	if _, err := ask("", down); !errors.Is(err, down) {
		t.Errorf("err %v", err)
	}
}
