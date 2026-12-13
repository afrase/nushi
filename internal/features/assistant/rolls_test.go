package assistant

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// rolls is how many rolls the rig's chats were asked for.
func (r *rig) rolls() int {
	r.chats.mu.Lock()
	defer r.chats.mu.Unlock()
	return len(r.chats.rolled)
}

// status sends the service a status of the rig's chat.
func (r *rig) status(st model.Status) { r.s.Follow(model.Event{ChatID: "chat-a1", Status: &st}) }

// pendingRig is a rig whose assistant is on, its chat awake and idle
// after a turn that ended at the clock's time, with a dream's roll
// pending.
func pendingRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.on(t, "")
	r.status(model.Status{})
	r.say(model.Item{ID: "u1", Kind: model.UserMessage, Text: "Hello.", Sent: at(0, 9, 0)})
	r.ended("u1", "u1", false)
	r.s.MarkRoll("dream")
	return r
}

// A pending roll happens on a tick once the chat has been quiet for 10
// minutes since its last turn, not at 9, and once only.
func TestRollWhenQuiet(t *testing.T) {
	r := pendingRig(t)
	r.chats.rollFn = func(chat string) error { r.s.Rolled(chat, nil); return nil }
	r.s.Tick(t.Context(), r.clock.now().Add(9*time.Minute))
	if r.rolls() != 0 {
		t.Fatal("rolled at 9 minutes")
	}
	r.s.Tick(t.Context(), r.clock.now().Add(10*time.Minute))
	if r.rolls() != 1 {
		t.Fatalf("%d rolls at 10 minutes", r.rolls())
	}
	r.s.Tick(t.Context(), r.clock.now().Add(20*time.Minute))
	if r.rolls() != 1 || r.s.current().RollPending != "" {
		t.Errorf("%d rolls; pending %q", r.rolls(), r.s.current().RollPending)
	}
}

// No roll while the chat runs a turn, sleeps or has a side chat open, or
// while the assistant is off; a failed roll stays pending.
func TestNoRollWhileBusyAsleepOrBeside(t *testing.T) {
	r := pendingRig(t)
	later := r.clock.now().Add(time.Hour)
	for _, st := range []model.Status{{Busy: true}, {Asleep: true}, {Side: "side-1"}} {
		r.status(st)
		r.s.Tick(t.Context(), later)
		if r.rolls() != 0 {
			t.Fatalf("rolled with %+v", st)
		}
	}
	r.status(model.Status{})
	r.chats.rollFn = func(chat string) error { r.s.Rolled(chat, errors.New("signed out")); return nil }
	r.s.Tick(t.Context(), later)
	if r.rolls() != 1 || r.s.current().RollPending != "dream" {
		t.Errorf("%d rolls; pending %q", r.rolls(), r.s.current().RollPending)
	}
	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	r.s.Tick(t.Context(), later)
	if r.rolls() != 1 {
		t.Error("rolled while off")
	}
}

// A prompt rolls first when a roll is pending and the chat is asleep, or
// quiet for 10 minutes with no side chat open; never another chat.
func TestRollFirst(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	if r.s.RollFirst("chat-a1", true) {
		t.Error("with no roll pending")
	}
	r.s.MarkRoll("dream")
	if !r.s.RollFirst("chat-a1", false) {
		t.Error("no turn end seen since the start: the chat is as quiet as can be told")
	}
	r.status(model.Status{Busy: true})
	if r.s.RollFirst("chat-a1", false) {
		t.Error("a turn runs: its end isn't in chat/ yet")
	}
	r.status(model.Status{})
	r.ended("", "", false)
	for _, c := range []struct {
		after  time.Duration
		asleep bool
		side   bool
		want   bool
	}{
		{0, true, false, true},
		{9 * time.Minute, false, false, false},
		{10 * time.Minute, false, false, true},
		{10 * time.Minute, false, true, false},
		{10 * time.Minute, true, true, true},
	} {
		r.side(c.side)
		r.clock.add(c.after)
		if got := r.s.RollFirst("chat-a1", c.asleep); got != c.want {
			t.Errorf("%v later, asleep %v, side %v: %v", c.after, c.asleep, c.side, got)
		}
		r.clock.add(-c.after)
	}
	if r.s.RollFirst("chat-b2", true) {
		t.Error("another chat rolls")
	}
}

