package chats

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/transcripts"
)

// fakeTerminals run the programs a test says, by chat.
type fakeTerminals struct {
	mu   sync.Mutex
	runs map[string]string
	// during, when set, runs as Running is asked.
	during func()
}

func (*fakeTerminals) Within(string) bool { return false }
func (*fakeTerminals) CloseChat(string)   {}
func (f *fakeTerminals) Running() []model.Hold {
	if f.during != nil {
		f.during()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []model.Hold
	for id, program := range f.runs {
		out = append(out, model.Hold{ChatID: id, Why: "running " + program, Terminal: true})
	}
	return out
}

// tidy is the chat whose agent asks, with stop or not.
func tidy(stop bool) model.ByAgent {
	return model.ByAgent{From: model.FromChat{ID: "tidy", Title: "Shop tidy"}, Stop: stop}
}

// wantHeld checks that err is a held chat's, in these words.
func wantHeld(t *testing.T, err error, why string) {
	t.Helper()
	if h, ok := errors.AsType[*model.ChatHeldError](err); !ok || h.Why != why {
		t.Errorf("held by %v, want %q", err, why)
	}
}

func isArchived(c *chat) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.record.Archived
}

// agentNotices are what Nushi told of agents' doings in the chat.
func agentNotices(c *chat) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.itemsBackLocked() // an archived chat lets go of them
	var out []string
	for _, it := range c.items {
		if it.Status == model.NoticeAgent {
			out = append(out, it.Text)
		}
	}
	return out
}

// npmTest is a call whose background command runs.
func npmTest() model.Item {
	return model.Item{ID: "toolu_sh", Kind: model.ToolCall, Status: "completed", Title: "npm test",
		BackgroundCommand: &model.BackgroundCommand{ID: "sh1", State: model.RunRunning}}
}

