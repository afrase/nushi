package chats

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// fails makes the pair's second chat end a turn as failed, and every later one
// go well.
func (p chatPair) fails(t *testing.T) {
	t.Helper()
	p.b.mu.Lock()
	p.b.turnErr = errors.New("the model is overloaded")
	p.b.mu.Unlock()
	turn(t, p.svc, p.cb, "Bake")
	p.b.mu.Lock()
	p.b.turnErr = nil
	p.b.mu.Unlock()
}

// messagesOf are the messages of chat c's transcript, the user's and other chats'.
func messagesOf(c *chat) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, it := range c.items {
		if it.Kind == model.UserMessage {
			out = append(out, it.Text)
		}
	}
	return out
}

func wantMessages(t *testing.T, c *chat, want ...string) {
	t.Helper()
	if got := messagesOf(c); !slices.Equal(got, want) {
		t.Errorf("it had %q, want %q", got, want)
	}
}

// A chat whose turn failed takes a message from another at once, awake or
// asleep: nobody needs to write there first.
func TestAMessageFromAChatGoesIntoAFailedChat(t *testing.T) {
	for _, asleep := range []bool{false, true} {
		p := newChatPair(t, Options{})
		p.fails(t)
		if asleep {
			testcheck.NoErr(t, p.svc.Sleep(p.cb.id))
		}
		sent, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "Go on, please.")
		testcheck.NoErr(t, err)
		if sent == asleep {
			t.Errorf("asleep %v: sent at once %v", asleep, sent)
		}
		eventually(t, p.cb, func() bool { return !p.cb.busyLocked() && len(p.cb.queue) == 0 })
		wantMessages(t, p.cb, "Bake", "Go on, please.")
	}
}

// So does one that an agent stopped. The user's own stop after it holds as
// any stop of theirs does, asleep too, and until they write there.
func TestAMessageFromAChatGoesWhereAnAgentStopped(t *testing.T) {
	p := newChatPair(t, Options{})
	stopped := func(by func() error) {
		t.Helper()
		p.b.mu.Lock()
		p.b.gate = make(chan struct{})
		p.b.mu.Unlock()
		testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Bake"}, SendIdle))
		testcheck.NoErr(t, by())
		idle(t, p.cb)
		p.b.mu.Lock()
		p.b.gate = nil
		p.b.mu.Unlock()
	}
	send := func() error {
		_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "Go on, please.")
		return err
	}
	stopped(func() error { return p.svc.StopBy(t.Context(), p.cb.id, tidy(false).From) })
	testcheck.NoErr(t, send())
	idle(t, p.cb)
	wantMessages(t, p.cb, "Bake", "Go on, please.")

	stopped(func() error { _, err := p.svc.Stop(t.Context(), p.cb.id, false); return err })
	testcheck.NoErr(t, p.svc.Sleep(p.cb.id))
	if err := send(); !errors.Is(err, ErrChatStopped) {
		t.Errorf("after the user's stop: %v", err)
	}
	wantMessages(t, p.cb, "Bake", "Go on, please.", "Bake")
}

// A turn its agent ended as cancelled with no stop of Nushi's (the user turned
// a permission down) is the user's to go on with too.
func TestATurnTheAgentCancelledIsTheUsers(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Bake"}, SendIdle))
	testcheck.Wait(t, "the prompt", func() bool { sent, _ := p.b.texts(); return len(sent) == 1 })
	p.b.mu.Lock()
	p.b.cancelled = true
	p.b.mu.Unlock()
	p.b.release()
	idle(t, p.cb)
	if _, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "Go on."); !errors.Is(err, ErrChatStopped) {
		t.Errorf("into it: %v", err)
	}
}

// What the user wrote and that waits after a failed turn is theirs to let go:
// another chat's message neither passes it nor sends it.
func TestAMessageFromAChatLeavesTheUsersWaiting(t *testing.T) {
	p := newChatPair(t, Options{})
	p.fails(t)
	p.cb.mu.Lock()
	p.cb.queue = []model.Message{{ID: "m1", Text: "And the rolls"}}
	p.cb.mu.Unlock()
	if _, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "Go on."); !errors.Is(err, ErrChatStopped) {
		t.Errorf("past the user's: %v", err)
	}
	// Out for steering as the turn failed, it is about to be back there.
	p.cb.mu.Lock()
	p.cb.queue, p.cb.steering = nil, true
	p.cb.mu.Unlock()
	if _, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "Go on."); !errors.Is(err, ErrChatStopped) {
		t.Errorf("past one out for steering: %v", err)
	}
	p.cb.mu.Lock()
	p.cb.steering = false
	p.cb.mu.Unlock()
	wantMessages(t, p.cb, "Bake")
}

// Messages other chats sent before the turn failed go before the new one that
// gets the chat going again.
func TestMessagesFromChatsKeepTheirOrder(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate, p.b.turnErr = make(chan struct{}), errors.New("the model is overloaded")
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Bake"}, SendIdle))
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "First the rye.")
	testcheck.NoErr(t, err)
	p.b.release()
	idle(t, p.cb)
	wantMessages(t, p.cb, "Bake")
	p.b.mu.Lock()
	p.b.gate, p.b.turnErr = nil, nil
	p.b.mu.Unlock()
	sent, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "Then the oats.")
	testcheck.NoErr(t, err)
	if sent {
		t.Error("the new one went at once")
	}
	eventually(t, p.cb, func() bool { return !p.cb.busyLocked() && len(p.cb.queue) == 0 })
	wantMessages(t, p.cb, "Bake", "First the rye.", "Then the oats.")
}

// A schedule's turn leaves the user's stop standing, as it does the queue.
func TestAScheduleLeavesTheUsersStop(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Bake"}, SendIdle))
	_, err := p.svc.Stop(t.Context(), p.cb.id, false)
	testcheck.NoErr(t, err)
	idle(t, p.cb)
	p.b.mu.Lock()
	p.b.gate = nil
	p.b.mu.Unlock()
	ended, err := p.svc.PromptScheduled(t.Context(), p.cb.id, "Water the garden", "Water it.", time.Now())
	testcheck.NoErr(t, err)
	<-ended
	idle(t, p.cb)
	if _, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "Go on."); !errors.Is(err, ErrChatStopped) {
		t.Errorf("after the schedule's turn: %v", err)
	}
}

// A chat an agent archived with its turn stopped takes messages once it is
// brought back.
func TestAMessageFromAChatGoesIntoOneBroughtBack(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Bake"}, SendIdle))
	testcheck.NoErr(t, p.svc.ArchiveBy(p.cb.id, tidy(true)))
	p.b.mu.Lock()
	p.b.gate = nil
	p.b.mu.Unlock()
	testcheck.NoErr(t, p.svc.BringBack(p.cb.id))
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "Go on.")
	testcheck.NoErr(t, err)
	eventually(t, p.cb, func() bool { return !p.cb.busyLocked() && len(p.cb.queue) == 0 })
	if got := messagesOf(p.cb); len(got) == 0 || got[len(got)-1] != "Go on." {
		t.Errorf("it had %q", got)
	}
}
