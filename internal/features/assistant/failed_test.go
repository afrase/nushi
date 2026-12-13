package assistant

import (
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// endWith sends the end of a turn of the rig's chat that ended with end,
// and waits until the worker ran what it calls for.
func (r *rig) endWith(end model.TurnEnd) {
	r.s.Follow(model.Event{ChatID: "chat-a1", Status: &model.Status{Ended: end}})
	r.s.work.settle()
}

// session sends a record of the rig's chat on the agent session sid, as
// the chats send one when a roll swaps its session.
func (r *rig) session(sid string) {
	r.s.Follow(model.Event{ChatID: "chat-a1", Record: &model.ChatRecord{ID: "chat-a1", SessionID: sid, Assistant: true}})
}

// Two turns in a row that end failed mark a "failed" roll, and the next
// prompt rolls first with no quiet wait; one failed turn marks none.
func TestTwoFailedTurnsRoll(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.session("s1")
	r.endWith(model.TurnFailed)
	if p := r.s.current().RollPending; p != "" {
		t.Fatalf("one failed turn marked %q", p)
	}
	r.endWith(model.TurnFailed)
	if p := r.s.current().RollPending; p != rollFailed {
		t.Fatalf("two failed turns marked %q, want %q", p, rollFailed)
	}
	if !r.s.RollFirst("chat-a1", false) {
		t.Error("a prompt right after the second failed turn doesn't roll first")
	}
}

// What comes between two failed turns starts the count again: a turn
// that ended otherwise (done or stopped), or a new agent session (a
// roll); the same session's record changes nothing.
func TestFailedTurnsCountResets(t *testing.T) {
	between := map[string]func(r *rig){
		"done":    func(r *rig) { r.endWith(model.TurnDone) },
		"stopped": func(r *rig) { r.endWith(model.TurnStopped) },
		"rolled":  func(r *rig) { r.session("s2") },
	}
	for name, step := range between {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.on(t, "")
			r.session("s1")
			r.endWith(model.TurnFailed)
			step(r)
			r.endWith(model.TurnFailed)
			if p := r.s.current().RollPending; p != "" {
				t.Fatalf("a failed turn after %s marked %q", name, p)
			}
			r.endWith(model.TurnFailed)
			if p := r.s.current().RollPending; p != rollFailed {
				t.Errorf("two failed turns after %s marked %q", name, p)
			}
		})
	}
	t.Run("same session", func(t *testing.T) {
		r := newRig(t)
		r.on(t, "")
		r.session("s1")
		r.endWith(model.TurnFailed)
		r.session("s1") // a title or mode change: the same session
		r.endWith(model.TurnFailed)
		if p := r.s.current().RollPending; p != rollFailed {
			t.Errorf("the same session's record reset the count: pending %q", p)
		}
	})
}

// Another chat's failed turns count for nothing.
func TestOtherChatsFailedTurns(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	for range 3 {
		r.s.Follow(model.Event{ChatID: "chat-b2", Status: &model.Status{Ended: model.TurnFailed}})
	}
	r.endWith(model.TurnFailed)
	if p := r.s.current().RollPending; p != "" {
		t.Errorf("pending %q after one failed turn of its own", p)
	}
}
