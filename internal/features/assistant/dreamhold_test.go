package assistant

import (
	"errors"
	"testing"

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
