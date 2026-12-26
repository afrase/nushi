package chats

import (
	"errors"
	"slices"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// wishing is a chat in a turn, whose agent has asked to archive it.
func wishing(t *testing.T, stop bool) (*Service, *fakeAgent, *chat, *fakeTerminals) {
	t.Helper()
	svc, agent, c, _, _ := newCopyingChat(t)
	terms := &fakeTerminals{}
	svc.UseTerminals(terms)
	turn(t, svc, c, "Bake")
	agent.mu.Lock()
	agent.gate = make(chan struct{})
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Tidy up, then archive this chat"}, SendIdle))
	testcheck.NoErr(t, svc.ArchiveAtTurnEnd(c.id, stop))
	if isArchived(c) {
		t.Fatal("archived in the middle of its turn")
	}
	return svc, agent, c, terms
}

const selfArchived = "Archived by its agent as the turn ended."

// The chat goes once its turn has ended as done, and says why it went.
func TestAChatArchivesItself(t *testing.T) {
	for _, stop := range []bool{false, true} {
		_, agent, c, _ := wishing(t, stop)
		agent.release()
		eventually(t, c, func() bool { return c.record.Archived && c.agent == nil && !c.stopping })
		testcheck.Wait(t, "its line", func() bool { return slices.Equal(agentNotices(c), []string{selfArchived}) })
		if stop {
			continue
		}
		c.mu.Lock()
		if !c.record.Updated.Before(c.record.ArchivedAt) {
			t.Error("it was archived before its turn had ended")
		}
		c.mu.Unlock()
	}
}

// Anything but a turn that ends as done keeps the chat open, silently.
func TestAChatsWishToBeArchivedIsDropped(t *testing.T) {
	for name, drop := range map[string]func(t *testing.T, svc *Service, agent *fakeAgent, c *chat){
		"the turn failed": func(_ *testing.T, _ *Service, agent *fakeAgent, _ *chat) {
			agent.mu.Lock()
			agent.turnErr = errors.New("the oven is off")
			agent.mu.Unlock()
			agent.release()
		},
		"the user stopped it": func(t *testing.T, svc *Service, _ *fakeAgent, c *chat) {
			t.Helper()
			_, err := svc.Stop(t.Context(), c.id, false)
			testcheck.NoErr(t, err)
		},
		"the user wrote": func(t *testing.T, svc *Service, agent *fakeAgent, c *chat) {
			t.Helper()
			testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Wait"}, SendQueue))
			agent.release()
			promptOf(t, agent, 3)
			agent.release()
		},
		"the user steered it": func(t *testing.T, svc *Service, agent *fakeAgent, c *chat) {
			t.Helper()
			c.mu.Lock()
			agent.steerable, c.steer = true, true
			c.mu.Unlock()
			testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Wait"}, SendQueue))
			ranTool(c, "t1")
			eventually(t, c, func() bool { return len(c.queue) == 0 && !c.steering })
			agent.release()
		},
	} {
		for _, stop := range []bool{false, true} {
			t.Run(name+map[bool]string{true: ", with stop"}[stop], func(t *testing.T) {
				svc, agent, c, _ := wishing(t, stop)
				drop(t, svc, agent, c)
				idle(t, c)
				svc.Close() // what it began in the background has ended
				if isArchived(c) || len(agentNotices(c)) > 0 {
					t.Errorf("archived %v, it says %q", isArchived(c), agentNotices(c))
				}
			})
		}
	}
}

// A turn that a limit or a refusal cut off isn't finished, so the chat stays
// open, though such a turn doesn't count as failed.
func TestATurnCutOffArchivesNothing(t *testing.T) {
	for _, reason := range []acp.StopReason{acp.StopReasonMaxTokens, acp.StopReasonMaxTurnRequests, acp.StopReasonRefusal} {
		svc, agent, c, _ := wishing(t, false)
		agent.mu.Lock()
		agent.turnStop = reason
		agent.mu.Unlock()
		agent.release()
		idle(t, c)
		svc.Close() // what it began in the background has ended
		if isArchived(c) || len(agentNotices(c)) > 0 {
			t.Errorf("%s: archived %v, it says %q", reason, isArchived(c), agentNotices(c))
		}
	}
	svc, a, c, _ := insideChat(t)
	a.bake(t, svc, c)
	a.ends <- nil
	idle(t, c)
	a.tell(model.TurnStarted{Shown: true})
	testcheck.NoErr(t, svc.ArchiveAtTurnEnd(c.id, false))
	a.tell(model.TurnEnded{Went: &model.TurnWent{End: model.TurnDone, Notice: model.NoticeMaxTokens}})
	svc.Close()
	if isArchived(c) {
		t.Error("a turn of the agent's own: archived")
	}
}

// The agent can take its wish back while its turn runs.
func TestAChatsWishToBeArchivedIsTakenBack(t *testing.T) {
	svc, agent, c, _ := wishing(t, true)
	testcheck.NoErr(t, svc.BringBack(c.id))
	wantHeld(t, svc.BringBack(c.id), "it is open already")
	agent.release()
	idle(t, c)
	svc.Close() // what it began in the background has ended
	if isArchived(c) || len(agentNotices(c)) > 0 {
		t.Errorf("archived %v, it says %q", isArchived(c), agentNotices(c))
	}
}

// What came to run or wait since the call holds the chat, which says so.
// Asked to stop it, the archive ends it.
func TestAChatsWishToBeArchivedIsHeld(t *testing.T) {
	for _, tc := range []struct {
		name, why string
		since     func(t *testing.T, svc *Service, c *chat, terms *fakeTerminals)
	}{
		{"background work", "it runs in background: npm test", func(_ *testing.T, _ *Service, c *chat, _ *fakeTerminals) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.items = append(c.items, npmTest())
		}},
		{"a program in its terminal", "its terminal runs vim", func(_ *testing.T, _ *Service, c *chat, terms *fakeTerminals) {
			terms.mu.Lock()
			defer terms.mu.Unlock()
			terms.runs = map[string]string{c.id: "vim"}
		}},
		{"another chat's message", "a message from “Shop tidy” waits in it", func(t *testing.T, svc *Service, c *chat, _ *fakeTerminals) {
			t.Helper()
			_, err := svc.PromptFrom(t.Context(), c.id, model.ChatRun{From: model.FromChat{ID: "tidy", Title: "Shop tidy"}, Hop: 1, Budget: &model.ChatBudget{}}, "Count the loaves")
			testcheck.NoErr(t, err)
		}},
	} {
		for _, stop := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{true: ", with stop"}[stop], func(t *testing.T) {
				svc, agent, c, terms := wishing(t, stop)
				tc.since(t, svc, c, terms)
				agent.release()
				want := "Not archived: " + tc.why + "."
				if stop {
					want = selfArchived
				}
				testcheck.Wait(t, "its line", func() bool { return slices.Equal(agentNotices(c), []string{want}) })
				if isArchived(c) != stop {
					t.Errorf("archived %v", isArchived(c))
				}
				agent.mu.Lock()
				n := len(agent.prompts)
				agent.mu.Unlock()
				if stop && n != 2 {
					t.Errorf("%d turns ran", n)
				}
			})
		}
	}
}

