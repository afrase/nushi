package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/afrase/claude-acp-go/claudeacp"

	"github.com/afrase/nushi/internal/model"
)

// UsageModel is the model a usage_update names: claude-acp-go sends it
// under _claude/model with each one.
func (Harness) UsageModel(m meta) string {
	return usageModel(m)
}

// Limits reads the account's limits an update carries: claude-acp-go passes
// claude's rate_limit_event on as _claude/rateLimit, claude's
// rate_limit_info as it wrote it, with a digest of the login beside it. It
// tells the limit that counts now ({status, resetsAt, rateLimitType,
// utilization, overage…}) and, in newer versions, each of the plan's windows
// (unifiedWindows, by the same names), which the SDK calls internal.
// It's read leniently, as claude adds to it: a field of another type or
// missing is left out, the rest kept; with nothing left it's none.
func (Harness) Limits(m meta) (model.LimitsReport, bool) {
	b, ok := rateLimit(m)
	if !ok {
		return model.LimitsReport{}, false
	}
	var info rateLimitInfo
	if err := json.Unmarshal(b, &info); err != nil && !retyped(err) {
		return model.LimitsReport{}, false
	}
	r := model.LimitsReport{State: model.LimitsRead, Login: account(m)}
	add := func(l model.Limit) {
		// Extra usage is money spent past the plan, not a window of it.
		if l.Kind != "overage" && l.Level() != model.LimitUnknown {
			r.Limits = append(r.Limits, l)
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(info.UnifiedWindows)) {
		var w limitInfo
		if err := json.Unmarshal(info.UnifiedWindows[kind], &w); err == nil || retyped(err) {
			add(w.limit(kind))
		}
	}
	if info.Status != "" && !slices.ContainsFunc(r.Limits, func(l model.Limit) bool { return l.Kind == info.RateLimitType }) {
		add(info.limit(info.RateLimitType))
	}
	return r, len(r.Limits) > 0
}

// retyped says err is only that a field had another type than Nushi reads:
// encoding/json leaves it out and reads the rest.
func retyped(err error) bool { return errors.As(err, new(*json.UnmarshalTypeError)) }

// rateLimitInfo is what Nushi reads of claude's rate_limit_info.
type rateLimitInfo struct {
	limitInfo
	RateLimitType  string                     `json:"rateLimitType"`
	UnifiedWindows map[string]json.RawMessage `json:"unifiedWindows"`
}

// limitInfo is how one limit stands. Its numbers stay raw until read
// (jsonNumber): decoded into a *float64, a value of another type would
// leave a zero behind.
type limitInfo struct {
	Status      string          `json:"status"`
	Utilization json.RawMessage `json:"utilization"`
	ResetsAt    json.RawMessage `json:"resetsAt"`
}

func (i limitInfo) limit(kind string) model.Limit {
	l := planLimit(kind, "")
	l.Status = i.Status
	if u, ok := jsonNumber(i.Utilization); ok {
		l.Utilization = &u
	}
	if at, ok := jsonNumber(i.ResetsAt); ok && at > 0 {
		l.ResetsAt = epoch(at)
	}
	return l
}

// planLimit is the limit claude calls kind: "five_hour" and "seven_day" are
// the plan's own, "seven_day_opus" a week of one model or feature, and
// "model_scoped" too, whose name comes beside it.
func planLimit(kind, name string) model.Limit {
	l := model.Limit{ID: name, Name: name, Kind: kind}
	of, week := strings.CutPrefix(kind, "seven_day")
	switch {
	case kind == "five_hour":
		l.Window = 5 * time.Hour
	case week, kind == "model_scoped":
		l.Window = 7 * 24 * time.Hour
	}
	if of = strings.TrimSpace(strings.ReplaceAll(of, "_", " ")); week && of != "" {
		l.Name = strings.ToUpper(of[:1]) + of[1:]
	}
	return l
}

// planCopy is how old the figures of an answer can be: claudes on one login
// share the service's last answer for a minute (docs/facts/claude.md).
const planCopy = time.Minute

// AccountLimits asks how much of the plan's limits is used, through call:
// claude-acp-go's _session/planUsage, which has claude ask its service with
// its own login. No turn runs, no model is called and nothing is written to
// the transcript. claude's own older copy, which it gives when its service
// doesn't answer, is no answer: it doesn't say how old it is.
func (Harness) AccountLimits(ctx context.Context, call func(ctx context.Context, method string, params, result any) error, sessionID string) (model.LimitsReport, error) {
	var resp claudeacp.PlanUsageResponse
	if err := call(ctx, claudeacp.PlanUsageMethod, claudeacp.PlanUsageRequest{SessionID: sessionID}, &resp); err != nil {
		return model.LimitsReport{}, err
	}
	r := model.LimitsReport{Login: resp.Account, Whole: true, Age: planCopy}
	switch resp.Status {
	case claudeacp.PlanUsageOK:
		r.State = model.LimitsRead
	case claudeacp.PlanUsageSignedOut:
		r.State = model.LimitsSignedOut
	case claudeacp.PlanUsageNone:
		r.State = model.LimitsNone
	case claudeacp.PlanUsageUnsupported:
		r.State = model.LimitsUnsupported
	default:
		return model.LimitsReport{}, fmt.Errorf("Claude's service didn't say how much of the plan is used (%s)", resp.Status)
	}
	for _, w := range resp.Windows {
		l := planLimit(w.Kind, w.Name)
		if w.UsedPercent != nil {
			l.Utilization = new(*w.UsedPercent / 100)
		}
		if w.ResetsAt > 0 { // the service writes a moment before the full minute
			l.ResetsAt = time.Unix(w.ResetsAt, 0).Round(time.Minute)
		}
		r.Limits = append(r.Limits, l)
	}
	return r, nil
}

// jsonNumber is raw read as a number, and whether it is one.
func jsonNumber(raw json.RawMessage) (float64, bool) {
	var f float64
	if len(raw) == 0 || raw[0] != '-' && (raw[0] < '0' || raw[0] > '9') {
		return 0, false // none, null, or another type
	}
	return f, json.Unmarshal(raw, &f) == nil
}

// epoch is a time claude wrote as seconds since the epoch (the SDK's
// resetsAt), or in ms should it ever be: no reset is past the year 5000 in
// seconds.
func epoch(n float64) time.Time {
	if n > 1e11 {
		return time.UnixMilli(int64(n))
	}
	sec, frac := math.Modf(n)
	return time.Unix(int64(sec), int64(frac*1e9))
}
