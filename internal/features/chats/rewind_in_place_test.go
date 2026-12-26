package chats

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// insideHarness is what inside runs under.
type insideHarness struct{}

func (insideHarness) Info() model.HarnessInfo {
	return model.HarnessInfo{Name: "inside", SteerAtOnce: true, Continues: true, Moves: true}
}

func (insideHarness) ForkAt(*acp.InitializeResponse) func(string) Meta { return model.ForkAfterMeta }

// goesBack is an inside that goes back in place, makes its chats shorter and
// answers questions beside them. Its history is what a test says.
type goesBack struct {
	*inside

	back     []string // the items it went back to
	backErr  error
	compacts []string // the hints, "plain" for one without the model
}

func (a *goesBack) Rewind(_ context.Context, id acp.SessionID, item string) error {
	a.back = append(a.back, item)
	if a.backErr == nil {
		a.in(string(id), a.history)
	}
	return a.backErr
}

func (a *goesBack) Compact(_ context.Context, _ acp.SessionID, hint string, plain bool) (func(context.Context) (*acp.PromptResponse, error), error) {
	select {
	case err := <-a.refuse:
		return nil, err
	default:
	}
	if plain {
		hint = "plain"
	}
	a.compacts = append(a.compacts, hint)
	return a.turn, nil
}

func (a *goesBack) Ask(_ context.Context, _ acp.SessionID, question string) (string, error) {
	if !strings.Contains(question, "+flour") {
		return "", errors.New("it wasn't asked about the diff")
	}
	return "```\nAdd flour\n```", nil
}

func goesBackChat(t *testing.T) (*Service, *goesBack, *chat) {
	t.Helper()
	var first *goesBack
	svc, _, c, _ := insideChatOf(t, func(a *inside) Agent {
		b := &goesBack{inside: a}
		if first == nil {
			first = b
		}
		return b
	})
	return svc, first, c
}

var rewoundLine = model.Item{ID: "w9", Kind: model.Notice, Status: model.NoticeRewound, Text: "Rewound", Rewindable: true}

func insideReply(id, text string) model.MessagePiece {
	return model.MessagePiece{Kind: model.AgentMessage, ID: id, Text: text, Rewindable: true}
}

// A rewind to before a message gives it back, and its line undoes it. The
// chat keeps its session, and what the model hasn't isn't shown.
func TestRewindInPlace(t *testing.T) {
	svc, a, c := goesBackChat(t)
	bread := a.bake(t, svc, c)
	a.tell(insideReply("r2", "Baked."))
	a.ends <- nil
	idle(t, c)
	cake := a.bake(t, svc, c)
	if _, err := svc.Rewind(t.Context(), c.id, bread); err == nil || !strings.Contains(err.Error(), "busy") {
		t.Errorf("while it works: %v", err)
	}
	a.tell(insideReply("r5", "Baked too."))
	a.ends <- errors.New("no flour")
	idle(t, c)
	wantShown(t, c, "U Bake|A Baked.|U Bake|A Baked too.|N The turn failed: no flour")
	if !c.record.Failed {
		t.Error("its last turn doesn't count as failed")
	}

	first := []model.Item{{ID: bread, Kind: model.UserMessage, Text: "Bake", Rewindable: true}, {ID: "r2", Kind: model.AgentMessage, Text: "Baked.", Rewindable: true}}
	a.history = model.HistoryTold{Items: append(slices.Clone(first), rewoundLine), Gone: []string{cake, "r5"}}
	m, err := svc.Rewind(t.Context(), c.id, cake)
	if err != nil || m.Text != "Bake" || m.ID != cake && m.ID != "" {
		t.Errorf("it gave back %+v, %v", m, err)
	}
	wantShown(t, c, "U Bake|A Baked.|N Rewound")
	if c.record.Failed {
		t.Error("its last turn still counts as failed")
	}
	if c.sid != "s1" || len(c.record.Earlier) != 0 {
		t.Errorf("it is on session %s, after %v", c.sid, c.record.Earlier)
	}

	a.history = model.HistoryTold{Items: append(slices.Clone(first), rewoundLine,
		model.Item{ID: cake, Kind: model.UserMessage, Text: "Bake", Rewindable: true}, model.Item{ID: "r5", Kind: model.AgentMessage, Text: "Baked too.", Rewindable: true},
		model.Item{ID: "w10", Kind: model.Notice, Status: model.NoticeRewound, Text: "Undone", Rewindable: true})}
	if m, err := svc.Rewind(t.Context(), c.id, "w9"); err != nil || m.Text != "" {
		t.Errorf("undoing it gave back %+v, %v", m, err)
	}
	wantShown(t, c, "U Bake|A Baked.|N Rewound|U Bake|A Baked too.|N Undone")

	a.backErr = errors.New("gone")
	if _, err := svc.Rewind(t.Context(), c.id, "r5"); err == nil || c.busyLocked() {
		t.Errorf("a refused one: %v", err)
	}
	if !slices.Equal(a.back, []string{cake, "w9", "r5"}) {
		t.Errorf("it went back to %v", a.back)
	}
}