// What runs or waits in a chat holds it from an agent's archive, which says
// what it is and changes nothing. With stop it is ended and the chat goes.
func TestAnAgentsArchiveLeavesABusyChat(t *testing.T) {
	queued := func(c *chat, r *promptRun) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.held = true
		if r != nil {
			c.queueRunLocked(model.Message{ID: "m1", Text: "Count the loaves"}, r)
			return
		}
		c.queue = []model.Message{{ID: "m1", Text: "Count the loaves"}}
	}
	for _, tc := range []struct {
		name, why string
		set       func(t *testing.T, p chatPair, terms *fakeTerminals)
	}{
		{"a turn", "it is working", func(t *testing.T, p chatPair, _ *fakeTerminals) {
			t.Helper()
			p.b.gate = make(chan struct{})
			testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Bake"}, SendIdle))
		}},
		{"a question", "it waits for the user", func(_ *testing.T, p chatPair, _ *fakeTerminals) {
			p.cb.mu.Lock()
			defer p.cb.mu.Unlock()
			p.cb.waiting["perm"] = make(chan string, 1)
		}},
		{"background work", "it runs in background: npm test", func(_ *testing.T, p chatPair, _ *fakeTerminals) {
			p.cb.mu.Lock()
			defer p.cb.mu.Unlock()
			p.cb.items = append(p.cb.items, npmTest())
		}},
		{"a message of the user's", "a message of the user's waits in it", func(_ *testing.T, p chatPair, _ *fakeTerminals) {
			queued(p.cb, &promptRun{from: &model.ChatRun{From: model.FromChat{ID: "x", Title: "Shop tidy"}}})
			p.cb.mu.Lock()
			defer p.cb.mu.Unlock()
			p.cb.queue = append(p.cb.queue, model.Message{ID: "m2", Text: "And the rolls"})
		}},
		{"a message of a chat", "a message from “Garden beds” waits in it", func(_ *testing.T, p chatPair, _ *fakeTerminals) {
			queued(p.cb, &promptRun{from: &model.ChatRun{From: model.FromChat{ID: "x", Title: "Garden beds"}}})
		}},
		{"a schedule's", "a message of the schedule “Evening count” waits in it", func(_ *testing.T, p chatPair, _ *fakeTerminals) {
			queued(p.cb, &promptRun{name: "Evening count", end: make(chan model.ScheduledEnd, 1)})
		}},
		{"a side chat's turn", "its side chat is working", func(t *testing.T, p chatPair, _ *fakeTerminals) {
			t.Helper()
			turn(t, p.svc, p.cb, "Bake")
			side, err := p.svc.Fork(t.Context(), p.cb.id)
			testcheck.NoErr(t, err)
			p.b.gate = make(chan struct{})
			testcheck.NoErr(t, p.svc.Prompt(t.Context(), side, model.Message{Text: "Why four?"}, SendIdle))
		}},
		{"its terminal", "its terminal runs vim", func(_ *testing.T, p chatPair, terms *fakeTerminals) {
			terms.runs = map[string]string{p.cb.id: "vim", p.ca.id: "less"}
		}},
		{"a chat it waits for", "it waits to hear from “Checkout rework”", func(t *testing.T, p chatPair, _ *fakeTerminals) {
			t.Helper()
			p.a.gate = make(chan struct{})
			run := model.ChatRun{From: model.FromChat{ID: p.cb.id, Title: "Price labels"}, Hop: 1, Budget: &model.ChatBudget{}, Notify: true}
			_, err := p.svc.PromptFrom(t.Context(), p.ca.id, run, "Update the seed list.")
			testcheck.NoErr(t, err)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newChatPair(t, Options{Timing: Timing{StopGrace: 5 * time.Second}})
			terms := &fakeTerminals{}
			p.svc.UseTerminals(terms)
			tc.set(t, p, terms)
			wantHeld(t, p.svc.ArchiveBy(p.cb.id, tidy(false)), tc.why)
			if isArchived(p.cb) || len(agentNotices(p.cb)) > 0 {
				t.Error("the chat changed")
			}
			testcheck.NoErr(t, p.svc.ArchiveBy(p.cb.id, tidy(true)))
			if got := agentNotices(p.cb); !isArchived(p.cb) || !slices.Equal(got, []string{"Archived by “Shop tidy”."}) {
				t.Errorf("archived %v, it says %q", isArchived(p.cb), got)
			}
			p.cb.mu.Lock()
			defer p.cb.mu.Unlock()
			if p.cb.agent != nil || p.cb.stopping || p.cb.endedBy != "" {
				t.Errorf("left with agent %v, stopping %v, ended by %q", p.cb.agent, p.cb.stopping, p.cb.endedBy)
			}
		})
	}
}

// A quiet chat goes at once, and is told apart from one that is archived or
// open already. A step on its session holds it whatever is asked.
func TestAnAgentArchivesAQuietChat(t *testing.T) {
	p := newChatPair(t, Options{})
	turn(t, p.svc, p.cb, "Bake")
	p.cb.mu.Lock()
	p.cb.beginOpLocked(opReopen)
	p.cb.mu.Unlock()
	wantHeld(t, p.svc.ArchiveBy(p.cb.id, tidy(true)), "it is still reopening; try again in a moment")
	p.cb.mu.Lock()
	p.cb.endOpLocked()
	p.cb.mu.Unlock()
	wantHeld(t, p.svc.BringBack(p.cb.id), "it is open already")
	testcheck.NoErr(t, p.svc.ArchiveBy(p.cb.id, tidy(false)))
	wantHeld(t, p.svc.ArchiveBy(p.cb.id, tidy(true)), "it is archived already")
	testcheck.NoErr(t, p.svc.BringBack(p.cb.id))
	eventually(t, p.cb, func() bool { return p.cb.agent != nil && !p.cb.record.Archived }) // no copy: it reopens
}

