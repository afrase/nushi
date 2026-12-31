package usage

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// answer is what an ask of an agent does.
type answer func(context.Context) (model.LimitsReport, error)

// bakery are the agents of these tests: a chat's agent answers with chat,
// one of its own process with alone, and nil is nobody there.
type bakery struct {
	s *Service

	mu          sync.Mutex
	chat, alone answer
	busy        bool     // a chat is awake, but at work
	asked       []string // "chat" or "alone", in order
	events      int
}

func (b *bakery) LimitsAgents() []string { return []string{"codex"} }

func (b *bakery) LimitsFromChat(string) (ask func(context.Context) (model.LimitsReport, error), awake bool) {
	ask = b.from("chat", func() answer { return b.chat })
	b.mu.Lock()
	defer b.mu.Unlock()
	return ask, ask != nil || b.busy
}

func (b *bakery) LimitsAlone(string) func(context.Context) (model.LimitsReport, error) {
	return b.from("alone", func() answer { return b.alone })
}

func (b *bakery) from(who string, of func() answer) func(context.Context) (model.LimitsReport, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	a := of()
	if a == nil {
		return nil
	}
	return func(ctx context.Context) (model.LimitsReport, error) {
		b.mu.Lock()
		b.asked = append(b.asked, who)
		b.mu.Unlock()
		return a(ctx)
	}
}

// answers sets who answers what from now on.
func (b *bakery) answers(chat, alone answer) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.chat, b.alone = chat, alone
}

// look is what a client that shows the limits gets now, once what that
// began has ended.
func (b *bakery) look() (at, after model.AccountLimits) {
	at = b.s.AccountLimits()[0]
	synctest.Wait()
	b.s.limitsMu.Lock()
	defer b.s.limitsMu.Unlock()
	a := b.s.accounts["codex"]
	return at, model.AccountLimits{Agent: "codex", State: a.shown(), Refreshing: a.asking, Limits: a.current(time.Now())}
}

// since is who was asked and how many events there were since the last call.
func (b *bakery) since() (asked string, events int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	asked, events = strings.Join(b.asked, " "), b.events
	b.asked, b.events = nil, 0
	return asked, events
}

// expect fails unless exactly those were asked, with an event for each.
func (b *bakery) expect(t *testing.T, when, asked string) {
	t.Helper()
	got, events := b.since()
	if want := len(strings.Fields(asked)); got != asked || events != want {
		t.Errorf("%s: asked %q with %d events, want %q and %d", when, got, events, asked, want)
	}
}

// newBakery is the service on store with its agents, until the test ends.
func newBakery(t *testing.T, store *memStore) *bakery {
	t.Helper()
	b := &bakery{s: New(store, nil)}
	t.Cleanup(b.s.Close)
	b.s.UseAgents(b, func(e model.Event) {
		if !e.LimitsChanged {
			t.Errorf("event %+v", e)
		}
		b.mu.Lock()
		b.events++
		b.mu.Unlock()
	})
	return b
}

// uses answers that used percent of a window that resets in an hour is
// used, by the baker's login.
func uses(used int) answer { return usesOf("baker", used, time.Hour) }

func usesOf(login string, used int, resets time.Duration) answer {
	return func(context.Context) (model.LimitsReport, error) {
		l := limit("primary", "", used, 0)
		l.ResetsAt = time.Now().Add(resets)
		return model.LimitsReport{State: model.LimitsRead, Login: login, Since: time.Now(), Whole: true, Limits: []model.Limit{l}}, nil
	}
}

func fails(context.Context) (model.LimitsReport, error) {
	return model.LimitsReport{}, errors.New("the mill is closed")
}

func says(state model.LimitsState) answer {
	return func(context.Context) (model.LimitsReport, error) {
		return model.LimitsReport{State: state, Since: time.Now()}, nil
	}
}

