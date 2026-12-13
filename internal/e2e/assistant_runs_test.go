package e2e

import (
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// at is the assistant's clock's day plus day, at hour:minute.
func (as *assistantRun) at(day, hour, minute int) time.Time {
	y, m, d := as.d.clock.Now().Date()
	return time.Date(y, m, d+day, hour, minute, 0, 0, as.d.clock.Now().Location())
}

// tickAt moves the clock to t, awake, and runs a tick.
func (as *assistantRun) tickAt(t time.Time) {
	as.t.Helper()
	as.d.clock.Set(t)
	as.tick()
}

// missedOffers are the chat's missed-run notices.
func (as *assistantRun) missedOffers() []*nushiv1.Item {
	var out []*nushiv1.Item
	for _, it := range as.a.get(as.chat).Items {
		if it.GetKind() == nushiv1.ItemKind_ITEM_KIND_NOTICE && it.GetStatus() == "missed_run" {
			out = append(out, it)
		}
	}
	return out
}

// A prompt schedule's slot found more than ten minutes late (the clock
// jumped past it) is missed, not run (ADR 0168): the assistant's chat
// gets one notice with Run now, whose option runs the schedule; with
// offers off, a missed slot posts no notice, and the Schedules page
// still says so.
func TestAMissedRunIsOffered(t *testing.T) {
	as := turnOn(t)
	as.write("schedules/morning.md", "name: Morning look\nwhen: daily 10:00\non: true\n---\nsay what is on today\n")
	as.tickAt(as.at(0, 9, 5))
	as.tickAt(as.at(0, 10, 30))
	until(t, "the missed run's notice", func() bool { return len(as.missedOffers()) == 1 })
	offer := as.missedOffers()[0]
	if offer.GetText() != "Morning look did not run at 10:00. Run it now?" || offer.GetScheduled() != "Morning look" ||
		len(offer.GetOptions()) != 1 || offer.GetOptions()[0].GetId() != "morning.md" || offer.GetOptions()[0].GetName() != "Run now" {
		t.Fatalf("the missed run's notice: %v", offer)
	}
	if last := as.schedule("morning.md").GetLast(); last.GetOutcome() != "missed" {
		t.Errorf("the missed run's row: %v", last)
	}
	if n := as.sentTo(as.session(), "say what is on today"); n != 0 {
		t.Errorf("the missed run was sent %d times", n)
	}

	// Run now, as the notice's option says.
	must(as.a.c.RunScheduleNow(t.Context(), connect.NewRequest(&nushiv1.RunScheduleNowRequest{File: offer.GetOptions()[0].GetId()})))
	until(t, "Run now's run", func() bool { return as.schedule("morning.md").GetLast().GetOutcome() == "done" })
	if n := as.sentTo(as.session(), "say what is on today"); n != 1 {
		t.Errorf("Run now sent the task %d times", n)
	}

	// Offers off: the next day's missed slot is logged, with no notice.
	off := must(as.a.c.SetAssistantOffers(t.Context(), connect.NewRequest(&nushiv1.SetAssistantOffersRequest{On: false}))).Assistant
	if !off.GetOffersOff() {
		t.Fatalf("offers off: %v", off)
	}
	as.tickAt(as.at(1, 9, 5))
	as.tickAt(as.at(1, 10, 30))
	until(t, "the second missed run's row", func() bool {
		last := as.schedule("morning.md").GetLast()
		return last.GetOutcome() == "missed" && last.GetDue() == as.at(0, 10, 0).UnixMilli()
	})
	if got := as.missedOffers(); len(got) != 1 || got[0].GetId() != offer.GetId() {
		t.Errorf("with offers off, the notices are %v", got)
	}
}

// A prompt run whose turn failed before any tool call is tried once
// more two minutes later, for the same slot (ADR 0168, beta 2), in the
// assistant's chat as it is: one failure rolls nothing, and the chat's
// own resend of a failed prompt leaves a schedule's alone. A
// run the user stopped is not tried again.
func TestAFailedRunIsTriedAgain(t *testing.T) {
	as := turnOn(t)
	as.write("schedules/look.md", "name: Look\nwhen: daily 10:00\non: true\n---\nfail once: look at the hives\n")
	as.write("schedules/long.md", "name: Long\nwhen: daily 11:00\non: true\n---\nwait for the bees\n")
	as.tickAt(as.at(0, 9, 5))
	session := as.session()
	as.tickAt(as.at(0, 10, 0))
	until(t, "the run's failure", func() bool {
		return as.schedule("look.md").GetRunning() == nil && as.sentTo(session, "look at the hives") == 1
	})
	as.tickAt(as.at(0, 10, 1))
	if n := as.sentTo(as.session(), "look at the hives"); as.session() != session || n != 1 {
		t.Fatalf("a minute after the failure: session %q (was %q), sent %d times", as.session(), session, n)
	}
	as.tickAt(as.at(0, 10, 2))
	until(t, "the retry's end", func() bool { return as.schedule("look.md").GetLast().GetOutcome() == "done" })
	if last := as.schedule("look.md").GetLast(); last.GetDue() != as.at(0, 10, 0).UnixMilli() {
		t.Errorf("the retry's due: %v", last)
	}
	if n := as.sentTo(session, "look at the hives"); n != 2 || as.session() != session {
		t.Errorf("the retry: session %q (was %q), the task sent %d times", as.session(), session, n)
	}

	// 11:00: a run the user stops from its sheet ends so, and is not
	// tried again.
	as.tickAt(as.at(0, 11, 0))
	until(t, "the long run", func() bool { return as.schedule("long.md").GetRunning().GetStarted() != 0 })
	must(as.a.c.StopScheduleRun(t.Context(), connect.NewRequest(&nushiv1.StopScheduleRunRequest{File: "long.md"})))
	until(t, "the stopped run's end", func() bool { return as.schedule("long.md").GetRunning() == nil })
	for _, m := range []int{2, 3, 5} {
		as.tickAt(as.at(0, 11, m))
	}
	if n, last := as.sentTo(as.session(), "wait for the bees"), as.schedule("long.md").GetLast(); n != 1 || last.GetOutcome() != "failed" || last.GetNote() != "it was stopped" {
		t.Errorf("a stopped run: sent %d times, its row %v", n, last)
	}
}

// options.json set false by the agent's own write (the user asked it in
// the chat) turns offers off as the switch does: the clients hear of it,
// a roll is marked, and the AGENTS.md of the next session has no Next
// steps.
func TestOffersTurnedOffInTheHome(t *testing.T) {
	as := turnOn(t)
	if !strings.Contains(as.read("AGENTS.md"), "Next steps") {
		t.Fatalf("AGENTS.md with offers on: %q", as.read("AGENTS.md"))
	}
	as.a.say(as.chat, "hello there")
	session := as.session()
	as.write("options.json", "{\"offers\": false}\n")
	as.tick()
	as.a.waitFor("offers off", func(e *nushiv1.EventsResponse) bool { return e.GetAssistant().GetOffersOff() })
	as.rollPending("offers")
	as.tickAt(as.d.clock.Now().Add(11 * time.Minute))
	until(t, "the roll", func() bool { return as.session() != session })
	if agents := as.read("AGENTS.md"); strings.Contains(agents, "Next steps") {
		t.Errorf("AGENTS.md with offers off: %q", agents)
	}
}
