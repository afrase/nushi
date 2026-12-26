package otherchats

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// The fake's side of archiving: what it was asked, "<what> <id>", and what
// holds a chat.
type keeping struct {
	kept  []string
	by    model.ByAgent    // the last archive's
	holds map[string]error // by chat
	said  []string         // SayInCode's, "<id>: <text>"
	then  func()           // runs in each act
	stays map[string]model.DeletedChat
}

func (f *keeping) keep(what, id string, stop bool) error {
	if f.then != nil {
		f.then()
	}
	if err := f.holds[id]; err != nil && !stop {
		return err
	}
	f.kept = append(f.kept, what+" "+id)
	return nil
}

func (f *keeping) ArchiveBy(id string, by model.ByAgent) error {
	f.by = by
	return f.keep("archive", id, by.Stop)
}
func (f *keeping) ArchiveAtTurnEnd(id string, stop bool) error { return f.keep("later", id, stop) }
func (f *keeping) BringBack(id string) error                   { return f.keep("back", id, false) }
func (f *keeping) DeleteBy(_ context.Context, id string, by model.ByAgent) (model.DeletedChat, error) {
	f.by = by
	if err := f.keep("delete", id, by.Stop); err != nil {
		return model.DeletedChat{}, err
	}
	return f.stays[id], nil
}
func (f *keeping) SayInCode(id, text string) { f.said = append(f.said, id+": "+text) }

var errWorking error = &model.ChatHeldError{Why: "it is working"}

// chats_archive archives the chats it names, says what each was, and leaves
// those that something holds, the rest going on. The calling chat goes later.
func TestChatsArchive(t *testing.T) {
	s, f := sendSet()
	f.holds = map[string]error{"old": errWorking, "fresh": errors.New("disk full: /work/blog")}
	i := slices.IndexFunc(f.records, func(r model.ChatRecord) bool { return r.ID == "review" })
	f.records[i].Pin, f.records[i].Done = 1, true
	text, err := callAs(t, s, caller, archiveTool, `{"ids":["review","old","review","nobody","helper","fresh","caller"]}`)
	testcheck.NoErr(t, err)
	want := `{"changed":[{"id":"review","title":"Cart review","was":{"pinned":true},"unread":true},{"id":"caller","title":"Plan the release","later":true}],` +
		`"left":[{"id":"old","title":"Fix the footer","why":"it is working"},{"id":"nobody","why":"no chat has this id: chats_list lists them"},` +
		`{"id":"helper","title":"Assistant","why":"the assistant's chat stays as it is"},{"id":"fresh","why":"Nushi couldn't archive it"}]}`
	if text != want {
		t.Errorf("answered\n%s\nwant\n%s", text, want)
	}
	if !slices.Equal(f.kept, []string{"archive review", "later caller"}) {
		t.Errorf("did %q", f.kept)
	}
	if want := (model.ByAgent{From: model.FromChat{ID: "caller", Title: "Plan the release"}}); f.by != want {
		t.Errorf("asked by %+v", f.by)
	}
	if !slices.Equal(f.said, []string{"caller: Archived 1 chat: Cart review."}) {
		t.Errorf("said %q", f.said)
	}

	f.kept = nil
	text, err = callAs(t, s, caller, archiveTool, `{"ids":["old"],"stop":true}`)
	if err != nil || text != `{"changed":[{"id":"old","title":"Fix the footer"}]}` || !slices.Equal(f.kept, []string{"archive old"}) {
		t.Errorf("with stop: %s, %v; did %q", text, err, f.kept)
	}
}

// With archived false it brings chats back, and says so in code: the line that
// they were archived would stand last otherwise. Not of the calling chat, which
// only stays open.
func TestChatsArchiveBringsBack(t *testing.T) {
	s, f := sendSet()
	text, err := callAs(t, s, caller, archiveTool, `{"ids":["gone"],"archived":false}`)
	if err != nil || text != `{"changed":[{"id":"gone","title":"Archived work"}]}` || !slices.Equal(f.kept, []string{"back gone"}) || !slices.Equal(f.said, []string{"caller: Brought back 1 chat: Archived work."}) {
		t.Errorf("%s, %v; did %q, said %q", text, err, f.kept, f.said)
	}
	f.said = nil
	if _, err := callAs(t, s, caller, archiveTool, `{"archived":false}`); err != nil || len(f.said) > 0 {
		t.Errorf("itself: %v; said %q", err, f.said)
	}
}