// A look answers with what is known at once and asks again when that is
// old, once however many look, and tells them when it has the answer.
func TestALookAsksWhenItIsOld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBakery(t, &memStore{limits: map[string][]model.Limit{"codex": {{Agent: "codex", Kind: "primary", Status: "allowed", Seen: noon}}}})
		b.answers(uses(42), uses(0))
		at := b.s.AccountLimits()[0]
		if at.State != model.LimitsUnread || !at.Refreshing || len(at.Limits) != 1 || !at.Limits[0].Seen.Equal(noon) {
			t.Errorf("at the daemon's start: %s", testcheck.JSON(t, at))
		}
		_, after := b.look() // while the first one's ask runs
		if after.State != model.LimitsRead || after.Refreshing || len(after.Limits) != 1 || *after.Limits[0].Utilization != 0.42 || !after.Limits[0].Seen.Equal(time.Now()) {
			t.Errorf("once asked: %s", testcheck.JSON(t, after))
		}
		b.expect(t, "two looks at once", "chat")
		for range 4 {
			time.Sleep(time.Minute)
			b.look()
		}
		b.expect(t, "within 5 minutes", "")
		time.Sleep(time.Minute)
		b.look()
		b.expect(t, "after 5 minutes", "chat")
		time.Sleep(24 * time.Hour)
		b.expect(t, "while nobody looks", "")
		if l := b.s.store.(*memStore).limits["codex"]; len(l) != 1 || *l[0].Utilization != 0.42 {
			t.Errorf("kept %+v", l)
		}
	})
}

// A turn's end asks too, but less often, and only a chat that is awake
// anyway: no process starts for it.
func TestATurnsEndAsksWhenItIsOld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBakery(t, &memStore{})
		turn := func() {
			b.s.Turn(model.TurnUsage{At: time.Now(), Chat: "c1", Agent: "codex", End: model.UsageTurn})
		}
		b.answers(nil, uses(1))
		turn()
		time.Sleep(time.Minute)
		b.expect(t, "no chat free", "")
		b.answers(uses(2), uses(1))
		turn()
		turn()
		synctest.Wait()
		b.expect(t, "right at its end", "")
		time.Sleep(turnWait)
		synctest.Wait()
		b.expect(t, "a moment later", "chat")
		for range 14 {
			time.Sleep(time.Minute)
			turn()
		}
		b.expect(t, "within 15 minutes", "")
		time.Sleep(time.Minute)
		turn()
		time.Sleep(time.Minute)
		b.expect(t, "after 15 minutes", "chat")
	})
}

// Without a chat to ask, a process of the agent's own is started, at most
// every 15 minutes; an agent that has none says so, with no event: a client
// that reads again on each event mustn't go round in circles.
func TestNobodyToAsk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBakery(t, &memStore{})
		if at, _ := b.look(); at.State != model.LimitsNoChat || at.Refreshing {
			t.Errorf("nobody at all: %+v", at)
		}
		b.expect(t, "nobody at all", "")
		b.busy = true
		if at, _ := b.look(); at.State != model.LimitsUnread {
			t.Errorf("a chat at work: %+v", at)
		}
		b.busy = false
		b.look()
		b.s.Limits(model.LimitsReport{Agent: "codex", State: model.LimitsUnread}) // one woke, and said something
		if asked, events := b.since(); asked != "" || events != 1 {
			t.Errorf("a chat that woke: asked %q, %d events", asked, events)
		}
		b.answers(nil, fails)
		if at, after := b.look(); at.State != model.LimitsUnread || !at.Refreshing || after.State != model.LimitsFailed {
			t.Errorf("its own process fails: %+v, then %+v", at, after)
		}
		time.Sleep(aloneEvery)
		b.answers(nil, uses(7))
		b.since()
		if _, after := b.look(); after.State != model.LimitsRead || len(after.Limits) != 1 {
			t.Errorf("its own process: %+v", after)
		}
		b.expect(t, "its own process", "alone")
		for range 14 {
			time.Sleep(time.Minute)
			b.look()
		}
		if at, _ := b.look(); at.State != model.LimitsRead {
			t.Errorf("between two processes: %+v", at)
		}
		b.expect(t, "within 15 minutes", "")
		b.answers(uses(8), uses(7))
		b.look()
		b.expect(t, "a chat woke", "chat")
	})
}