// A side chat's turn begun since the call holds it too: the archive would
// cut it short.
func TestAChatsWishIsHeldByItsSideChat(t *testing.T) {
	svc, agent, c, _, _ := newCopyingChat(t)
	turn(t, svc, c, "Bake")
	side, err := svc.Fork(t.Context(), c.id)
	testcheck.NoErr(t, err)
	c.mu.Lock()
	c.started = c.svc.begun // the chat's turn, ended by hand below, so the gate holds the side chat's alone
	c.mu.Unlock()
	testcheck.NoErr(t, svc.ArchiveAtTurnEnd(c.id, false))
	agent.mu.Lock()
	agent.gate = make(chan struct{})
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), side, model.Message{Text: "Why four?"}, SendIdle))
	c.mu.Lock()
	c.started = c.record.ArchivedAt // zero
	c.wishedLocked(model.TurnDone)
	c.mu.Unlock()
	if got := agentNotices(c); !slices.Equal(got, []string{"Not archived: its side chat is working."}) {
		t.Errorf("it says %q", got)
	}
	agent.release()
}

// What waits as the agent asks is said at once, and what can't be told when
// it ends is refused.
func TestArchiveAtTurnEndRefuses(t *testing.T) {
	const untold = "it can't be told when this turn ends"
	svc, _, c, _ := plainOwnTurnChat(t)
	wantHeld(t, svc.ArchiveAtTurnEnd(c.id, true), untold)
	send(c, toolCall("t9", "in_progress"))
	if !ownTurnOf(c) {
		t.Fatal("no own turn runs")
	}
	wantHeld(t, svc.ArchiveAtTurnEnd(c.id, true), untold)

	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Bake"}, SendIdle))
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "And the rolls"}, SendQueue))
	wantHeld(t, p.svc.ArchiveAtTurnEnd(p.cb.id, false), "a message of the user's waits in it")
	testcheck.NoErr(t, p.svc.ArchiveAtTurnEnd(p.cb.id, true))
	p.b.release()
	eventually(t, p.cb, func() bool { return p.cb.record.Archived && p.cb.agent == nil && !p.cb.stopping })
	if q := p.cb.queueCopy(); len(q) != 1 {
		t.Errorf("the user's message is gone: %+v", q)
	}
}