// A git step on the chat's folder, such as a branch switch, holds it no more than
// it holds the user's own Archive.
func TestAGitStepHoldsNoArchive(t *testing.T) {
	p := newChatPair(t, Options{})
	release, err := holdFolder(switching, mustBeQuiet("it works"), p.ca, p.cb)
	testcheck.NoErr(t, err)
	defer release()
	testcheck.NoErr(t, p.svc.Archive(p.ca.id, true))
	testcheck.NoErr(t, p.svc.ArchiveBy(p.cb.id, tidy(false)))
}

// A message sent as an agent archives the chat is never cut off: either it
// holds the chat, or it is refused by an archived one.
func TestAMessageAndAnAgentsArchiveAtOnce(t *testing.T) {
	p := newChatPair(t, Options{})
	for range 30 {
		p.b.mu.Lock()
		p.b.gate = make(chan struct{})
		p.b.mu.Unlock()
		var wg sync.WaitGroup
		var sent, archived error
		wg.Go(func() { sent = p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Bake"}, SendIdle) })
		wg.Go(func() { archived = p.svc.ArchiveBy(p.cb.id, tidy(false)) })
		wg.Wait()
		if (sent == nil) == (archived == nil) {
			t.Fatalf("sent %v, archived %v", sent, archived)
		}
		if sent == nil {
			p.b.release()
			idle(t, p.cb)
			continue
		}
		testcheck.NoErr(t, p.svc.Archive(p.cb.id, false))
		eventually(t, p.cb, func() bool { return p.cb.agent != nil && !p.cb.busyLocked() })
	}
}

// Chats an agent brings back come back asleep, so several start no agents.
// The next message wakes one, with what was said there.
func TestChatsBroughtBackSleep(t *testing.T) {
	svc, agent, c, store, _ := newCopyingChat(t)
	chats := []*chat{c, startChat(t, svc, t.TempDir()), startChat(t, svc, t.TempDir())}
	for i, c := range chats {
		turn(t, svc, c, "loaf "+strconv.Itoa(i))
		testcheck.NoErr(t, svc.ArchiveBy(c.id, tidy(false)))
	}
	launched, _, _ := agent.count()
	for _, c := range chats {
		testcheck.NoErr(t, svc.BringBack(c.id))
		c.mu.Lock()
		if !c.asleep || c.agent != nil || c.busyLocked() || c.record.Archived || !c.record.ArchivedAt.IsZero() {
			t.Errorf("back, it is asleep %v, archived %v", c.asleep, c.record.Archived)
		}
		c.mu.Unlock()
	}
	if now, _, _ := agent.count(); now != launched {
		t.Errorf("%d agents started", now-launched)
	}
	turn(t, svc, c, "again")
	if got := strings.Join(texts(c), " "); !strings.Contains(got, "user:loaf 0") || !strings.Contains(got, "user:again") {
		t.Errorf("it shows %q", got)
	}
	testcheck.NoErr(t, svc.ArchiveBy(c.id, tidy(false)))
	if got := copied(t, store, c.id); !strings.Contains(got, "user:loaf 0") {
		t.Errorf("its copy has %q", got)
	}
	svc.Close()
	next := restartedFromSaved(t, agent, svc, c.id, svc.copies.(*transcripts.Store))
	testcheck.NoErr(t, next.BringBack(c.id))
	if back := next.opened(c.id); !back.asleep {
		t.Error("brought back after a restart, it isn't asleep")
	}
}

// One of an agent in the daemon has no process to spare, and reopens.
func TestAChatInTheDaemonBroughtBackReopens(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	a.bake(t, svc, c)
	a.ends <- nil
	idle(t, c)
	testcheck.NoErr(t, svc.ArchiveBy(c.id, tidy(false)))
	testcheck.NoErr(t, svc.BringBack(c.id))
	eventually(t, c, func() bool { return c.agent != nil && !c.asleep && !c.busyLocked() })
}

// A chat that waits to hear of a turn is told that it failed when an agent
// archives the chat it ran in, unless that agent is its own. The user's
// archive tells nobody.
func TestAnAgentsArchiveTellsWhoWaits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		queued bool // the message waits behind a turn
		end    func(p chatPair) error
		told   bool
	}{
		{"another chat's agent", false, func(p chatPair) error { return p.svc.ArchiveBy(p.cb.id, tidy(true)) }, true},
		{"another's, before its turn", true, func(p chatPair) error { return p.svc.ArchiveBy(p.cb.id, tidy(true)) }, true},
		{"its own", false, func(p chatPair) error {
			return p.svc.ArchiveBy(p.cb.id, model.ByAgent{From: model.FromChat{ID: p.ca.id, Title: "Checkout rework"}, Stop: true})
		}, false},
		{"the user", false, func(p chatPair) error { return p.svc.Archive(p.cb.id, true) }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newChatPair(t, Options{})
			p.b.gate = make(chan struct{})
			if tc.queued {
				testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Bake"}, SendIdle))
			}
			_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list.")
			testcheck.NoErr(t, err)
			testcheck.NoErr(t, tc.end(p))
			eventually(t, p.cb, func() bool { return p.cb.telling == 0 && len(p.cb.ended) == 0 }) // counted until the chat told holds it
			p.ca.mu.Lock()
			defer p.ca.mu.Unlock()
			labels := endedLabels(p.ca)
			if !tc.told {
				if len(labels) > 0 {
					t.Errorf("told %+v", labels)
				}
				return
			}
			if want := (model.FromChat{ID: p.cb.id, Title: "Price labels", Ended: model.ChatEndedFailed}); !slices.Equal(labels, []model.FromChat{want}) {
				t.Errorf("told %+v, want %+v", labels, want)
			}
		})
	}
}