// A failed ask leaves what is known, and the next ones come further apart.
func TestFailuresBackOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBakery(t, &memStore{})
		b.answers(uses(42), nil)
		b.look()
		b.answers(fails, nil)
		time.Sleep(lookEvery)
		b.since()
		if _, after := b.look(); after.State != model.LimitsFailed || len(after.Limits) != 1 || *after.Limits[0].Utilization != 0.42 || after.Limits[0].Seen.Add(lookEvery).After(time.Now()) {
			t.Errorf("after a failure: %s", testcheck.JSON(t, after))
		}
		b.expect(t, "the first failure", "chat")
		// A look a minute for four hours: at 1, 2, 4, 8, 16 minutes and
		// then each half hour, a quarter more at most.
		for range 4 * 60 {
			time.Sleep(time.Minute)
			b.look()
		}
		if asked, _ := b.since(); len(strings.Fields(asked)) < 9 || len(strings.Fields(asked)) > 12 {
			t.Errorf("%d asks in four hours", len(strings.Fields(asked)))
		}
		b.answers(uses(43), nil)
		time.Sleep(38 * time.Minute)
		if _, after := b.look(); after.State != model.LimitsRead || *after.Limits[0].Utilization != 0.43 {
			t.Errorf("once it works again: %s", testcheck.JSON(t, after))
		}
		b.answers(fails, nil)
		time.Sleep(lookEvery)
		b.look()
		b.since()
		time.Sleep(75 * time.Second)
		b.look()
		b.expect(t, "a new failure starts over", "chat")
	})
}

// A service that doesn't answer is given up on, and Close ends an ask.
func TestAnAskEnds(t *testing.T) {
	hangs := func(ctx context.Context) (model.LimitsReport, error) {
		<-ctx.Done()
		return model.LimitsReport{}, ctx.Err()
	}
	synctest.Test(t, func(t *testing.T) {
		b := newBakery(t, &memStore{})
		b.answers(hangs, nil)
		if _, during := b.look(); !during.Refreshing {
			t.Errorf("during an ask: %+v", during)
		}
		time.Sleep(askTimeout)
		synctest.Wait()
		if at, _ := b.look(); at.State != model.LimitsFailed || at.Refreshing {
			t.Errorf("after the time is up: %+v", at)
		}
		time.Sleep(2 * time.Minute)
		b.look()
		b.since()
		b.s.Turn(model.TurnUsage{Agent: "ante"}) // waits for its turn to ask
		start := time.Now()
		b.s.Close()
		if d := time.Since(start); d != 0 {
			t.Errorf("Close took %v", d)
		}
		b.look()
		b.expect(t, "once closed", "")
	})
}

