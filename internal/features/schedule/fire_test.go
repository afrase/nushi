package schedule

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// morning is a rig with a daily 09:00 schedule, started at 07:00 and
// read once, the clock at 07:01.
func morning(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, at(7, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	return r
}

// until moves the clock a minute short of t, then ticks into it.
func (r *rig) until(t time.Time) {
	r.clock.pass(t.Sub(r.clock.Now()) - time.Minute)
	r.tick()
}

func TestASlotFiresItsPromptAndFollowsItsTurn(t *testing.T) {
	r := morning(t)
	r.until(at(8, 59))
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts before 09:00", n)
	}
	r.tick()
	sent := r.chat.sent()
	if len(sent) != 1 {
		t.Fatalf("%d prompts at 09:00, want 1", len(sent))
	}
	p := sent[0]
	if p.chatID != "c_test" || p.name != "Morning prep" || p.text != "Look over the day." || !p.due.Equal(at(9, 0)) {
		t.Fatalf("prompt = %+v", p)
	}
	if got := r.home.committed(); !slices.Equal(got, []string{"Schedules changed", "Before Morning prep"}) {
		t.Fatalf("commits = %q", got)
	}
	if got := r.slots().Schedules["morning.md"].Handled; !got.Equal(at(9, 0)) {
		t.Fatalf("handled = %v before the send's end, want 09:00", got)
	}
	rows := r.runs()
	if len(rows) != 1 || !rows[0].Due.Equal(at(9, 0)) || !rows[0].Started.IsZero() || !rows[0].Ended.IsZero() || rows[0].Outcome != "" {
		t.Fatalf("runs = %+v, want one queued", rows)
	}

	r.clock.pass(10 * time.Second)
	r.started(0)
	if got := r.runs()[0].Started; !got.Equal(at(9, 0).Add(10 * time.Second)) {
		t.Fatalf("started = %v", got)
	}
	r.clock.pass(time.Minute)
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	row := r.runs()[0]
	if row.Outcome != model.OutcomeDone || !row.Ended.Equal(at(9, 1).Add(10*time.Second)) {
		t.Fatalf("run = %+v, want done", row)
	}
	r.tick()
	r.tick()
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts after the run, want 1", n)
	}
}

func TestATurnsEndGivesTheRunsOutcome(t *testing.T) {
	for _, c := range []struct {
		name string
		end  model.ScheduledEnd
		want model.RunOutcome
		note string
	}{
		{"done", model.ScheduledEnd{End: model.TurnDone}, model.OutcomeDone, ""},
		{"quiet", model.ScheduledEnd{End: model.TurnDone, Quiet: true}, model.OutcomeQuiet, ""},
		{"failed", model.ScheduledEnd{End: model.TurnFailed, Failure: "the model is overloaded"}, model.OutcomeFailed, "the model is overloaded"},
		{"stopped", model.ScheduledEnd{End: model.TurnStopped}, model.OutcomeFailed, "it was stopped"},
		{"unqueued", model.ScheduledEnd{Failure: "taken out of the queue"}, model.OutcomeFailed, "taken out of the queue"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := morning(t)
			r.until(at(9, 0))
			r.started(0)
			r.end(0, c.end)
			row := r.runs()[0]
			if row.Outcome != c.want || row.Note != c.note {
				t.Fatalf("run = %+v, want %s %q", row, c.want, c.note)
			}
		})
	}
}

func TestARunStillGoingSkipsTheNextSlot(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("hourly.md", schedule("Inbox", "daily every 1h 09:00-12:00", "Check the inbox."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.until(at(9, 0))
	r.started(0)
	r.until(at(10, 0))
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want 1: the 10:00 slot fired over a running one", n)
	}
	// An hour with no sign of life: the first run shows stalled.
	if got := r.outcomes(); !slices.Equal(got, []string{"stalled", "skipped"}) {
		t.Fatalf("outcomes = %q", got)
	}
	if got := r.slots().Schedules["hourly.md"].Handled; !got.Equal(at(10, 0)) {
		t.Fatalf("handled = %v, want 10:00", got)
	}
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	r.until(at(11, 0))
	if n := len(r.chat.sent()); n != 2 {
		t.Fatalf("%d prompts at 11:00, want 2", n)
	}
	r.started(1)
	r.end(1, model.ScheduledEnd{End: model.TurnDone})
	if got := r.outcomes(); !slices.Equal(got, []string{"done", "skipped", "done"}) {
		t.Fatalf("outcomes = %q", got)
	}
}

func TestARestingDaemonRefusesOnceAndKeepsTheSlot(t *testing.T) {
	r := morning(t)
	r.chat.setResting(true, nil)
	r.until(at(9, 0))
	r.tick()
	r.tick()
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts while resting", n)
	}
	if got := r.outcomes(); !slices.Equal(got, []string{"refused"}) {
		t.Fatalf("outcomes = %q, want one refused", got)
	}
	if got := r.slots().Schedules["morning.md"].Handled; !got.IsZero() {
		t.Fatalf("handled = %v, want the slot left unhandled", got)
	}
}