// side sends a status with a side chat open or not.
func (r *rig) side(side bool) {
	st := model.Status{}
	if side {
		st.Side = "side-1"
	}
	r.status(st)
}

// A roll is marked when SOUL.md changes (at a turn's end or a tick's
// Check), when the context passes half its window, and by the dream; the
// mark outlives a daemon start.
func TestRollMarks(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.s.Tick(t.Context(), r.clock.now())
	r.ended("", "", false)
	if p := r.s.current().RollPending; p != "" {
		t.Fatalf("pending %q with nothing changed", p)
	}
	if err := os.WriteFile(filepath.Join(r.dir, homeDir, soulFile), []byte("# About me\n\nDraft, never send.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.ended("", "", false)
	if p := r.s.current().RollPending; p != rollSoul {
		t.Errorf("after SOUL.md changed: %q", p)
	}
	r.s.Rolled("chat-a1", nil)
	if err := os.WriteFile(filepath.Join(r.dir, homeDir, soulFile), []byte("# About me\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.s.Check(t.Context())
	if p := r.s.current().RollPending; p != rollSoul {
		t.Errorf("after a tick's check: %q", p)
	}
	r.s.Rolled("chat-a1", nil)
	r.s.Follow(model.Event{ChatID: "chat-a1", Usage: &model.Usage{Used: 100, Size: 200}})
	r.s.work.settle()
	if p := r.s.current().RollPending; p != "" {
		t.Errorf("at half the window: %q", p)
	}
	r.s.Follow(model.Event{ChatID: "chat-a1", Usage: &model.Usage{Used: 101, Size: 200}})
	r.s.work.settle()
	if p := r.s.current().RollPending; p != rollContext {
		t.Errorf("past half the window: %q", p)
	}
	r.s.Rolled("chat-a1", nil)
	r.s.MarkRoll("dream")
	r.open(t)
	if !r.s.RollFirst("chat-a1", true) {
		t.Error("the dream's mark was lost at a start")
	}
}

// PrepareRoll writes the missing starter files and a new AGENTS.md;
// restore gives the old one back byte for byte, or removes one that
// wasn't there.
func TestPrepareRollAndRestore(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	home := filepath.Join(r.dir, homeDir)
	old := []byte("an AGENTS.md of the last roll\n\x00\xff")
	if err := os.WriteFile(filepath.Join(home, agentsFile), old, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, memoryFile)); err != nil {
		t.Fatal(err)
	}
	r.say(model.Item{ID: "u1", Kind: model.UserMessage, Text: "Order rye.", Sent: at(0, 9, 0)})
	r.ended("u1", "u1", false)
	if _, err := r.s.PrepareRoll("chat-b2"); err == nil {
		t.Error("another chat's roll was prepared")
	}
	restore, err := r.s.PrepareRoll("chat-a1")
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, r, agentsFile); !strings.Contains(got, "## 09:00 User\nOrder rye.") {
		t.Errorf("the new AGENTS.md lacks the latest talk:\n%s", got)
	}
	if read(t, r, memoryFile) != "# Memory\n\n" {
		t.Error("MEMORY.md wasn't written again")
	}
	restore()
	if got := read(t, r, agentsFile); got != string(old) {
		t.Errorf("restored %q", got)
	}
	if err := os.Remove(filepath.Join(home, agentsFile)); err != nil {
		t.Fatal(err)
	}
	restore, err = r.s.PrepareRoll("chat-a1")
	if err != nil {
		t.Fatal(err)
	}
	restore()
	if _, err := os.Stat(filepath.Join(home, agentsFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an AGENTS.md that wasn't there was left: %v", err)
	}
}

// The chats ask RollFirst at any time, while events and marks change
// what it reads.
func TestRollFirstWhileFollowing(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 100 {
			r.status(model.Status{Busy: i%2 == 0, Side: map[bool]string{true: "side-1"}[i%3 == 0]})
			r.s.Follow(model.Event{ChatID: "chat-a1", Status: &model.Status{Ended: model.TurnDone}})
			r.s.Follow(model.Event{ChatID: "chat-a1", Usage: &model.Usage{Used: int64(i), Size: 300}})
		}
	})
	wg.Go(func() {
		for i := range 10 {
			r.s.MarkRoll("dream")
			r.s.Rolled("chat-a1", nil)
			r.s.Tick(t.Context(), r.clock.now().Add(time.Duration(i)*time.Minute))
		}
	})
	wg.Go(func() {
		for range 1000 {
			r.s.RollFirst("chat-a1", false)
		}
	})
	wg.Wait()
	r.s.work.settle()
}

// A home file that can't be read (here MEMORY.md and chat/ as links out
// of the home) leaves its part out of AGENTS.md, saying so, and the roll
// still goes: one such file failed every roll for good. Nothing is read
// through the links.
func TestARollGoesWithAFileThatCannotBeRead(t *testing.T) {
	r := newRig(t)
	r.on(t, "Keeps bees.")
	home := filepath.Join(r.dir, homeDir)
	outside := t.TempDir()
	testcheck.Write(t, filepath.Join(outside, "notes.md"), "Outside notes.\n")
	testcheck.Write(t, filepath.Join(outside, "chat", "2026-12-01.md"), "## 09:00 User\nOutside talk.\n")
	testcheck.NoErr(t, os.Remove(filepath.Join(home, memoryFile)))
	testcheck.Link(t, filepath.Join(outside, "notes.md"), filepath.Join(home, memoryFile))
	testcheck.NoErr(t, os.RemoveAll(filepath.Join(home, chatDir)))
	testcheck.Link(t, filepath.Join(outside, "chat"), filepath.Join(home, chatDir))
	if _, err := r.s.PrepareRoll("chat-a1"); err != nil {
		t.Fatalf("PrepareRoll: %v", err)
	}
	got := read(t, r, agentsFile)
	for _, want := range []string{"Keeps bees.", "couldn't read MEMORY.md", "couldn't read chat/"} {
		if !strings.Contains(got, want) {
			t.Errorf("AGENTS.md lacks %q:\n%s", want, got)
		}
	}
	for _, leak := range []string{"Outside notes.", "Outside talk."} {
		if strings.Contains(got, leak) {
			t.Errorf("AGENTS.md read %q through a link out of the home", leak)
		}
	}
}

// awakeAfterTurn is a rig whose assistant is on, its chat awake and idle
// after a turn that ended at the clock's time, with no roll pending.
func awakeAfterTurn(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.on(t, "")
	r.status(model.Status{})
	r.ended("", "", false)
	r.chats.rollFn = func(chat string) error { r.s.Rolled(chat, nil); return nil }
	return r
}

// A failed session or a home made again rolls with no quiet wait, at the
// next prompt or tick, but still never while a turn runs or a side chat
// is open; an asleep chat rolls at its next prompt, not on a tick.
func TestImmediateRoll(t *testing.T) {
	for _, reason := range []string{rollFailed, rollHome} {
		t.Run(reason, func(t *testing.T) {
			r := awakeAfterTurn(t)
			r.s.MarkRoll(reason)
			now := r.clock.now()
			for _, st := range []model.Status{{Busy: true}, {Side: "side-1"}, {Asleep: true}} {
				r.status(st)
				if !st.Asleep && r.s.RollFirst("chat-a1", false) {
					t.Errorf("rolls first with %+v", st)
				}
				r.s.Tick(t.Context(), now)
				if r.rolls() != 0 {
					t.Fatalf("a tick rolled with %+v", st)
				}
			}
			if !r.s.RollFirst("chat-a1", true) {
				t.Error("an asleep chat's next prompt doesn't roll first")
			}
			r.status(model.Status{})
			if !r.s.RollFirst("chat-a1", false) {
				t.Error("a prompt right after the turn's end doesn't roll first")
			}
			r.s.Tick(t.Context(), now)
			if r.rolls() != 1 || r.s.current().RollPending != "" {
				t.Errorf("%d rolls on the tick right after the turn; pending %q", r.rolls(), r.s.current().RollPending)
			}
		})
	}
}

// Offers' and Undo's rolls wait for 10 quiet minutes, as beta 1's
// reasons do.
func TestQuietRollReasonsWait(t *testing.T) {
	for _, reason := range []string{rollOffers, rollUndo} {
		t.Run(reason, func(t *testing.T) {
			r := awakeAfterTurn(t)
			r.s.MarkRoll(reason)
			if r.s.RollFirst("chat-a1", false) {
				t.Error("a prompt right after the turn's end rolls first")
			}
			r.s.Tick(t.Context(), r.clock.now().Add(9*time.Minute))
			if r.rolls() != 0 {
				t.Fatal("rolled at 9 minutes")
			}
			r.s.Tick(t.Context(), r.clock.now().Add(10*time.Minute))
			if r.rolls() != 1 {
				t.Errorf("%d rolls at 10 minutes", r.rolls())
			}
		})
	}
}

// An immediate reason takes a waiting reason's place, so it doesn't wait
// behind it; a waiting reason never takes an immediate one's, and the
// first immediate one stays. The reason outlives a daemon start.
func TestImmediateReasonTakesThePlace(t *testing.T) {
	r := awakeAfterTurn(t)
	r.s.MarkRoll("dream")
	r.s.MarkRoll(rollHome)
	if p := r.s.current().RollPending; p != rollHome || !r.s.RollFirst("chat-a1", false) {
		t.Errorf("pending %q after the home's mark; rolls first %v", p, r.s.RollFirst("chat-a1", false))
	}
	r.s.MarkRoll(rollSoul)
	r.s.MarkRoll(rollFailed)
	if p := r.s.current().RollPending; p != rollHome {
		t.Errorf("pending %q, want the first immediate reason kept", p)
	}
	r.open(t)
	if w := r.s.watch.Load(); !w.pending || !w.now {
		t.Errorf("after a start: pending %v, immediate %v", w.pending, w.now)
	}
}

// A roll marked while a roll runs, after PrepareRoll wrote AGENTS.md (an
// Undo while the fresh session opens), stays pending when that roll is
// done, whatever reason was pending before: the new session read the
// home from before the change.
func TestMarkDuringARollStays(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.s.MarkRoll(rollContext)
	if _, err := r.s.PrepareRoll("chat-a1"); err != nil {
		t.Fatal(err)
	}
	r.s.MarkRoll(rollUndo)
	r.s.Rolled("chat-a1", nil)
	if p := r.s.current().RollPending; p == "" {
		t.Error("the mark made during the roll was cleared")
	}
	if _, err := r.s.PrepareRoll("chat-a1"); err != nil {
		t.Fatal(err)
	}
	r.s.Rolled("chat-a1", nil)
	if p := r.s.current().RollPending; p != "" {
		t.Errorf("a roll with no mark during it left %q pending", p)
	}
}

// The same holds for the agent switch: a mark made while the chats
// switch the agent stays pending.
func TestMarkDuringASwitchStays(t *testing.T) {
	r, sw := switching(t)
	r.s.MarkRoll(rollSoul)
	sw.during = func() { r.s.MarkRoll(rollUndo) }
	if _, err := r.s.SetAgent(t.Context(), "codex"); err != nil {
		t.Fatal(err)
	}
	if p := r.s.current().RollPending; p == "" {
		t.Error("the mark made during the switch was cleared")
	}
}
