package assistant

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// While a dream runs, Nushi's own writes to the home are refused: an
// item added or ticked on the To do page, a list change stepped back, a
// project chat's todo_add and the Offers switch. None lands in the
// dream's commit, so Undo last dream takes back the dream's change and
// nothing else, and the list's Undo kept from before still works.
func TestWritesRefusedWhileTheDreamRuns(t *testing.T) {
	u := newUndoRig(t)
	u.chats.records = map[string]model.ChatRecord{"chat-p1": {ID: "chat-p1", Title: "Seed order", Folder: "/work/garden-plan"}}
	set := &Tools{}
	set.Use(u.s)
	u.writeList(t, "# To do\n- [ ] Order seed trays (from: me 2026-12-13)\n\n## Done\n")
	added, err := u.s.AddTodo(t.Context(), "Rake the beds")
	if err != nil || added.Undo == "" {
		t.Fatalf("added %+v, %v", added, err)
	}
	list := u.readList(t)
	options := read(t, u.rig, optionsFile)
	u.talk(t, "2026-12-13", "## 10:30 User\nRye, please.\n\n")
	run := u.dream(t, func() {
		putHome(t, u.rig, memoryFile, memoryBefore+"- Mika likes rye bread.\n")
		if out, err := u.s.AddTodo(t.Context(), "Water the ferns"); err != nil || out.Refused != todoDreaming {
			t.Errorf("an add: %+v, %v", out, err)
		}
		l := u.list(t)
		if out := u.change(t, l, l.Entries[0].Index, "tick", ""); out.Refused != todoDreaming {
			t.Errorf("a tick: %+v", out)
		}
		if out := u.change(t, l, 0, "undo", added.Undo); out.Refused != todoDreaming {
			t.Errorf("an undo of the list: %+v", out)
		}
		if _, err := add(t, set, "chat-p1", `{"text":"Buy compost"}`); !errors.Is(err, errAddDreaming) {
			t.Errorf("todo_add: %v", err)
		}
		if _, err := u.s.SetOffers(t.Context(), false); !errors.Is(err, errOffersDreaming) {
			t.Errorf("the Offers switch: %v", err)
		}
	})
	if got := u.readList(t); got != list {
		t.Errorf("the list after the dream:\n%s", got)
	}
	u.undo(t, run)
	if got := read(t, u.rig, memoryFile); got != memoryBefore {
		t.Errorf("MEMORY.md after the undo:\n%s", got)
	}
	if got := u.readList(t); got != list {
		t.Errorf("the list after the undo:\n%s", got)
	}
	if got := read(t, u.rig, optionsFile); got != options || u.s.current().TodoAdds != nil {
		t.Errorf("options.json %q, adds %+v", got, u.s.current().TodoAdds)
	}
	if out := u.change(t, u.list(t), 0, "undo", added.Undo); out.Refused != "" || out.Changed {
		t.Errorf("the list's undo after the dream: %+v", out)
	}
}

// chatLine is a line the assistant's chat writes into MEMORY.md while
// the dream runs.
const chatLine = "- Ben bakes on Sundays.\n"

// turning is a chat's status while a prompt's turn runs: busy, with the
// turn's start. Busy with no start is a reopen, which runs no turn.
var turning = model.Status{Busy: true, Started: time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)}

