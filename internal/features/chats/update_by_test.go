package chats

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// stopNoticesOf are the texts of the chat's notices of a stopped turn.
func stopNoticesOf(c *chat) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, it := range c.items {
		if it.Status == model.NoticeCancelled {
			out = append(out, it.Text)
		}
	}
	return out
}

// An agent stops another chat's turn: the turn's notice says whose agent did
// it, and the queue is held. A chat with no turn, or one stopping already, is
// left alone. The next turn's stop is the user's own again.
func TestAnAgentStopsATurn(t *testing.T) {
	p := newChatPair(t, Options{})
	by := tidy(false).From
	wantHeld(t, p.svc.StopBy(t.Context(), p.cb.id, by), "no turn runs there")
	p.b.gate = make(chan struct{})
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Bake"}, SendIdle))
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "And the rolls"}, SendQueue))
	testcheck.NoErr(t, p.svc.StopBy(t.Context(), p.cb.id, by))
	idle(t, p.cb)
	if got := stopNoticesOf(p.cb); !slices.Equal(got, []string{"Stopped by “Shop tidy”."}) {
		t.Errorf("it says %q", got)
	}
	if q := p.cb.queueCopy(); len(q) != 1 {
		t.Errorf("queue %+v", q)
	}
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Go on"}, SendIdle))
	_, err := p.svc.Stop(t.Context(), p.cb.id, false)
	testcheck.NoErr(t, err)
	idle(t, p.cb)
	if got := stopNoticesOf(p.cb); !slices.Equal(got, []string{"Stopped by “Shop tidy”.", "Stopped"}) {
		t.Errorf("then it says %q", got)
	}
	p.cb.mu.Lock()
	p.cb.beginOpLocked(opMove)
	p.cb.mu.Unlock()
	wantHeld(t, p.svc.StopBy(t.Context(), p.cb.id, by), "it is still moving; try again in a moment")
	p.cb.mu.Lock()
	p.cb.endOpLocked()
	p.cb.mu.Unlock()
}

// Work in the background isn't the turn's, so a stop leaves it, and says what it is.
func TestAnAgentsStopNamesWhatElseRuns(t *testing.T) {
	p := newChatPair(t, Options{})
	p.cb.mu.Lock()
	p.cb.items = append(p.cb.items, npmTest())
	p.cb.mu.Unlock()
	wantHeld(t, p.svc.StopBy(t.Context(), p.cb.id, tidy(true).From), "no turn runs there, but it runs in background: npm test")
}

// An agent that doesn't heed the stop is said to work on.
func TestAnAgentsStopIsNotHeeded(t *testing.T) {
	p := newChatPair(t, Options{Timing: Timing{StopGrace: time.Millisecond}})
	p.b.gate, p.b.ignoreCancel = make(chan struct{}), true
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Bake"}, SendIdle))
	wantHeld(t, p.svc.StopBy(t.Context(), p.cb.id, tidy(false).From), "it was told to stop, and its agent still works")
	wantHeld(t, p.svc.StopBy(t.Context(), p.cb.id, tidy(false).From), "it is stopping already")
	p.b.release()
	idle(t, p.cb)
}

// A turn of the agent's own has no notice of its stop, so the stop writes one.
func TestAnAgentStopsAnAgentsOwnTurn(t *testing.T) {
	p := newChatPair(t, Options{})
	turn(t, p.svc, p.cb, "Bake")
	p.cb.mu.Lock()
	p.cb.beginOwnTurnLocked()
	p.cb.mu.Unlock()
	testcheck.NoErr(t, p.svc.StopBy(t.Context(), p.cb.id, tidy(false).From))
	p.cb.mu.Lock()
	own := p.cb.ownTurn
	p.cb.mu.Unlock()
	if got := stopNoticesOf(p.cb); own || !slices.Equal(got, []string{"Stopped by “Shop tidy”."}) {
		t.Errorf("own turn %v, it says %q", own, got)
	}
}

// A chat that waits to hear of a turn another chat's agent stops is told that
// it failed. The one that stopped it, and anyone after the user's stop, isn't.
func TestAnAgentsStopTellsWhoWaits(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop func(p chatPair) error
		told bool
	}{
		{"another chat's agent", func(p chatPair) error { return p.svc.StopBy(t.Context(), p.cb.id, tidy(false).From) }, true},
		{"its own", func(p chatPair) error {
			return p.svc.StopBy(t.Context(), p.cb.id, model.FromChat{ID: p.ca.id, Title: "Checkout rework"})
		}, false},
		{"the user", func(p chatPair) error { _, err := p.svc.Stop(t.Context(), p.cb.id, false); return err }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newChatPair(t, Options{})
			p.b.gate = make(chan struct{})
			_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list.")
			testcheck.NoErr(t, err)
			testcheck.NoErr(t, tc.stop(p))
			eventually(t, p.cb, func() bool {
				return !p.cb.busyLocked() && p.cb.telling == 0 && len(p.cb.ended) == 0 && p.cb.endedBy == ""
			})
			p.ca.mu.Lock()
			defer p.ca.mu.Unlock()
			if labels := endedLabels(p.ca); (len(labels) == 1 && labels[0].Ended == model.ChatEndedFailed) != tc.told || !tc.told && len(labels) > 0 {
				t.Errorf("told %+v", labels)
			}
		})
	}
}

