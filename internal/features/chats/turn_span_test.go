package chats

import (
	"errors"
	"sync"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// turnEnds keeps the turn-end statuses a service publishes.
type turnEnds struct {
	mu  sync.Mutex
	got []model.Status
}

func (r *turnEnds) publish(e model.Event) {
	if e.Status != nil && e.Status.Ended != model.NotEnded {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.got = append(r.got, *e.Status)
	}
}

// last is the last turn end published.
func (r *turnEnds) last(t *testing.T) model.Status {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.got) == 0 {
		t.Fatal("no turn ended")
	}
	return r.got[len(r.got)-1]
}

// Every turn's end says its first item, the prompt, and its last: what
// the assistant's day files read back.
func TestATurnsEndSaysItsItems(t *testing.T) {
	ends := &turnEnds{}
	svc, agent, c := newAssistant(t, Options{Publish: ends.publish})
	agent.updates = []acp.SessionUpdate{chunk("a1", "Looking."), toolCall("t1", "in_progress"), toolDone("t1"), chunk("a2", "Done.")}
	span := func(want model.TurnEnd) (first, last model.Item) {
		t.Helper()
		idle(t, c)
		st := ends.last(t)
		if st.Ended != want {
			t.Fatalf("ended %v, want %v", st.Ended, want)
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		f, l := c.itemLocked(st.TurnFirst), c.itemLocked(st.TurnLast)
		if f == nil || l == nil {
			t.Fatalf("first %q, last %q: not items", st.TurnFirst, st.TurnLast)
		}
		return *f, *l
	}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	if f, l := span(model.TurnDone); f.Text != "one" || l.ID != "a2" {
		t.Errorf("first %+v, last %+v", f, l)
	}
	agent.updates = []acp.SessionUpdate{toolCall("t2", "in_progress"), toolDone("t2"), chunk("a3", "Nothing new.")}
	end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "two", due)
	testcheck.NoErr(t, err)
	scheduledEnd(t, end)
	if f, l := span(model.TurnDone); f.Text != "two" || f.Scheduled == "" || l.ID != "a3" {
		t.Errorf("a schedule's: first %+v, last %+v", f, l)
	}
	agent.updates, agent.turnErr = nil, errors.New("overloaded")
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "three"}, SendIdle))
	if f, l := span(model.TurnFailed); f.Text != "three" || l.Status != model.NoticeTurnFailed {
		t.Errorf("a failed one: first %+v, last %+v", f, l)
	}
}
