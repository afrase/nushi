package codex

import (
	"context"
	"encoding/json"
	"os"
	"time"

	"github.com/afrase/codex-acp-go/appserver"
	"github.com/afrase/codex-acp-go/codexacp"

	"github.com/afrase/nushi/internal/model"
)

// initMeta is initialize's _meta: Limits asks codex-acp-go for the limits
// Codex hears of with each response (LimitsUpdate).
type initMeta struct {
	Limits bool `json:"codexacp/limits"`
}

// LimitsUpdate reads codex-acp-go's notification of the limits Codex heard
// of with a response, or of another login than before.
func (Harness) LimitsUpdate(method string, params json.RawMessage) (model.LimitsReport, bool) {
	var l codexacp.AccountLimits
	if method != codexacp.LimitsUpdateMethod || json.Unmarshal(params, &l) != nil {
		return model.LimitsReport{}, false
	}
	return limitsReport(l, false), true
}

// AccountLimits asks for all of the account's limits, through call:
// codex-acp-go's _account/limits, which has Codex ask its service with its
// own login. It needs no session and no turn runs.
func (Harness) AccountLimits(ctx context.Context, call func(ctx context.Context, method string, params, result any) error, _ string) (model.LimitsReport, error) {
	var l codexacp.AccountLimits
	if err := call(ctx, codexacp.LimitsMethod, nil, &l); err != nil {
		return model.LimitsReport{}, err
	}
	return limitsReport(l, true), nil
}

// LimitsAlone asks an app-server started only for that, for when no chat's
// Codex runs: no thread opens, and it ends with the answer. It works in an
// empty folder, so no project's settings are read.
func (Local) LimitsAlone(ctx context.Context, run model.AgentRun) (model.LimitsReport, error) {
	return limitsAlone(ctx, run, nil)
}

func limitsAlone(ctx context.Context, run model.AgentRun, spawn appserver.Spawner) (model.LimitsReport, error) {
	dir, err := os.MkdirTemp("", "nushi-codex-limits-") // private: 0700
	if err != nil {
		return model.LimitsReport{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path, env := Program(run.CLI, run.Env)
	s, err := StartServer(ctx, appserver.Spec{Path: path, Args: []string{"app-server"}, Dir: dir, Env: env}, spawn)
	if err != nil {
		return model.LimitsReport{}, err
	}
	defer s.Close()
	l, err := codexacp.ReadLimits(ctx, s.Conn)
	if err != nil {
		return model.LimitsReport{}, err
	}
	return limitsReport(*l, true), nil
}

// planLimit is the id of the plan's own limit, the one Codex gives no name.
const planLimit = "codex"

// limitsReport is what Codex said, all of the account's limits (whole) or
// those it had news of. A limit it says is reached, but for no window
// (credits used up, a workspace's spending limit), is told as a whole. One
// that isn't the plan's own is never without a name, though Codex can leave
// it out: its id stands in.
func limitsReport(l codexacp.AccountLimits, whole bool) model.LimitsReport {
	r := model.LimitsReport{Login: l.Account, Whole: whole}
	switch l.Status {
	case codexacp.LimitsOK:
		r.State = model.LimitsRead
	case codexacp.LimitsSignedOut:
		r.State = model.LimitsSignedOut
	case codexacp.LimitsNone:
		r.State = model.LimitsNone
	default:
		r.State = model.LimitsUnsupported
	}
	for _, limit := range l.Limits {
		reached, name := limit.Reached != "", limit.Name
		if name == "" && limit.ID != planLimit {
			name = limit.ID
		}
		for _, w := range limit.Windows {
			out := model.Limit{ID: limit.ID, Name: name, Kind: w.Kind, Window: time.Duration(w.Minutes) * time.Minute, Utilization: new(w.UsedPercent / 100)}
			if w.Reached {
				out.Status, reached = model.LimitRejected, false
			}
			if w.ResetsAt > 0 {
				out.ResetsAt = time.Unix(w.ResetsAt, 0)
			}
			r.Limits = append(r.Limits, out)
		}
		if reached {
			r.Limits = append(r.Limits, model.Limit{ID: limit.ID, Name: name, Status: model.LimitRejected})
		}
	}
	return r
}
