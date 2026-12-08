package knownagents

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/antigravity"
	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/model"
)

// ender is an agent whose clean stop ends its own process, 70, alone, as
// agentproc.Agent says of its own.
type ender struct {
	chats.Agent
	done chan struct{}
}

func (ender) StopEnds(p model.Process) bool { return p.Pid == 70 }
func (e ender) Done() <-chan struct{}       { return e.done }

// StartPrompt sends a prompt whose turn runs until the process ends.
func (e ender) StartPrompt(context.Context, *acp.PromptRequest) (func(context.Context) (*acp.PromptResponse, error), error) {
	return func(context.Context) (*acp.PromptResponse, error) {
		<-e.done
		return nil, errors.New("agy ended")
	}, nil
}

// A gated agy still says what its stop ends, so the chats feature records
// its processes and a later start sweeps them after a crash (ADR 0098).
func TestAGatedAgyIsRecorded(t *testing.T) {
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	a := Gated(&antigravity.Gate{})(ender{done: done})
	e, ok := a.(interface{ StopEnds(p model.Process) bool })
	if !ok {
		t.Fatal("the gate hides what agy's stop ends")
	}
	if !e.StopEnds(model.Process{Pid: 70}) || e.StopEnds(model.Process{Pid: 71}) {
		t.Error("the gate doesn't say what agy says")
	}
}

// An agy that ends on its own leaves the gate: it holds no one up after,
// and the turn it ran is left unclean.
func TestAnAgyThatEndsLeavesTheGate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := &antigravity.Gate{}
		e := ender{done: make(chan struct{})}
		a := Gated(gate)(e)
		if _, err := a.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: "s-a"}); err != nil {
			t.Fatal(err)
		}
		close(e.done) // its turn's answer is never read
		_, err := gate.Join().SignIn(t.Context(), "")
		if _, ok := errors.AsType[*antigravity.UncleanError](err); !ok {
			t.Errorf("a sign-in after agy ended: %v", err)
		}
	})
}
