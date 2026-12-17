package chats

import (
	"slices"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// runQuietly has the assistant's chat run a schedule whose turn sends
// updates, and returns its outcome and the turn's end.
func runQuietly(t *testing.T, updates ...acp.SessionUpdate) (*Service, *chat, model.ScheduledEnd, model.Status) {
	t.Helper()
	ends := &turnEnds{}
	svc, agent, c := newAssistant(t, Options{Publish: ends.publish, Viewers: &viewers{}})
	agent.updates = updates
	end, err := svc.PromptScheduled(t.Context(), c.id, "Inbox check", "Anything new in the inbox?", due)
	testcheck.NoErr(t, err)
	e := scheduledEnd(t, end)
	idle(t, c)
	return svc, c, e, ends.last(t)
}

// quietItems says which of the chat's items are quiet.
func quietItems(c *chat) []bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]bool, len(c.items))
	for i, it := range c.items {
		out[i] = it.Quiet
	}
	return out
}

func allQuiet(q []bool, want bool) bool {
	for _, v := range q {
		if v != want {
			return false
		}
	}
	return len(q) > 0
}

// The tag alone after tool calls is a quiet run: every item of its turn
// is quiet, its end says so, the chat isn't marked done or updated, and
// find skips it.
func TestAQuietRunStaysHidden(t *testing.T) {
	svc, c, e, st := runQuietly(t, toolCall("t1", "in_progress"), toolDone("t1"), chunk("a1", "  <nushi-quiet/>\n"))
	if !e.Quiet || e.End != model.TurnDone || !st.Quiet {
		t.Errorf("outcome %+v, status quiet %v", e, st.Quiet)
	}
	if q := quietItems(c); !allQuiet(q, true) || len(q) != 3 {
		t.Errorf("quiet items %v", q)
	}
	sess, err := svc.Session(c.id)
	testcheck.NoErr(t, err)
	if sess.Done || !sess.Updated.IsZero() {
		t.Errorf("done %v, updated %v", sess.Done, sess.Updated)
	}
	found, _, err := svc.FindText(t.Context(), c.id, "inbox", "")
	testcheck.NoErr(t, err)
	if len(found) != 0 {
		t.Errorf("find found %+v", found)
	}
}

func TestARunThatSaysSomethingIsNotQuiet(t *testing.T) {
	svc, c, e, st := runQuietly(t, chunk("a1", "Two new messages. <nushi-quiet/>"))
	if e.Quiet || st.Quiet {
		t.Errorf("outcome %+v, status quiet %v", e, st.Quiet)
	}
	if q := quietItems(c); !allQuiet(q, false) {
		t.Errorf("quiet items %v", q)
	}
	sess, err := svc.Session(c.id)
	testcheck.NoErr(t, err)
	if !sess.Done || sess.Updated.IsZero() {
		t.Errorf("done %v, updated %v", sess.Done, sess.Updated)
	}
	found, _, err := svc.FindText(t.Context(), c.id, "inbox", "")
	testcheck.NoErr(t, err)
	if len(found) != 1 {
		t.Errorf("find found %+v", found)
	}
}

// The user's own turn is never quiet, whatever the agent answers.
func TestAUsersTurnIsNeverQuiet(t *testing.T) {
	ends := &turnEnds{}
	svc, agent, c := newAssistant(t, Options{Publish: ends.publish})
	agent.updates = []acp.SessionUpdate{chunk("a1", "<nushi-quiet/>")}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Say nothing."}, SendIdle))
	idle(t, c)
	if ends.last(t).Quiet || !allQuiet(quietItems(c), false) {
		t.Errorf("a user's turn went quiet: %v", quietItems(c))
	}
}

// A reopen with no copy reads the turn back from the agent's replay,
// which has no marks (nor the schedule's name but in its note): they are
// made again from the replay alone.
func TestAReplayedQuietRunIsQuietAgain(t *testing.T) {
	svc, c, e, _ := runQuietly(t, toolCall("t1", "in_progress"), toolDone("t1"), chunk("a1", "<nushi-quiet/>"))
	if !e.Quiet {
		t.Fatalf("outcome %+v", e)
	}
	c.mu.Lock()
	for i := range c.items { // as a daemon restart with no copy finds them
		c.items[i].Quiet = false
	}
	c.mu.Unlock()
	testcheck.NoErr(t, svc.Reload(c.id))
	eventually(t, c, func() bool { return c.agent != nil && !c.busyLocked() })
	c.mu.Lock()
	first := c.items[0]
	c.mu.Unlock()
	if q := quietItems(c); !allQuiet(q, true) || first.Scheduled != "Inbox check" {
		t.Errorf("after the replay: quiet %v, first %+v", q, first)
	}
}

