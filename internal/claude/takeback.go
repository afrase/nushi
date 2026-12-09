package claude

import (
	"context"

	"github.com/afrase/claude-acp-go/claudeacp"
)

// TakeBack takes back the last prompt of session sessionID once a cancel
// has stopped its turn, through call, with the Go agent's _session/takeBack
// (claudeacp.TakeBackMethod): claude's rewind_conversation cuts its
// conversation back to just before the prompt, in place, so the session
// keeps its id and the subagents, commands and workflows it runs in the
// background go on (docs/facts/claude.md). ok is false when the prompt is
// still in claude's history: claude went on to other work after the stop,
// can't rewind, or refused; why is the agent's reason. An error is the
// call's own (a session that isn't open, an agent without the method).
func (Harness) TakeBack(ctx context.Context, call func(ctx context.Context, method string, params, result any) error, sessionID string) (ok bool, why string, err error) {
	var r claudeacp.TakeBackResponse
	if err := call(ctx, claudeacp.TakeBackMethod, claudeacp.TakeBackRequest{SessionID: sessionID}, &r); err != nil {
		return false, "", err
	}
	why = r.Reason
	if r.Detail != "" {
		why += ": " + r.Detail
	}
	return r.Outcome == claudeacp.TakenBack, why, nil
}