// To before the first message the chat has no title, as a new one, and takes
// its next message's.
func TestRewindInPlaceToTheStart(t *testing.T) {
	svc, a, c := goesBackChat(t)
	id := a.bake(t, svc, c)
	a.ends <- nil
	idle(t, c)
	if c.record.Title != "Bake" {
		t.Fatalf("it is titled %q", c.record.Title)
	}
	a.history = model.HistoryTold{Items: []model.Item{rewoundLine}, Gone: []string{id}}
	_, err := svc.Rewind(t.Context(), c.id, id)
	testcheck.NoErr(t, err)
	if c.record.Title != "" {
		t.Errorf("it is still titled %q", c.record.Title)
	}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Knead"}, SendIdle))
	<-a.went
	a.ends <- nil
	idle(t, c)
	wantShown(t, c, "N Rewound|U Knead")
	if c.record.Title != "Knead" {
		t.Errorf("it is titled %q", c.record.Title)
	}
}

// A Stop before any reply takes the message back by the same way.
func TestAStopGoesBackInPlace(t *testing.T) {
	svc, a, c := goesBackChat(t)
	id := a.bake(t, svc, c)
	a.history = model.HistoryTold{Items: []model.Item{rewoundLine}, Gone: []string{id}}
	a.cancels <- nil
	m, err := svc.Stop(t.Context(), c.id, true)
	if err != nil || m == nil || m.Text != "Bake" {
		t.Errorf("it gave back %+v, %v", m, err)
	}
	if !slices.Equal(a.back, []string{id}) || strings.Contains(shownLines(c), "U ") {
		t.Errorf("it went back to %v and shows %q", a.back, shownLines(c))
	}
}

// It can't go back to a message it never had, until that one is sent again.
func TestRewindInPlaceNeedsTheMessage(t *testing.T) {
	svc, a, c := goesBackChat(t)
	a.refuse <- errors.New("the image is too large")
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Bake"}, SendIdle))
	eventually(t, c, func() bool { return c.unsent != "" && !c.busyLocked() })
	if c.items[0].Rewindable {
		t.Error("it can go back to a message it never had")
	}
	testcheck.NoErr(t, svc.Continue(t.Context(), c.id))
	<-a.went
	a.ends <- nil
	idle(t, c)
	if !c.items[0].Rewindable {
		t.Error("it can't go back to a message it has")
	}
}

// An undo brings a message back with its files and with who sent it, which the
// agent's history doesn't say, also after a move and in a fork.
func TestAnUndoGivesTheFilesBack(t *testing.T) {
	svc, a, c := goesBackChat(t)
	id := a.bake(t, svc, c)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "With this", Files: []string{"recipe.md"}}, SendQueue))
	eventually(t, c, func() bool { return len(c.items) == 2 && !c.steering })
	a.ends <- nil
	idle(t, c)
	c.items[0].FromChat = &model.FromChat{ID: "shop", Title: "The shop"}
	steered, from := c.items[1].ID, filepath.Join(c.record.Folder, "recipe.md")

	a.history = model.HistoryTold{Items: []model.Item{rewoundLine}, Gone: []string{id, steered}}
	m, err := svc.Rewind(t.Context(), c.id, steered)
	if err != nil || !slices.Equal(m.Files, []string{"recipe.md"}) || len(c.record.TakenOut) != 2 {
		t.Fatalf("it gave back %+v, %v, and keeps %+v", m, err, c.record.TakenOut)
	}
	fork, err := svc.ForkAsChat(t.Context(), c.id, "")
	testcheck.NoErr(t, err)
	if got := svc.opened(fork).record.TakenOut; len(got) != 2 {
		t.Errorf("its fork keeps %+v", got)
	}

	c.mu.Lock()
	was := c.record.Folder
	c.record.Folder = t.TempDir()
	c.movedLocked(was)
	c.mu.Unlock()
	a.history = model.HistoryTold{Items: []model.Item{{ID: id, Kind: model.UserMessage, Text: "Bake"}, {ID: steered, Kind: model.UserMessage, Text: "With this"},
		{ID: "w10", Kind: model.Notice, Status: model.NoticeRewound, Text: "Undone", Rewindable: true}}, Gone: []string{"w9"}}
	_, err = svc.Rewind(t.Context(), c.id, "w9")
	testcheck.NoErr(t, err)
	if it := c.items[0]; it.FromChat == nil || it.FromChat.ID != "shop" || it.Steered {
		t.Errorf("the first is %+v", it)
	}
	if it := c.items[1]; !it.Steered || it.FromChat != nil || !slices.Equal(it.Files, []string{from}) {
		t.Errorf("the second is %+v", it)
	}
	if len(c.record.TakenOut) != 0 {
		t.Errorf("it still keeps %+v", c.record.TakenOut)
	}
}