// What is certain to be out of date is asked for at the next look, however
// new it is: a window that reset, another login, and, soon, an agent that
// had nothing to say.
func TestWhatIsOutOfDateIsAskedAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBakery(t, &memStore{})
		b.answers(usesOf("baker", 90, 2*time.Minute), nil)
		b.look()
		b.answers(uses(1), nil)
		time.Sleep(2 * time.Minute)
		if _, at := b.look(); len(at.Limits) != 1 || !at.Limits[0].Reset(time.Now()) {
			t.Errorf("a window that reset: %+v", at)
		}
		b.expect(t, "before the reset is a minute ago", "chat")
		time.Sleep(time.Minute)
		b.look()
		b.expect(t, "a minute after the reset", "chat")

		b.answers(usesOf("miller", 5, time.Hour), nil)
		b.s.Limits(model.LimitsReport{Agent: "codex", State: model.LimitsRead, Login: "miller", Since: time.Now()})
		if _, after := b.look(); after.State != model.LimitsRead || len(after.Limits) != 1 {
			t.Errorf("another login: %+v", after)
		}
		if asked, events := b.since(); asked != "chat" || events != 2 { // the login's own, and the answer's
			t.Errorf("another login: asked %q, %d events", asked, events)
		}

		b.answers(says(model.LimitsSignedOut), nil)
		time.Sleep(lookEvery)
		if _, after := b.look(); after.State != model.LimitsSignedOut || len(after.Limits) != 0 {
			t.Errorf("signed out: %+v", after)
		}
		b.since()
		time.Sleep(time.Minute)
		b.look()
		b.expect(t, "a minute after a no", "")
		time.Sleep(time.Minute)
		b.look()
		b.expect(t, "two minutes after a no", "chat")
		b.answers(nil, nil)
		time.Sleep(refusedEvery)
		if at, _ := b.look(); at.State != model.LimitsSignedOut { // more to the point than that no chat is awake
			t.Errorf("signed out, no chat awake: %+v", at)
		}
	})
}

// Another login is asked for at once though the last one's asks failed;
// and when only a process of the login before is left to ask, its answer
// isn't taken and it isn't asked at every look.
func TestAnotherLoginAfterFailures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBakery(t, &memStore{})
		began := time.Now()
		b.answers(uses(41), nil)
		b.look()
		b.answers(fails, nil)
		time.Sleep(lookEvery)
		b.look()
		b.s.Limits(model.LimitsReport{Agent: "codex", State: model.LimitsRead, Login: "miller", Since: time.Now()})
		b.answers(func(ctx context.Context) (model.LimitsReport, error) {
			r, err := uses(42)(ctx)
			r.Since = began
			return r, err
		}, nil)
		b.since()
		if _, after := b.look(); len(after.Limits) != 0 {
			t.Errorf("the login before: %+v", after)
		}
		b.expect(t, "another login", "chat")
		for range 4 {
			time.Sleep(time.Minute)
			b.look()
		}
		b.expect(t, "an answer of no use", "")
	})
}

// What an agent says by itself is told on only when it shows, and nothing
// waits for anything: it comes under a chat's lock, which the search for
// whom to ask takes too.
func TestWhatAnAgentSaysByItself(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBakery(t, &memStore{})
		tell := func(used float64) {
			l := limit("primary", "", 0, 0)
			l.Utilization, l.ResetsAt = &used, noon.Add(time.Hour)
			b.s.Limits(model.LimitsReport{Agent: "codex", State: model.LimitsRead, Login: "baker", Limits: []model.Limit{l}})
		}
		tell(0.42)
		tell(0.4201)
		tell(0.43)
		if _, events := b.since(); events != 2 {
			t.Errorf("%d events", events)
		}
		var chat sync.Mutex
		b.answers(func(ctx context.Context) (model.LimitsReport, error) {
			chat.Lock()
			defer chat.Unlock()
			return uses(44)(ctx)
		}, nil)
		var wg sync.WaitGroup
		for i := range 50 {
			wg.Go(func() {
				chat.Lock()
				defer chat.Unlock()
				tell(0.44 + float64(i)/1000)
				b.s.Turn(model.TurnUsage{Agent: "codex"})
			})
			wg.Go(func() { b.s.AccountLimits() })
		}
		wg.Wait()
	})
}

// The report has the limits as they are known now, not as they were kept.
func TestTheReportHasTheLimits(t *testing.T) {
	kept := seen(0, limit("five_hour", "allowed", 1, time.Hour))
	kept[0].Agent = "claude"
	s := memUsage(t, &memStore{limits: map[string][]model.Limit{"claude": kept}})
	r, err := s.Report(t.Context(), time.Time{})
	testcheck.NoErr(t, err)
	if !reflect.DeepEqual(r.Limits, kept) {
		t.Errorf("limits %+v", r.Limits)
	}
}