// So is one that waits for a turn which didn't heed the stop, and ends here
// only after its agent is gone.
func TestAnAgentsArchiveOfADeafTurnTellsWhoWaits(t *testing.T) {
	for name, end := range map[string]func(p chatPair) error{
		"archived": func(p chatPair) error { return p.svc.ArchiveBy(p.cb.id, tidy(true)) },
		"deleted":  func(p chatPair) error { _, err := p.svc.DeleteBy(t.Context(), p.cb.id, tidy(true)); return err },
	} {
		t.Run(name, func(t *testing.T) {
			p := newChatPair(t, Options{Timing: Timing{StopGrace: time.Millisecond}})
			p.b.gate, p.b.ignoreCancel = make(chan struct{}), true
			_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list.")
			testcheck.NoErr(t, err)
			testcheck.NoErr(t, end(p))
			want := []model.FromChat{{ID: p.cb.id, Title: "Price labels", Ended: model.ChatEndedFailed}}
			eventually(t, p.ca, func() bool { return slices.Equal(endedLabels(p.ca), want) })
			p.b.release()
			eventually(t, p.cb, func() bool { return p.cb.started.IsZero() })
			p.svc.Close() // what it began in the background has ended
			p.ca.mu.Lock()
			defer p.ca.mu.Unlock()
			if got := endedLabels(p.ca); !slices.Equal(got, want) {
				t.Errorf("told %+v", got)
			}
		})
	}
}

// Only an agent whose calls show as plain commands has what it did written
// into its chat.
func TestSayInCode(t *testing.T) {
	agent := &fakeAgent{session: acp.NewSessionResponse{SessionID: "s1"}}
	svc := newService(t, []Kind{{Harness: codeHarness{testHarness{Name: "freehand"}}, Launch: agent.launch}, {Harness: testHarness{Name: "claude"}, Launch: agent.launch}}, Options{})
	for _, name := range []string{"freehand", "claude"} {
		id, err := svc.StartOn(t.Context(), name, t.TempDir(), StartOptions{})
		testcheck.NoErr(t, err)
		svc.SayInCode(id, "Archived 1 chat: Price labels.")
		if got := agentNotices(svc.opened(id)); len(got) == 1 != (name == "freehand") {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// codeHarness calls Nushi's tools from code of its own.
type codeHarness struct{ testHarness }

func (h codeHarness) Info() model.HarnessInfo {
	info := h.testHarness.Info()
	info.MCPInCode = true
	return info
}