func TestQuietTurns(t *testing.T) {
	sched := model.Item{Kind: model.UserMessage, Scheduled: "Inbox check", Text: "Anything new?"}
	user := model.Item{Kind: model.UserMessage, Text: "Hello"}
	agent := func(text string) model.Item { return model.Item{Kind: model.AgentMessage, Text: text} }
	tool := model.Item{Kind: model.ToolCall, Title: "ls"}
	sub := model.Item{Kind: model.AgentMessage, Parent: "t1", Text: "Found two."}
	offer := model.Item{Kind: model.Notice, Status: model.NoticeMissedRun, Scheduled: "Morning prep", Text: "Morning prep did not run at 08:00. Run it now?"}
	retried := model.Item{Kind: model.Notice, Status: model.NoticeRetried, Text: "Retried"}
	cases := []struct {
		name  string
		items []model.Item
		quiet []bool
	}{
		{"tag after a tool", []model.Item{sched, tool, agent("<nushi-quiet/>")}, []bool{true, true, true}},
		{"a subagent's text is not the answer", []model.Item{sched, agent("<nushi-quiet/>"), sub}, []bool{true, true, true}},
		{"words and the tag", []model.Item{sched, agent("None. <nushi-quiet/>")}, []bool{false, false}},
		{"no answer", []model.Item{sched, tool}, []bool{false, false}},
		{"the user's turn", []model.Item{user, agent("<nushi-quiet/>")}, []bool{false, false}},
		{"a message steered in", []model.Item{sched, agent("Looking."), {Kind: model.UserMessage, Text: "And mail?", Steered: true}, agent("<nushi-quiet/>")}, []bool{false, false, false, false}},
		{"an offer after a quiet run", []model.Item{sched, agent("<nushi-quiet/>"), offer}, []bool{true, true, false}},
		{"an offer marked by an earlier copy", []model.Item{sched, agent("<nushi-quiet/>"), {Kind: model.Notice, Status: model.NoticeMissedRun, Quiet: true}}, []bool{true, true, false}},
		{"a retry in a quiet run", []model.Item{sched, retried, agent("<nushi-quiet/>")}, []bool{true, true, true}},
		{"a quiet run between talk", []model.Item{user, agent("Hi."), sched, agent("<nushi-quiet/>"), user, agent("Yes.")}, []bool{false, false, true, true, false, false}},
	}
	for _, tc := range cases {
		items := append([]model.Item(nil), tc.items...)
		markQuiet(items)
		for i, it := range items {
			if it.Quiet != tc.quiet[i] {
				t.Errorf("%s: item %d quiet %v", tc.name, i, it.Quiet)
			}
		}
	}
}

// quietRunWithOffer runs the Inbox check quietly with Morning prep
// already offered, and has the scheduler offer Morning prep again while
// the run's turn is going: the new offer replaces the old one, which came
// before the turn. It returns the run's outcome.
func quietRunWithOffer(t *testing.T) (*chat, model.ScheduledEnd) {
	t.Helper()
	svc, agent, c := newAssistant(t, Options{})
	testcheck.NoErr(t, svc.AddRunOffer(c.id, "morning-prep.md", "Morning prep", "Morning prep did not run at 08:00. Run it now?"))
	agent.updates = []acp.SessionUpdate{chunk("a1", "<nushi-quiet/>")}
	agent.gate = make(chan struct{})
	end, err := svc.PromptScheduled(t.Context(), c.id, "Inbox check", "Anything new in the inbox?", due)
	testcheck.NoErr(t, err)
	eventually(t, c, func() bool {
		return slices.ContainsFunc(c.items, func(it model.Item) bool { return it.Kind == model.AgentMessage })
	})
	testcheck.NoErr(t, svc.AddRunOffer(c.id, "morning-prep.md", "Morning prep", "Morning prep did not run at 09:00. Run it now?"))
	agent.release()
	e := scheduledEnd(t, end)
	idle(t, c)
	return c, e
}

// An offer replaced while a quiet run goes leaves the run quiet: the
// old offer's going doesn't move where the run's turn starts.
func TestAQuietRunStaysQuietWhenAnOfferIsReplaced(t *testing.T) {
	c, e := quietRunWithOffer(t)
	if !e.Quiet {
		t.Errorf("outcome %+v", e)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, it := range c.items {
		if it.Kind != model.Notice && !it.Quiet {
			t.Errorf("the run's %v %q shows", it.Kind, it.Text)
		}
	}
}

// An offer posted while a quiet run goes shows: the run's end marks its
// own items quiet, not the chat's notices.
func TestAnOfferPostedDuringAQuietRunShows(t *testing.T) {
	c, e := quietRunWithOffer(t)
	if !e.Quiet {
		t.Errorf("outcome %+v", e)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	offers := 0
	for _, it := range c.items {
		if it.Status == model.NoticeMissedRun {
			offers++
			if it.Quiet || it.Text != "Morning prep did not run at 09:00. Run it now?" {
				t.Errorf("offer %+v", it)
			}
		}
	}
	if offers != 1 {
		t.Errorf("%d offers", offers)
	}
}
