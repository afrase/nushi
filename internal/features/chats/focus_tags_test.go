package chats

import (
	"slices"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// promptTexts are the text blocks of the agent's last prompt.
func (f *fakeAgent) promptTexts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, b := range f.prompt {
		if b.Text != nil {
			out = append(out, b.Text.Text)
		}
	}
	return out
}

// Do it sends the item's tag alone, its user item showing the item's
// text, not words; a second one while the turn runs is refused.
func TestDoItSendsTheTagAlone(t *testing.T) {
	svc, agent, c := newFocusAssistant(t, nil)
	ctx := t.Context()
	id, err := svc.OpenFocus(ctx, c.id, sendRosa, sendRosaText)
	testcheck.NoErr(t, err)
	side := svc.opened(id)
	agent.updates, agent.gate = []acp.SessionUpdate{chunk("f1", "starting")}, make(chan struct{})
	testcheck.NoErr(t, svc.PromptTodo(ctx, id, sendRosa, sendRosaText))
	if err := svc.PromptTodo(ctx, id, sendRosa, sendRosaText); err == nil {
		t.Error("a second Do it while the first runs went")
	}
	agent.release()
	idle(t, side)
	agent.mu.Lock()
	agent.gate = nil // the next turn runs through
	agent.mu.Unlock()
	if got := agent.promptTexts(); !slices.Equal(got, []string{`<nushi-todo-do note="` + sendRosa + `"/>`}) {
		t.Errorf("prompt %q", got)
	}
	side.mu.Lock()
	first := side.items[0]
	side.mu.Unlock()
	if first.Kind != model.UserMessage || first.Text != "" || first.Todo != sendRosaText {
		t.Errorf("Do it's item %+v", first)
	}
	// The next message is the user's own, with no tag before it.
	turn(t, svc, side, "use the second sheet")
	if got := agent.promptTexts(); !slices.Equal(got, []string{"use the second sheet"}) {
		t.Errorf("after Do it, prompt %q", got)
	}
	if err := svc.PromptTodo(ctx, c.id, sendRosa, sendRosaText); err == nil {
		t.Error("Do it in the main chat went")
	}
}

// The user's first message in a focus chat goes after the item's tag;
// the next one doesn't.
func TestAFocusChatsFirstMessageNamesItsItem(t *testing.T) {
	svc, agent, c := newFocusAssistant(t, nil)
	id, err := svc.OpenFocus(t.Context(), c.id, sendRosa, sendRosaText)
	testcheck.NoErr(t, err)
	side := svc.opened(id)
	turn(t, svc, side, "what's left?")
	if got := agent.promptTexts(); !slices.Equal(got, []string{`<nushi-todo note="` + sendRosa + `"/>`, "what's left?"}) {
		t.Errorf("first prompt %q", got)
	}
	turn(t, svc, side, "and then?")
	if got := agent.promptTexts(); !slices.Equal(got, []string{"and then?"}) {
		t.Errorf("second prompt %q", got)
	}
}

// A focus chat kept across a restart before its first message still
// names its item then.
func TestTheFirstMessagesTagOutlivesARestart(t *testing.T) {
	agent := &fakeAgent{numberSessions: true}
	sessions := &liveSessions{}
	svc, agent, c := newAssistantOn(t, Options{Sessions: sessions}, agent)
	turn(t, svc, c, "good morning")
	_, err := svc.OpenFocus(t.Context(), c.id, sendRosa, sendRosaText)
	testcheck.NoErr(t, err)
	svc.Close()
	agent.mu.Lock()
	agent.history = nil // the fake replays one history for every session: the focus chat's has nothing yet
	agent.mu.Unlock()
	again := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}}, Options{Sessions: sessions})
	t.Cleanup(again.Close)
	id, _, err := again.SideNow(t.Context(), c.id)
	testcheck.NoErr(t, err)
	turn(t, again, again.opened(id), "what's left?")
	if got := agent.promptTexts(); len(got) != 2 || got[0] != `<nushi-todo note="`+sendRosa+`"/>` {
		t.Errorf("first prompt after a restart %q", got)
	}
}

// A replayed Do it is read back as one: its item's text from the focus
// chat's title, no text of its own.
func TestAReplayedDoItIsReadBack(t *testing.T) {
	c := &chat{record: model.ChatRecord{Todo: sendRosa, Title: "To do: " + sendRosaText}}
	it := model.Item{Kind: model.UserMessage, Text: `<nushi-todo-do note="` + sendRosa + `"/>`}
	if !c.unnotedLocked(&it) || it.Text != "" || it.Todo != sendRosaText {
		t.Errorf("read back %+v", it)
	}
}

// A result is told to the main chat once a note, before its next prompt
// only.
func TestAResultIsToldBeforeTheNextMessage(t *testing.T) {
	svc, agent, c := newFocusAssistant(t, nil)
	other := "todo/2026-12-15-order-seed-trays.md"
	for _, n := range []string{sendRosa, sendRosa, other} {
		testcheck.NoErr(t, svc.NoteTodoResult(c.id, n))
	}
	turn(t, svc, c, "anything new?")
	want := []string{`<nushi-todo-result note="` + sendRosa + `"/>`, `<nushi-todo-result note="` + other + `"/>`, "anything new?"}
	if got := agent.promptTexts(); !slices.Equal(got, want) {
		t.Errorf("prompt %q, want %q", got, want)
	}
	turn(t, svc, c, "thanks")
	if got := agent.promptTexts(); !slices.Equal(got, []string{"thanks"}) {
		t.Errorf("next prompt %q", got)
	}
	psvc, _, plain := newChat(t, claudeSession, &memModes{})
	if err := psvc.NoteTodoResult(plain.id, sendRosa); err == nil {
		t.Error("a project chat took a result")
	}
}

// A To do notice shows in the main chat with its Open, and is never sent
// to the agent.
func TestATodoNoticeIsTheAppsAlone(t *testing.T) {
	svc, agent, c := newFocusAssistant(t, nil)
	text := "Done in its own chat: " + sendRosaText + "\nResult: sent the numbers"
	testcheck.NoErr(t, svc.AddTodoNotice(c.id, model.NoticeTodoDone, text, sendRosa))
	c.mu.Lock()
	last := c.items[len(c.items)-1]
	c.mu.Unlock()
	if last.Kind != model.Notice || last.Status != model.NoticeTodoDone || last.Text != text ||
		!slices.Equal(last.Options, []model.Option{{ID: sendRosa, Name: "Open"}}) {
		t.Errorf("notice %+v", last)
	}
	turn(t, svc, c, "hi")
	if got := agent.promptTexts(); !slices.Equal(got, []string{"hi"}) {
		t.Errorf("prompt %q", got)
	}
	if err := svc.AddTodoNotice(c.id, model.NoticeError, text, sendRosa); err == nil {
		t.Error("a notice of another kind went")
	}
	psvc, _, plain := newChat(t, claudeSession, &memModes{})
	if err := psvc.AddTodoNotice(plain.id, model.NoticeTodoDone, text, sendRosa); err == nil {
		t.Error("a project chat took a To do notice")
	}
}
