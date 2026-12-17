package assistant

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// orderedChats are the fake chats, noting the order of Turn off's
// steps: hiding the chat, stopping its turn and letting it sleep.
type orderedChats struct {
	*fakeChats
	mu    sync.Mutex
	steps []string
}

func (o *orderedChats) note(step string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.steps = append(o.steps, step)
}

func (o *orderedChats) Show(on bool) {
	if !on {
		o.note("hide")
	}
	o.fakeChats.Show(on)
}

func (o *orderedChats) Stop(ctx context.Context, chatID string, takeBack bool) (*model.Message, error) {
	o.note("stop")
	return o.fakeChats.Stop(ctx, chatID, takeBack)
}

func (o *orderedChats) ArchiveSides(ctx context.Context, chatID string) error {
	o.note("archive sides")
	return o.fakeChats.ArchiveSides(ctx, chatID)
}

func (o *orderedChats) Sleep(chatID string) error {
	o.note("sleep")
	return o.fakeChats.Sleep(chatID)
}

// Turn off hides the chat before it stops the turn and lets it sleep:
// the clients hear of nothing they do (rule 7 of ADR 0168), not even
// the stopped turn's notice, which a stop before the hide let through.
// Its side chats are archived before the sleep, which would throw them
// away.
func TestTurnOffHidesTheChatFirst(t *testing.T) {
	r := newRig(t)
	r.on(t, "First words.")
	r.s.Close()
	chats := &orderedChats{fakeChats: r.chats}
	s, err := New(Deps{Dir: r.dir, DataPath: "/data", Chats: chats, Git: r.git, Now: r.clock.now,
		Zone: func() *time.Location { return zone }, Publish: func(model.Event) {}})
	if err != nil {
		t.Fatal(err)
	}
	s.UseSlots(r.slots)
	t.Cleanup(s.Close)
	s.Follow(model.Event{ChatID: "chat-a1", Status: &model.Status{Busy: true}})
	if a, err := s.Set(t.Context(), false, "", ""); err != nil || a.On {
		t.Fatalf("off: %+v, %v", a, err)
	}
	if want := []string{"hide", "stop", "archive sides", "sleep"}; !slices.Equal(chats.steps, want) {
		t.Errorf("Turn off's steps %q, want %q", chats.steps, want)
	}
}
