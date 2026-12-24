package chats

import (
	"errors"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// /compact is a turn with no message, here and when it waited its turn.
func TestCompactInPlace(t *testing.T) {
	svc, a, c := goesBackChat(t)
	if !slices.ContainsFunc(c.commands, func(m model.Command) bool { return m.Name == "compact" }) {
		t.Errorf("the chat lists %+v", c.commands)
	}
	a.bake(t, svc, c)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "/compact the oven's heat"}, SendQueue))
	a.tell(insideReply("r2", "Baked."))
	if _, steered := a.texts(); len(steered) > 0 || len(c.queue) != 1 {
		t.Errorf("steered %v, queue %v", steered, c.queue)
	}
	a.ends <- nil
	eventually(t, c, func() bool { return c.compacting })
	a.tell(model.NoticeTold{Item: model.Item{ID: "k4", Kind: model.Notice, Status: model.NoticeCompacting, Text: "Summing up"}})
	a.tell(model.NoticeTold{Item: model.Item{ID: "k4", Kind: model.Notice, Status: model.NoticeSummary, Text: "Bread was baked"}})
	a.ends <- nil
	idle(t, c)
	wantShown(t, c, "U Bake|A Baked.|N Bread was baked")
	if !slices.Equal(a.compacts, []string{"the oven's heat"}) {
		t.Errorf("it was asked %q", a.compacts)
	}

	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "/compact"}, SendIdle))
	a.ends <- tooLongError{errors.New("too long")}
	idle(t, c)
	if last := c.items[len(c.items)-1]; !last.TooLong || last.Status != model.NoticeTurnFailed {
		t.Errorf("the notice is %+v", last)
	}
	testcheck.NoErr(t, svc.CompactPlain(t.Context(), c.id))
	if err := svc.CompactPlain(t.Context(), c.id); err == nil {
		t.Error("it began twice")
	}
	a.ends <- nil
	idle(t, c)
	if !slices.Equal(a.compacts, []string{"the oven's heat", "", "plain"}) {
		t.Errorf("it was asked %q", a.compacts)
	}
}

// One that never began, at once or after a wait, is no failed turn: Continue
// would have the agent work on instead.
func TestACompactionThatNeverBegan(t *testing.T) {
	svc, a, c := goesBackChat(t)
	a.bake(t, svc, c)
	a.ends <- nil
	idle(t, c)
	a.refuse <- errors.New("the chat is in use")
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "/compact"}, SendIdle))
	idle(t, c)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "/compact"}, SendIdle))
	a.ends <- unsentError{errors.New("the chat is in use")}
	idle(t, c)
	wantShown(t, c, "U Bake|N Couldn't compact the chat: the chat is in use|N Couldn't compact the chat: the chat is in use")
	for _, it := range c.items[1:] {
		if it.Status != model.NoticeError {
			t.Errorf("the notice is %+v", it)
		}
	}
}

type tooLongError struct{ error }

func (tooLongError) TooLong() {}

// An agent that can't is asked with a prompt, as ever.
func TestCompactIsAPromptForOthers(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "/compact"}, SendIdle))
	<-a.went
	a.ends <- nil
	idle(t, c)
	wantShown(t, c, "U /compact")
	if err := svc.CompactPlain(t.Context(), c.id); !errors.Is(err, errNoCompact) {
		t.Errorf("got %v", err)
	}
}