func TestASendTheRestartRefusesGivesTheSlotBack(t *testing.T) {
	r := morning(t)
	r.chat.mu.Lock()
	r.chat.refuse, r.chat.restOnRefuse = errors.New("restarting"), true
	r.chat.mu.Unlock()
	r.until(at(9, 0))
	if got := r.outcomes(); !slices.Equal(got, []string{"refused"}) {
		t.Fatalf("outcomes = %q", got)
	}
	if got := r.slots().Schedules["morning.md"].Handled; !got.IsZero() {
		t.Fatalf("handled = %v, want it given back", got)
	}
	r.tick()
	if got := r.outcomes(); !slices.Equal(got, []string{"refused"}) {
		t.Fatalf("outcomes = %q after another tick, want the refusal once", got)
	}
}

func TestAFailedSendIsAFailedRun(t *testing.T) {
	r := morning(t)
	r.chat.setResting(false, errors.New("the chat is gone"))
	r.until(at(9, 0))
	rows := r.runs()
	if len(rows) != 1 || rows[0].Outcome != model.OutcomeFailed || rows[0].Note != "the chat is gone" {
		t.Fatalf("runs = %+v", rows)
	}
	if got := r.slots().Schedules["morning.md"].Handled; !got.Equal(at(9, 0)) {
		t.Fatalf("handled = %v, want 09:00", got)
	}
}

func TestAScheduleOffOrUnreadableNeverFires(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("off.md", "name: Off\nwhen: daily 09:00\non: false\n---\nNothing.\n")
	r.home.put("broken.md", "name: Broken\nwhen: daily 5am\non: true\n---\nNothing.\n")
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.until(at(9, 1))
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts", n)
	}
}

func TestClosingWithARunQueuedLeavesItOpen(t *testing.T) {
	r := morning(t)
	r.until(at(9, 0))
	r.s.Close()
	r.end(0, model.ScheduledEnd{Failure: "the daemon is closing"})
	row := r.runs()[0]
	if !row.Ended.IsZero() || row.Outcome != "" {
		t.Fatalf("run = %+v, want it left open for the next start", row)
	}
}

func TestClosingMidRunInterruptsIt(t *testing.T) {
	r := morning(t)
	r.until(at(9, 0))
	r.started(0)
	r.s.Close()
	r.end(0, model.ScheduledEnd{End: model.TurnStopped})
	if row := r.runs()[0]; row.Outcome != model.OutcomeInterrupted {
		t.Fatalf("run = %+v, want interrupted", row)
	}
}

// A turn that started and was cut by the close before Follow saw its
// start is interrupted, not given back: the next start doesn't send the
// prompt a second time.
func TestClosingMidRunUnseenInterruptsIt(t *testing.T) {
	r := morning(t)
	r.until(at(9, 0))
	r.s.Close()
	r.end(0, model.ScheduledEnd{End: model.TurnStopped})
	row := r.runs()[0]
	if row.Outcome != model.OutcomeInterrupted || row.Started.IsZero() {
		t.Fatalf("run = %+v, want interrupted with a start", row)
	}
	r.restart(time.Minute)
	r.tick()
	r.clock.pass(settleFor)
	r.tick()
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts after the restart, want the one sent before", n)
	}
}

func TestOnlyTheLastHundredRunsAreKept(t *testing.T) {
	r := morning(t)
	r.s.mu.Lock()
	for range keptRuns + 5 {
		r.s.logRunLocked("morning.md", "Morning prep", at(9, 0), at(9, 0), model.OutcomeMissed, "")
	}
	r.s.mu.Unlock()
	r.s.persist()
	if n := len(r.runs()); n != keptRuns {
		t.Fatalf("%d runs kept, want %d", n, keptRuns)
	}
}

// Missed and skipped rows go before a done one, so a long sleep's many
// missed rows don't push out the run that holds a once a day schedule.
func TestPruningDropsMissedRowsBeforeTheDaysRun(t *testing.T) {
	r := morning(t)
	r.s.mu.Lock()
	r.s.addRunLocked(&model.ScheduleRun{
		ID: "r_bread", File: "bread.md", Name: "Bread order", Due: at(8, 0),
		Started: at(8, 0), Ended: at(8, 5), Outcome: model.OutcomeDone,
	})
	for range keptRuns + 5 {
		r.s.logRunLocked("morning.md", "Morning prep", at(9, 0), at(9, 0), model.OutcomeMissed, "")
	}
	r.s.mu.Unlock()
	r.s.persist()
	rows := r.runs()
	if len(rows) != keptRuns || rows[0].ID != "r_bread" {
		t.Fatalf("%d runs kept, first %q; want %d with the done run kept", len(rows), rows[0].ID, keptRuns)
	}

	// With only done rows past the limit, the newest missed row stays.
	r.s.mu.Lock()
	for range keptRuns {
		r.s.addRunLocked(&model.ScheduleRun{ID: newID(), File: "bread.md", Due: at(8, 0), Started: at(8, 0), Ended: at(8, 5), Outcome: model.OutcomeDone})
	}
	r.s.logRunLocked("morning.md", "Morning prep", at(9, 0), at(9, 1), model.OutcomeMissed, "the last one")
	r.s.mu.Unlock()
	r.s.persist()
	rows = r.runs()
	if len(rows) != keptRuns || rows[len(rows)-1].Note != "the last one" {
		t.Fatalf("%d runs kept, last %+v; want the new missed row", len(rows), rows[len(rows)-1])
	}
}

