package assistant

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

const (
	rosaNote = "todo/2026-12-14-send-rosa-the-sourdough.md"
	rosaLine = "- [ ] Send Rosa the sourdough order numbers (from: me 2026-12-13; note: " + rosaNote + ")"
)

// focusRig is a rig on, with a list whose first item has a note.
func focusRig(t *testing.T, list string) *rig {
	t.Helper()
	r := newRig(t)
	r.on(t, "")
	r.writeList(t, list)
	r.writeNote(t, "# Send Rosa the sourdough order numbers\n\nFrom you, 2026-12-14 09:00.\n\n## Results\n")
	return r
}

// writeNote writes the item's note file in the home.
func (r *rig) writeNote(t *testing.T, data string) {
	t.Helper()
	p := filepath.Join(r.dir, homeDir, filepath.FromSlash(rosaNote))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// open asks for the focus chat of the list's entry at i.
func (r *rig) openFocus(t *testing.T, i int, do bool) model.TodoFocus {
	t.Helper()
	l := r.list(t)
	e := l.Entries[i]
	f, err := r.s.OpenTodoFocus(t.Context(), model.TodoFocusAsk{Version: l.Version, Index: e.Index, Line: e.Line, Do: do})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// Do it on an item without a note makes its note, opens a fresh focus
// chat and starts it on the item; a second Do it shows the same chat and
// sends nothing.
func TestDoItOpensAFocusChat(t *testing.T) {
	r := focusRig(t, "# To do\n- [ ] Order seed trays for spring (from: me 2026-12-10)\n")
	f := r.openFocus(t, 0, true)
	note := "todo/2026-12-14-order-seed-trays-for.md"
	if f.ChatID != "focus-1" || f.Picked || f.Changed || r.chats.sideTodo != note {
		t.Fatalf("focus %+v on %q", f, r.chats.sideTodo)
	}
	if !strings.Contains(r.readList(t), "note: "+note) {
		t.Errorf("no note on the line: %s", r.readList(t))
	}
	want := []string{"focus-1 " + note + " Order seed trays for spring"}
	if !slices.Equal(r.chats.prompted, want) {
		t.Errorf("prompted %q", r.chats.prompted)
	}
	again := r.openFocus(t, 0, true)
	if again.ChatID != "focus-1" || len(r.chats.prompted) != 1 {
		t.Errorf("second Do it: %+v, prompted %q", again, r.chats.prompted)
	}
	if e := again.List.Entries[0]; e.Note != note {
		t.Errorf("entry %+v", e)
	}
}

// Open sends nothing; a done item's Do it sends nothing either.
func TestOpenSendsNothing(t *testing.T) {
	r := focusRig(t, "# To do\n"+rosaLine+"\n\n## Done\n- [x] Book the flour delivery (done 2026-12-13; note: todo/flour.md)\n")
	r.openFocus(t, 0, false)
	if len(r.chats.prompted) != 0 {
		t.Errorf("Open prompted %q", r.chats.prompted)
	}
	r.chats.side, r.chats.sideTodo = "", ""
	r.openFocus(t, 1, true)
	if len(r.chats.prompted) != 0 {
		t.Errorf("a done item's Do it prompted %q", r.chats.prompted)
	}
}

// Another side chat open refuses: the app asks first and closes it.
func TestAnotherSideChatRefusesAFocusChat(t *testing.T) {
	r := focusRig(t, "# To do\n"+rosaLine+"\n")
	r.chats.side = "side-plain"
	l := r.list(t)
	_, err := r.s.OpenTodoFocus(t.Context(), model.TodoFocusAsk{Version: l.Version, Index: 1, Line: rosaLine})
	if !errors.Is(err, errOtherFocus) {
		t.Errorf("err %v", err)
	}
}

// An archived focus chat comes back; one whose agent can't bring it back
// gives a fresh chat, picked up from the notes.
func TestAnArchivedFocusChatComesBack(t *testing.T) {
	r := focusRig(t, "# To do\n"+rosaLine+"\n")
	r.chats.archived = map[string]string{rosaNote: "arch-1"}
	if f := r.openFocus(t, 0, false); f.ChatID != "back-arch-1" || f.Picked {
		t.Errorf("brought back %+v", f)
	}
	r.chats.side, r.chats.sideTodo = "", ""
	r.chats.archived = map[string]string{rosaNote: "arch-2"}
	r.chats.restoreErr = errors.New("the agent can't fork this chat")
	if f := r.openFocus(t, 0, false); f.ChatID != "focus-1" || !f.Picked {
		t.Errorf("picked up %+v", f)
	}
}

// A notice's Open names the item by its note: an item gone with no chat
// to bring back is refused; with one, it comes back.
func TestOpenByNote(t *testing.T) {
	r := focusRig(t, "# To do\n- [ ] Rake the leaves\n")
	ask := model.TodoFocusAsk{Note: rosaNote}
	if _, err := r.s.OpenTodoFocus(t.Context(), ask); !errors.Is(err, errFocusGone) {
		t.Errorf("gone: %v", err)
	}
	r.chats.archived = map[string]string{rosaNote: "arch-1"}
	f, err := r.s.OpenTodoFocus(t.Context(), ask)
	if err != nil || f.ChatID != "back-arch-1" {
		t.Errorf("by note: %+v %v", f, err)
	}
	if _, err := r.s.OpenTodoFocus(t.Context(), model.TodoFocusAsk{Note: "../SOUL.md"}); !errors.Is(err, errFocusNote) {
		t.Errorf("a path outside todo/: %v", err)
	}
}

// A line that changed since the listing answers the list as it is.
func TestAFocusChatOnAChangedLine(t *testing.T) {
	r := focusRig(t, "# To do\n- [ ] Rake the leaves\n")
	l := r.list(t)
	r.writeList(t, "# To do\n- [ ] Water the beds\n")
	f, err := r.s.OpenTodoFocus(t.Context(), model.TodoFocusAsk{Version: l.Version, Index: 1, Line: l.Entries[0].Line})
	if err != nil || !f.Changed || f.ChatID != "" || f.List.Entries[0].Text != "Water the beds" {
		t.Errorf("%+v %v", f, err)
	}
}

// What the focus chat did flows back to the main chat once: a notice
// with Open, a chat/ line and a tag for its agent; nothing when nothing
// changed.
func TestFlowBack(t *testing.T) {
	for _, c := range []struct {
		name, list, result, status, text string
	}{
		{"ticked", "# To do\n\n## Done\n- [x] Send Rosa the sourdough order numbers (from: me 2026-12-13; note: " + rosaNote + "; done 2026-12-14)\n",
			"Result 2026-12-14: sent the numbers", model.NoticeTodoDone,
			"Done in its focus chat: Send Rosa the sourdough order numbers\nResult: sent the numbers"},
		{"waiting", "# To do\n- [ ] Send Rosa the sourdough order numbers (from: me 2026-12-13; waiting: Theo; note: " + rosaNote + ")\n",
			"", model.NoticeTodoWaiting, "Waiting on Theo: Send Rosa the sourdough order numbers"},
		{"step", "# To do\n- [ ] Send Rosa the sourdough order numbers (from: me 2026-12-13; step: open the November sheet; note: " + rosaNote + ")\n",
			"", model.NoticeTodoResult, "Next step: Send Rosa the sourdough order numbers\nStep: open the November sheet"},
		{"result only", "# To do\n" + rosaLine + "\n", "Result 2026-12-14: drafted the mail", model.NoticeTodoResult,
			"Result for Send Rosa the sourdough order numbers\nResult: drafted the mail"},
		{"removed", "# To do\n", "", model.NoticeTodoResult, "Removed from the list: Send Rosa the sourdough order numbers"},
		{"removed with a result", "# To do\n", "Result 2026-12-14: sent them", model.NoticeTodoResult,
			"Result for a removed item: Send Rosa the sourdough order numbers\nResult: sent them"},
		{"nothing", "# To do\n" + rosaLine + "\n", "", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := focusRig(t, "# To do\n"+rosaLine+"\n")
			r.openFocus(t, 0, false)
			r.writeList(t, c.list)
			if c.result != "" {
				r.writeNote(t, "# Send Rosa the sourdough order numbers\n\n## Results\n"+c.result+"\n")
			}
			r.s.flowBack(rosaNote)
			r.s.flowBack(rosaNote) // told once
			day, _ := os.ReadFile(filepath.Join(r.dir, homeDir, chatDir, "2026-12-14.md"))
			if c.status == "" {
				if len(r.chats.todoNotices) != 0 || len(r.chats.told) != 0 || len(day) != 0 {
					t.Errorf("told %q %q %q", r.chats.todoNotices, r.chats.told, day)
				}
				return
			}
			if want := []string{c.status + "|" + c.text + "|" + rosaNote}; !slices.Equal(r.chats.todoNotices, want) {
				t.Errorf("notices %q, want %q", r.chats.todoNotices, want)
			}
			if !slices.Equal(r.chats.told, []string{rosaNote}) {
				t.Errorf("told %q", r.chats.told)
			}
			if want := "## 09:00 To do\n" + c.text + "\n\n"; string(day) != want {
				t.Errorf("chat/ %q, want %q", day, want)
			}
		})
	}
}

// A result quoted in a fence is no result; a tick on the page is the
// page's, not the focus chat's.
func TestFlowBackSkipsWhatIsntTheFocusChats(t *testing.T) {
	r := focusRig(t, "# To do\n"+rosaLine+"\n")
	r.openFocus(t, 0, false)
	r.writeNote(t, "# Send Rosa\n\n```\nResult 2026-12-14: forged\n```\n")
	l := r.list(t)
	if _, err := r.s.ChangeTodo(t.Context(), model.TodoChange{Version: l.Version, Index: 1, Line: rosaLine, Op: "tick"}); err != nil {
		t.Fatal(err)
	}
	r.s.flowBack(rosaNote)
	if len(r.chats.todoNotices) != 0 {
		t.Errorf("told %q", r.chats.todoNotices)
	}
}

// A page change takes in only what it changed: the focus chat's tick of
// its item, not yet told, is still told after a Not now, a duplicate add
// or a tick of another item; and its waiting, after the page set the
// same item's due date.
func TestFlowBackAfterAPageChange(t *testing.T) {
	const beds = "- [ ] Water the beds"
	ticked := "# To do\n" + beds + "\n\n## Done\n- [x] Send Rosa the sourdough order numbers (from: me 2026-12-13; note: " + rosaNote + "; done 2026-12-14)\n"
	waiting := "# To do\n" + beds + "\n- [ ] Send Rosa the sourdough order numbers (from: me 2026-12-13; waiting: Theo; note: " + rosaNote + ")\n"
	for _, c := range []struct {
		name, list, text string
		page             func(t *testing.T, r *rig)
	}{
		{"not now", ticked, "Done in its focus chat: Send Rosa the sourdough order numbers", func(t *testing.T, r *rig) {
			t.Helper()
			r.change(t, r.list(t), 0, "not_now", "")
		}},
		{"a duplicate add", ticked, "Done in its focus chat: Send Rosa the sourdough order numbers", func(t *testing.T, r *rig) {
			t.Helper()
			if _, err := r.s.AddTodo(t.Context(), "water the beds"); err != nil {
				t.Fatal(err)
			}
		}},
		{"another item ticked", ticked, "Done in its focus chat: Send Rosa the sourdough order numbers", func(t *testing.T, r *rig) {
			t.Helper()
			r.change(t, r.list(t), 1, "tick", "")
		}},
		{"its due set", waiting, "Waiting on Theo: Send Rosa the sourdough order numbers", func(t *testing.T, r *rig) {
			t.Helper()
			if out := r.change(t, r.list(t), 2, "due", "2026-12-20"); out.Refused != "" || out.Changed {
				t.Fatalf("due: %+v", out)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := focusRig(t, "# To do\n"+beds+"\n"+rosaLine+"\n")
			r.openFocus(t, 1, false)
			r.writeList(t, c.list)
			c.page(t, r)
			r.s.flowBack(rosaNote)
			if want := []string{c.text}; len(r.chats.todoNotices) != 1 || !strings.Contains(r.chats.todoNotices[0], want[0]) {
				t.Errorf("notices %q, want %q", r.chats.todoNotices, want)
			}
		})
	}
}

// The watch follows the focus chat the chat's status names: its turn's
// end flows back, Undo and the dream wait for its turn, and it holds no
// roll as a side chat does.
func TestTheWatchFollowsTheFocusChat(t *testing.T) {
	r := focusRig(t, "# To do\n"+rosaLine+"\n")
	r.openFocus(t, 0, false)
	r.s.Follow(model.Event{ChatID: "chat-a1", Status: &model.Status{Side: "focus-1", SideTodo: rosaNote}})
	if l := r.list(t); l.Entries[0].FocusChat != "focus-1" {
		t.Errorf("entry %+v", l.Entries[0])
	}
	if err := r.s.update(func(st *state) { st.RollPending = rollSoul }); err != nil {
		t.Fatal(err)
	}
	r.s.see(func(w *watch) { w.pending, w.now = true, true })
	if !r.s.RollFirst("chat-a1", false) {
		t.Error("a focus chat held the roll")
	}
	r.s.Follow(model.Event{ChatID: "focus-1", Status: &model.Status{Busy: true}})
	ctx, cancel := contextWithTimeout(t)
	defer cancel()
	if err := r.s.waitQuiet(ctx); err == nil {
		t.Error("waitQuiet didn't wait for the focus turn")
	}
	r.writeNote(t, "# Send Rosa\n\n## Results\nResult 2026-12-14: sent\n")
	r.s.Follow(model.Event{ChatID: "focus-1", Status: &model.Status{Ended: model.TurnDone}})
	r.s.work.settle()
	if err := r.s.waitQuiet(t.Context()); err != nil {
		t.Errorf("after the turn: %v", err)
	}
	if len(r.chats.todoNotices) != 1 {
		t.Errorf("turn's end told %q", r.chats.todoNotices)
	}
	r.s.Follow(model.Event{ChatID: "chat-a1", Status: &model.Status{Side: "side-2"}})
	if !r.s.watch.Load().side || r.s.watch.Load().focus != "" {
		t.Error("a plain side chat isn't one")
	}
}

// A daemon start that finds the focus chat open starts its memory from
// the chat's status: what it writes back after that still flows back.
func TestFlowBackAfterARestart(t *testing.T) {
	r := focusRig(t, "# To do\n"+rosaLine+"\n")
	r.openFocus(t, 0, false)
	r.open(t) // a daemon start between
	r.s.Follow(model.Event{ChatID: "chat-a1", Status: &model.Status{Side: "focus-1", SideTodo: rosaNote}})
	r.s.work.settle()
	r.writeNote(t, "# Send Rosa\n\n## Results\nResult 2026-12-14: sent\n")
	r.s.Follow(model.Event{ChatID: "focus-1", Status: &model.Status{Ended: model.TurnDone}})
	r.s.work.settle()
	if len(r.chats.todoNotices) != 1 {
		t.Errorf("told %q", r.chats.todoNotices)
	}
}

// What changed while no focus chat was open on the item is not told as
// a later one's: its memory goes as it closes, and starts again as one
// opens.
func TestFlowBackForgetsAClosedFocusChat(t *testing.T) {
	r := focusRig(t, "# To do\n"+rosaLine+"\n")
	r.openFocus(t, 0, false)
	r.s.Follow(model.Event{ChatID: "chat-a1", Status: &model.Status{Side: "focus-1", SideTodo: rosaNote}})
	r.s.Follow(model.Event{ChatID: "chat-a1", Status: &model.Status{}})
	r.s.work.settle()
	r.chats.side, r.chats.sideTodo = "", ""
	r.writeList(t, "# To do\n- [ ] Send Rosa the sourdough order numbers (from: me 2026-12-13; step: open the sheet; note: "+rosaNote+")\n")
	r.writeNote(t, "# Send Rosa\n\n## Results\nResult 2026-12-14: written in the main chat\n")
	r.chats.archived = map[string]string{rosaNote: "arch-1"}
	r.openFocus(t, 0, false)
	r.s.flowBack(rosaNote)
	if len(r.chats.todoNotices) != 0 {
		t.Errorf("told %q", r.chats.todoNotices)
	}
}

// contextWithTimeout is a context that ends soon, for a wait that must
// not end on its own.
func contextWithTimeout(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(t.Context(), 50*time.Millisecond)
}