// A turn of the assistant's chat, or of its side chat, that runs while
// the dream does may write the home, and its writes land in the dream's
// commits: Undo of that run keeps the files from before it aside and
// changes nothing in place, so the chat's line stays. A side chat busy
// as the dream begins counts too. A run with no such turn is undone in
// place, as ever: a chat woken during it (the dream's own hidden turn
// wakes an asleep one) is busy reopening, which is no turn.
func TestUndoKeepsASharedRunAside(t *testing.T) {
	cases := []struct {
		name   string
		before func(t *testing.T, u *undoRig)
		during func(t *testing.T, u *undoRig)
	}{
		{name: "the chat's turn", during: func(t *testing.T, u *undoRig) {
			t.Helper()
			u.status(turning)
			putHome(t, u.rig, memoryFile, read(t, u.rig, memoryFile)+chatLine)
			u.status(model.Status{})
		}},
		{name: "a side chat's turn", during: func(t *testing.T, u *undoRig) {
			t.Helper()
			u.side(true)
			u.s.Follow(model.Event{ChatID: "side-1", Status: &turning})
			putHome(t, u.rig, memoryFile, read(t, u.rig, memoryFile)+chatLine)
			u.s.Follow(model.Event{ChatID: "side-1", Status: &model.Status{}})
		}},
		{name: "a side chat busy as it begins", before: func(_ *testing.T, u *undoRig) {
			u.side(true)
			u.s.Follow(model.Event{ChatID: "side-1", Status: &turning})
		}, during: func(t *testing.T, u *undoRig) {
			t.Helper()
			putHome(t, u.rig, memoryFile, read(t, u.rig, memoryFile)+chatLine)
		}},
		{name: "an Offers value from the settings file", during: func(t *testing.T, u *undoRig) {
			t.Helper()
			u.s.UseOffers(false)
			putHome(t, u.rig, memoryFile, read(t, u.rig, memoryFile)+chatLine)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := newUndoRig(t)
			u.talk(t, "2026-12-13", "## 10:30 User\nRye, please.\n\n")
			if c.before != nil {
				c.before(t, u)
			}
			run := u.dream(t, func() {
				putHome(t, u.rig, memoryFile, read(t, u.rig, memoryFile)+"- Mika likes rye bread.\n")
				c.during(t, u)
			})
			after := read(t, u.rig, memoryFile)
			if recs := readDreamsOf(t, u.rig); !recs[len(recs)-1].Shared {
				t.Errorf("record %+v", recs[len(recs)-1])
			}
			d := u.undo(t, run)
			if d.Restored != keptIn(run) || !d.Undone.IsZero() {
				t.Errorf("answer %+v", d)
			}
			if got := read(t, u.rig, memoryFile); got != after {
				t.Errorf("MEMORY.md changed in place:\n%s", got)
			}
			if got := read(t, u.rig, keptIn(run)+"/MEMORY.md"); got != memoryBefore {
				t.Errorf("restored MEMORY.md:\n%s", got)
			}
		})
	}
	woken := model.Status{Busy: true} // a reopen: busy, no turn's start
	for name, c := range map[string]struct{ before, during func(u *undoRig) }{
		"a side chat's turn before it": {before: func(u *undoRig) {
			u.s.Follow(model.Event{ChatID: "side-1", Status: &turning})
			u.s.Follow(model.Event{ChatID: "side-1", Status: &model.Status{}})
		}},
		"the chat woken during it": {during: func(u *undoRig) {
			u.status(woken)
			u.status(model.Status{})
		}},
		"the side chat woken during it": {during: func(u *undoRig) {
			u.s.Follow(model.Event{ChatID: "side-1", Status: &woken})
			u.s.Follow(model.Event{ChatID: "side-1", Status: &model.Status{}})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			u := newUndoRig(t)
			u.talk(t, "2026-12-13", "## 10:30 User\nRye, please.\n\n")
			u.side(true)
			if c.before != nil {
				c.before(u)
			}
			run := u.dream(t, func() {
				if c.during != nil {
					c.during(u)
				}
				putHome(t, u.rig, memoryFile, memoryBefore+"- Mika likes rye bread.\n")
			})
			if recs := readDreamsOf(t, u.rig); recs[len(recs)-1].Shared {
				t.Errorf("record %+v", recs[len(recs)-1])
			}
			if d := u.undo(t, run); d.Undone.IsZero() || d.Restored != "" {
				t.Errorf("answer %+v", d)
			}
			if got := read(t, u.rig, memoryFile); got != memoryBefore {
				t.Errorf("MEMORY.md:\n%s", got)
			}
		})
	}
}

// A shared run that only added files has nothing from before it to
// keep aside, and its files may hold the chat's writes: Undo is refused
// with words saying so, and the files stay. The run is marked so, in
// dreams.json and Dreams' answer, and a press again is refused at once.
func TestUndoOfASharedRunThatOnlyAdded(t *testing.T) {
	u := newUndoRig(t)
	u.talk(t, "2026-12-13", "## 10:30 User\nRye, please.\n\n")
	run := u.dream(t, func() {
		u.status(turning)
		putHome(t, u.rig, "memory/mill.md", "# The mill\n")
		u.status(model.Status{})
	})
	if _, err := u.s.Undo(t.Context(), run); !errors.Is(err, errUndoShared) {
		t.Errorf("undo: %v", err)
	}
	if read(t, u.rig, "memory/mill.md") != "# The mill\n" || u.next(t) != run {
		t.Errorf("memory/mill.md %q, next %q", read(t, u.rig, "memory/mill.md"), u.next(t))
	}
	if recs := readDreamsOf(t, u.rig); !recs[len(recs)-1].NoUndo {
		t.Errorf("record %+v", recs[len(recs)-1])
	}
	d, err := u.s.Dreams(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if d.Next != run || !d.List[0].NoUndo {
		t.Errorf("dreams %+v", d)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	u.s.undo.waits = cancel // a press again that waits for the turn gives up
	u.status(turning)       // a refusal at once doesn't wait for it
	if _, err := u.s.Undo(ctx, run); !errors.Is(err, errUndoShared) {
		t.Errorf("undo again: %v", err)
	}
}
