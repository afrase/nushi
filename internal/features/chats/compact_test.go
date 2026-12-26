package chats

import (
	"context"
	"errors"
	"slices"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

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

// The commands the agent tells keep /compact, which a skill of that name
// doesn't replace or double: in a new chat, whose agent tells them before the
// session has an id, when they change, and in one reopened or forked.
func TestCompactStaysBesideTheAgentsCommands(t *testing.T) {
	lists := []model.Command{{Name: "glaze"}, {Name: "compact", Description: "Presses a cake"}}
	var last *goesBack
	svc, _, c, _ := insideChatOf(t, func(a *inside) Agent {
		a.lists = lists
		last = &goesBack{inside: a}
		return last
	})
	want := func(c *chat, when string, more ...model.Command) {
		t.Helper()
		all := append([]model.Command{compactCommand}, more...)
		c.mu.Lock()
		defer c.mu.Unlock()
		if got := c.commandsLocked(); !slices.Equal(got, all) {
			t.Errorf("%s it offers %+v, want %+v", when, got, all)
		}
		if got := svc.remembered.Commands("inside"); !slices.Equal(got, all) {
			t.Errorf("%s the next chat would offer %+v, want %+v", when, got, all)
		}
	}
	glaze, proof := model.Command{Name: "glaze"}, model.Command{Name: "proof", Hint: "[page]"}
	want(c, "new,", glaze)
	last.tell(model.CommandsListed{Commands: []model.Command{glaze, proof}})
	want(c, "after a change,", glaze, proof)
	last.tell(model.CommandsListed{Commands: []model.Command{}})
	want(c, "with every skill off,")

	lists = []model.Command{proof}
	testcheck.NoErr(t, svc.Reload(c.id))
	eventually(t, c, func() bool { return c.agent != nil && !c.busyLocked() })
	want(c, "reopened,", proof)

	lists = []model.Command{}
	testcheck.NoErr(t, svc.Reload(c.id))
	eventually(t, c, func() bool { return c.agent != nil && !c.busyLocked() })
	want(c, "reopened with none,")
	last.tell(model.CommandsListed{Commands: []model.Command{proof}})

	lists = nil // it tells them later
	testcheck.NoErr(t, svc.Reload(c.id))
	eventually(t, c, func() bool { return c.agent != nil && !c.busyLocked() })
	want(c, "reopened with nothing told,", proof)

	last.bake(t, svc, c)
	last.ends <- nil
	idle(t, c)
	lists = []model.Command{glaze, proof}
	id, err := svc.ForkAsChat(t.Context(), c.id, "")
	testcheck.NoErr(t, err)
	want(svc.opened(id), "forked,", glaze, proof)
}

// The next chat of an agent that tells its commands late offers what the last one
// had until then, and doesn't forget it.
func TestCommandsToldLate(t *testing.T) {
	svc, a, c := goesBackChat(t)
	want := []model.Command{compactCommand, {Name: "proof"}}
	a.tell(model.CommandsListed{Commands: want[1:]})
	next := startChat(t, svc, t.TempDir())
	next.mu.Lock()
	defer next.mu.Unlock()
	if got := next.commandsLocked(); !slices.Equal(got, want) || !slices.Equal(svc.remembered.Commands(c.kind.Name), want) {
		t.Errorf("it offers %+v", got)
	}
}

// coldOven is an inside that tells its commands and then fails to reopen.
type coldOven struct{ *inside }

func (a coldOven) LoadSession(_ context.Context, req *acp.LoadSessionRequest) (*acp.LoadSessionResponse, error) {
	a.list(req.SessionID)
	return nil, errors.New("the oven is cold")
}

// A chat whose session doesn't open keeps the commands it had, and an agent
// that can't compact offers only its own.
func TestCommandsToldByAnOpenThatFails(t *testing.T) {
	lists := []model.Command{{Name: "glaze"}}
	svc, a, c, _ := insideChatOf(t, func(a *inside) Agent {
		a.lists = lists
		return coldOven{a}
	})
	a.bake(t, svc, c)
	a.ends <- nil
	idle(t, c)
	lists = []model.Command{{Name: "proof"}}
	testcheck.NoErr(t, svc.Reload(c.id))
	eventually(t, c, func() bool { return c.reopenFailed && !c.busyLocked() })
	c.mu.Lock()
	defer c.mu.Unlock()
	if !slices.Equal(c.commands, []model.Command{{Name: "glaze"}}) || c.earlyListed != nil {
		t.Errorf("it offers %+v, and holds %+v", c.commands, c.earlyListed)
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

// A skill that a Compacter lists is no command that it runs itself: a message with
// one lets a held queue go, also where the model's server counts no tokens.
func TestAMessageWithASkillLetsTheHeldQueueGo(t *testing.T) {
	svc, a, c := goesBackChat(t)
	a.tell(model.CommandsListed{Commands: []model.Command{{Name: "proof"}}})
	a.used = &acp.Usage{}
	a.bake(t, svc, c)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "/compact"}, SendQueue)) // never steered in
	a.ends <- errors.New("no oven")
	eventually(t, c, func() bool { return !c.busyLocked() && c.held && len(c.queue) == 1 })
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "/proof the rye page"}, SendIdle))
	a.ends <- nil
	eventually(t, c, func() bool { return c.compacting && len(c.queue) == 0 })
	a.ends <- nil
	idle(t, c)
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