// A schedule's only missed row stays while older done rows of another
// can go: it is that schedule's Last run.
func TestPruningKeepsEachSchedulesNewestRow(t *testing.T) {
	r := morning(t)
	done := func() *model.ScheduleRun {
		return &model.ScheduleRun{ID: newID(), File: "hourly.md", Due: at(7, 0), Started: at(7, 0), Ended: at(7, 5), Outcome: model.OutcomeDone}
	}
	r.s.mu.Lock()
	for range keptRuns - 1 {
		r.s.addRunLocked(done())
	}
	r.s.logRunLocked("bread.md", "Bread order", at(8, 0), at(8, 11), model.OutcomeMissed, "the Mac was asleep")
	r.s.addRunLocked(done())
	last, _ := r.s.lastLocked("bread.md")
	n := len(r.s.runs)
	r.s.mu.Unlock()
	if last == nil || last.Outcome != model.OutcomeMissed {
		t.Fatalf("bread.md's last run = %+v, want its missed row", last)
	}
	if n != keptRuns {
		t.Fatalf("%d runs kept, want %d", n, keptRuns)
	}
}

func TestAnotherChatsEventsAreNotFollowed(t *testing.T) {
	r := morning(t)
	r.until(at(9, 0))
	r.s.Follow(model.Event{ChatID: "c_other", Item: &model.Item{ID: "u1", Kind: model.UserMessage, Scheduled: "Morning prep"}})
	if got := r.runs()[0].Started; !got.IsZero() {
		t.Fatalf("started = %v from another chat's item", got)
	}
}

// Slots go by the zone the computer is in at each tick: after a move
// from +09:00 to UTC, daily 09:00 is 09:00 UTC, not the old zone's.
func TestASlotFollowsAZoneChange(t *testing.T) {
	r := morning(t)
	r.until(at(8, 0))
	r.clock.travel(time.UTC)
	r.until(at(9, 0))
	r.tick()
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts at 09:00 in the old zone", n)
	}
	r.until(time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC))
	sent := r.chat.sent()
	if len(sent) != 1 || !sent[0].due.Equal(time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("prompts = %d, want 09:00 UTC fired", len(sent))
	}
}

// A missed-run notice of the same schedule, which carries its name too,
// doesn't start a run still queued behind the user's turn.
func TestAMissedRunNoticeDoesNotStartAQueuedRun(t *testing.T) {
	r := morning(t)
	r.until(at(9, 0))
	r.s.Follow(model.Event{ChatID: "c_test", Item: &model.Item{
		ID: "n1", Kind: model.Notice, Status: model.NoticeMissedRun, Scheduled: "Morning prep",
	}})
	if got := r.runs()[0].Started; !got.IsZero() {
		t.Fatalf("started = %v from a missed-run notice", got)
	}
	r.started(0)
	if got := r.runs()[0].Started; got.IsZero() {
		t.Fatal("the run's own message didn't start it")
	}
}

// A clock set back after a slot fired never fires that slot again: the
// clamp lets a far-ahead handled time go, not a slot already dealt with.
func TestAClockSetBackDoesNotFireASlotAgain(t *testing.T) {
	r := morning(t)
	r.until(at(9, 0))
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	r.tick()
	r.clock.sleep(-3 * time.Minute) // 09:01 stepped back to 08:58
	for range 4 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want the 09:00 slot once", n)
	}
	if got := r.outcomes(); !slices.Equal(got, []string{"done"}) {
		t.Fatalf("outcomes = %q", got)
	}
}

// The dream the same way.
func TestAClockSetBackDoesNotDreamAgain(t *testing.T) {
	r := dreamy(t)
	r.until(at(3, 0))
	r.endDream(<-r.dreams.calls, "", nil)
	r.tick()
	r.clock.sleep(-3 * time.Minute)
	for range 4 {
		r.tick()
	}
	if r.s.Busy() || r.s.Running() != nil || len(r.dreams.calls) != 0 {
		t.Fatalf("a dream runs again on the same slot (%d calls seen)", len(r.dreams.calls))
	}
}