// Left out, ids is the calling chat, but not from a side chat, whose own
// session would end.
func TestChatsArchiveThisChat(t *testing.T) {
	s, f := sendSet()
	text, err := callAs(t, s, caller, archiveTool, `{}`)
	if err != nil || text != `{"changed":[{"id":"caller","title":"Plan the release","later":true}]}` || !slices.Equal(f.kept, []string{"later caller"}) || len(f.said) > 0 {
		t.Errorf("%s, %v; did %q, said %q", text, err, f.kept, f.said)
	}
	side := tools.Grant{Chat: "caller", Side: true}
	for _, args := range []string{`{}`, `{"ids":["caller"],"stop":true}`} {
		if _, err := callAs(t, s, side, archiveTool, args); err == nil || err.Error() != "Nothing was archived. “Plan the release”: a side chat can't archive the chat beside it." {
			t.Errorf("from a side chat, %s: %v", args, err)
		}
	}
	if _, err := callAs(t, s, side, archiveTool, `{"ids":["old"]}`); err != nil {
		t.Errorf("a side chat archives another: %v", err)
	}
}

// When nothing changed at all the call fails in the same words, which stay
// out of the log.
func TestChatsArchiveChangesNothing(t *testing.T) {
	s, f := sendSet()
	f.holds = map[string]error{"old": errWorking}
	_, err := callAs(t, s, caller, archiveTool, `{"ids":["old","nobody"]}`)
	logged, ok := err.(tools.Logged) //nolint:errorlint // as tools.Service takes it, unwrapped
	if !ok || err.Error() != "Nothing was archived. “Fix the footer”: it is working. nobody: no chat has this id: chats_list lists them." || logged.Logged() != "nothing was archived" {
		t.Errorf("failed with %v", err)
	}
	f.holds["gone"] = &model.ChatHeldError{Why: "a side chat of the assistant's chat stays archived"}
	if _, err := callAs(t, s, caller, archiveTool, `{"ids":["gone"],"archived":false}`); err == nil || err.Error() != "Nothing was brought back. “Archived work”: a side chat of the assistant's chat stays archived." {
		t.Errorf("failed with %v", err)
	}
	if len(f.said) > 0 {
		t.Errorf("said %q", f.said)
	}
}

func TestChatsArchiveArguments(t *testing.T) {
	s, f := sendSet()
	many, _ := json.Marshal(slices.Repeat([]string{"old"}, maxChats+1))
	for _, args := range []string{`{"ids":[]}`, `{"ids":[""]}`, `{"ids":"old"}`, `{"id":"old"}`, `{"ids":` + string(many) + `}`,
		`{"ids":["` + strings.Repeat("x", maxID+1) + `"]}`, `{"ids":["old"],"archived":"no"}`} {
		if _, err := callAs(t, s, caller, archiveTool, args); !errors.Is(err, errArchiveArgs) {
			t.Errorf("%.80s: %v", args, err)
		}
	}
	if len(f.kept) > 0 {
		t.Errorf("did %q", f.kept)
	}
}

// A call that has run long begins no further chat, so its answer still
// reaches the agent.
func TestChatsArchiveStopsInTime(t *testing.T) {
	s, f := sendSet()
	at := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	f.then = func() { at = at.Add(callTime / 2) }
	text, err := callAs(t, s, caller, archiveTool, `{"ids":["review","old","fresh"]}`)
	testcheck.NoErr(t, err)
	if !slices.Equal(f.kept, []string{"archive review", "archive old"}) || !strings.Contains(text, `"left":[{"id":"fresh","why":"not reached in time: call again"}]`) {
		t.Errorf("did %q: %s", f.kept, text)
	}
}

// Every session has all three but a hidden one, whatever the setting for messages
// says, and their annotations say which can be undone.
func TestChangingToolsListed(t *testing.T) {
	s, _ := sendSet()
	s.UseDeps(Deps{MessageChats: func() bool { return false }})
	for name, want := range map[string]tools.Annotations{archiveTool: {IdempotentHint: true}, deleteTool: {DestructiveHint: true}, updateTool: {IdempotentHint: true}} {
		for _, g := range []tools.Grant{caller, {Chat: "caller", Side: true}, {Chat: "caller", Hidden: true}} {
			var got *tools.Tool
			for _, tool := range s.Tools(g) {
				if tool.Name == name {
					got = &tool
				}
			}
			if (got != nil) == g.Hidden {
				t.Fatalf("%s, %+v: listed %v", name, g, got != nil)
			}
			if got != nil && *got.Annotations != want {
				t.Errorf("%s annotated %+v", name, got.Annotations)
			}
		}
		if _, err := callAs(t, s, tools.Grant{Chat: "caller", Hidden: true}, name, `{"ids":["old"]}`); !errors.Is(err, errTool) {
			t.Errorf("%s, hidden: %v", name, err)
		}
	}
}