// A turn the agent runs by itself carries the wish as well, where it says how
// that turn ended.
func TestAnOwnTurnArchivesItsChat(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	a.bake(t, svc, c)
	a.ends <- nil
	idle(t, c)
	a.tell(model.TurnStarted{Shown: true})
	testcheck.NoErr(t, svc.ArchiveAtTurnEnd(c.id, false))
	a.tell(model.TurnEnded{Went: &model.TurnWent{End: model.TurnDone}})
	eventually(t, c, func() bool { return c.record.Archived && c.agent == nil })
	testcheck.Wait(t, "its line", func() bool { return slices.Contains(agentNotices(c), selfArchived) })
}

// The user writing while the terminals are looked at keeps the chat: the
// wish is asked for again in the hold that archives it.
func TestAMessageAsTheWishIsCarriedOut(t *testing.T) {
	svc, agent, c, terms := wishing(t, false)
	asked := false
	terms.during = func() {
		if !asked { // in the background, one call
			asked = true
			if err := svc.Prompt(t.Context(), c.id, model.Message{Text: "Wait"}, SendIdle); err != nil {
				t.Error(err)
			}
		}
	}
	agent.release()
	promptOf(t, agent, 3)
	agent.release()
	idle(t, c)
	svc.Close()
	if isArchived(c) || len(agentNotices(c)) > 0 {
		t.Errorf("archived %v, it says %q", isArchived(c), agentNotices(c))
	}
}

// A background task that ended in the turn may still get the agent's answer, in
// a turn of its own. The chat goes once that has ended, or none came in time.
func TestAChatArchivesItselfAfterTheAnswerToATask(t *testing.T) {
	for name, rest := range map[string]func(c *chat, q *quiets, release func()){
		"none came": func(c *chat, q *quiets, release func()) {
			release()
			idle(t, c)
			if isArchived(c) || len(agentNotices(c)) > 0 {
				t.Errorf("before: archived %v, it says %q", isArchived(c), agentNotices(c))
			}
			q.pass()
		},
		"it came": func(c *chat, _ *quiets, release func()) {
			release()
			idle(t, c)
			send(c, chunk("m-own", "The command finished: all green."))
			if !ownTurnOf(c) || isArchived(c) {
				t.Errorf("own turn %v, archived %v", ownTurnOf(c), isArchived(c))
			}
			feed(c, []acp.SessionNotification{ownUsage(t)})
		},
		"none came while the turn ran": func(c *chat, q *quiets, release func()) {
			q.pass()
			if isArchived(c) {
				t.Error("archived in the middle of its turn")
			}
			release()
		},
	} {
		t.Run(name, func(t *testing.T) {
			agent := &fakeAgent{pid: agentPid, gate: make(chan struct{})}
			svc, c, q := answerChatOf(t, agent)
			testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Test it, then archive this chat"}, SendIdle))
			feed(c, []acp.SessionNotification{taskUpdate(taskCompleted[0]), taskUpdate(taskCompleted[1])})
			testcheck.NoErr(t, svc.ArchiveAtTurnEnd(c.id, false))
			rest(c, q, agent.release)
			eventually(t, c, func() bool { return c.record.Archived && c.agent == nil && !c.stopping })
			testcheck.Wait(t, "its line", func() bool { return slices.Equal(agentNotices(c), []string{selfArchived}) })
		})
	}
}

// A chat that asked to hear of the turn is told that it is done, though the
// chat it ran in went with it.
func TestAChatThatArchivesItselfTellsWhoWaits(t *testing.T) {
	for _, stop := range []bool{false, true} {
		p := newChatPair(t, Options{})
		p.b.gate = make(chan struct{})
		_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Tidy up, then archive this chat")
		testcheck.NoErr(t, err)
		testcheck.NoErr(t, p.svc.ArchiveAtTurnEnd(p.cb.id, stop))
		p.b.release()
		want := []model.FromChat{{ID: p.cb.id, Title: "Price labels", Ended: model.ChatEndedDone}}
		eventually(t, p.ca, func() bool { return slices.Equal(endedLabels(p.ca), want) })
		eventually(t, p.cb, func() bool { return p.cb.record.Archived && p.cb.agent == nil })
	}
}