// A chat pinned for an agent goes under those pinned already. One pinned keeps
// its place, and the others keep theirs when one is unpinned.
func TestPinOne(t *testing.T) {
	store := &memSessions{stored: []model.ChatRecord{{ID: "a", Agent: "claude", Pin: 1}, {ID: "b", Agent: "claude", Pin: 2}, {ID: "c", Agent: "claude"},
		{ID: "d", Agent: "claude", Archived: true}}}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: (&fakeAgent{}).launch}}, Options{Sessions: store})
	testcheck.NoErr(t, svc.PinOne("a", true))
	testcheck.NoErr(t, svc.PinOne("c", false))
	if len(store.saved) > 0 {
		t.Errorf("saved %+v", store.saved)
	}
	testcheck.NoErr(t, svc.PinOne("c", true))
	testcheck.NoErr(t, svc.PinOne("a", false))
	if s := store.saved; len(s) != 2 || s[0].ID != "c" || s[0].Pin != 3 || s[1].ID != "a" || s[1].Pin != 0 {
		t.Errorf("saved %+v", s)
	}
	wantHeld(t, svc.PinOne("d", true), "it is archived already")
}

// An agent puts a chat on a model and an effort by the names chat_new takes,
// waking it. They are the chat's own picks: what new chats start on stays.
func TestPickFor(t *testing.T) {
	modes := &memModes{"oven/model": "wheat", "oven/heat": "high"}
	was := maps.Clone(*modes)
	o := newOven(t, modes, model.HarnessInfo{}, Timing{})
	made, err := o.start(t, model.ChatStart{})
	testcheck.NoErr(t, err)
	c := o.svc.opened(made.ID)
	turn(t, o.svc, c, "Bake.")
	testcheck.NoErr(t, o.svc.Sleep(c.id))
	for _, tc := range []struct {
		model, effort string
		was           model.ChatPicks
		on, heat      string
	}{
		{"Rye 3", "", model.ChatPicks{Model: "wheat", Effort: "high"}, "rye", "low"}, // the model brought its own effort
		{"", "full heat", model.ChatPicks{Effort: "low"}, "rye", "max"},
		{"south/spelt", "", model.ChatPicks{Model: "rye", Effort: "max"}, "south\x1fspelt", ""},
		{"wheat", "high", model.ChatPicks{Model: "south/spelt"}, "wheat", "high"},
	} {
		got, err := o.svc.PickFor(t.Context(), c.id, tc.model, tc.effort)
		testcheck.NoErr(t, err)
		c.mu.Lock()
		on, heat, picks := c.currentLocked("model"), c.currentLocked("heat"), maps.Clone(c.record.Picks)
		c.mu.Unlock()
		if got != tc.was || on != tc.on || heat != tc.heat || picks["model"] != tc.on {
			t.Errorf("%q %q: was %+v, on %q at %q, picks %v", tc.model, tc.effort, got, on, heat, picks)
		}
	}
	// The model stays changed when its effort is refused.
	got, err := o.svc.PickFor(t.Context(), c.id, "rye", "high")
	if p, ok := errors.AsType[*model.PickError](err); !ok || !p.Effort || p.Model != "rye" || got != (model.ChatPicks{Model: "wheat", Effort: "high"}) {
		t.Errorf("was %+v, %v", got, err)
	}
	if !maps.Equal(*modes, was) {
		t.Errorf("remembered %v, was %v", *modes, was)
	}
}

// An agent that changes nothing in a turn has the pick wait for the turn's end,
// as the user's does, and it is still the chat's alone. The value the chat is
// on takes it back, and the user's own press makes it theirs.
func TestPickForWaitsForTheTurn(t *testing.T) {
	modes := &memModes{}
	svc, agent, c := busyChat(t, modes)
	got, err := svc.PickFor(t.Context(), c.id, "", "high")
	if err != nil || got != (model.ChatPicks{Effort: "low", Later: true}) || pendingOf(c, "effort") != "high" {
		t.Errorf("was %+v, %v; %q waits", got, err, pendingOf(c, "effort"))
	}
	got, err = svc.PickFor(t.Context(), c.id, "", "low")
	if err != nil || got != (model.ChatPicks{Effort: "low"}) || pendingOf(c, "effort") != "" {
		t.Errorf("taken back: was %+v, %v; %q waits", got, err, pendingOf(c, "effort"))
	}
	_, err = svc.PickFor(t.Context(), c.id, "", "high")
	testcheck.NoErr(t, err)
	agent.release()
	eventually(t, c, func() bool { return len(c.pending) == 0 && !c.busyLocked() })
	if now, pick := effortOf(c); now != "high" || pick != "high" || (*modes)["claude/effort"] != "" {
		t.Errorf("on %q, picked %q, remembered %v", now, pick, *modes)
	}

	modes = &memModes{}
	svc, agent, c = busyChat(t, modes)
	_, err = svc.PickFor(t.Context(), c.id, "", "high")
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "effort", "high"))
	agent.release()
	eventually(t, c, func() bool { return len(c.pending) == 0 && !c.busyLocked() })
	if (*modes)["claude/effort"] != "high" {
		t.Errorf("the user's press isn't remembered: %v", *modes)
	}
}

// A value the agent doesn't offer is refused in a turn as well, and a chat whose
// agent can't start holds.
func TestPickForAChatThatCant(t *testing.T) {
	svc, agent, c := busyChat(t, &memModes{})
	_, err := svc.PickFor(t.Context(), c.id, "barley", "")
	if p, ok := errors.AsType[*model.PickError](err); !ok || p.Why != model.PickNotOffered {
		t.Errorf("a model it doesn't offer: %v", err)
	}
	agent.release()
	idle(t, c)
	testcheck.NoErr(t, svc.Sleep(c.id))
	agent.mu.Lock()
	agent.launchErr = errors.New("no flour")
	agent.mu.Unlock()
	_, err = svc.PickFor(t.Context(), c.id, "spelt", "")
	wantHeld(t, err, "its agent couldn't start")
}
