package knownagents

import (
	"testing"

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

// A gated agy still says what its stop ends, so the chats feature records
// its processes and a later start sweeps them after a crash (ADR 0098).
func TestAGatedAgyIsRecorded(t *testing.T) {
	a := Gated(&antigravity.Gate{})(ender{done: make(chan struct{})})
	e, ok := a.(interface{ StopEnds(p model.Process) bool })
	if !ok {
		t.Fatal("the gate hides what agy's stop ends")
	}
	if !e.StopEnds(model.Process{Pid: 70}) || e.StopEnds(model.Process{Pid: 71}) {
		t.Error("the gate doesn't say what agy says")
	}
}
