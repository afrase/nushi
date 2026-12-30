package chats

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	"github.com/afrase/claude-acp-go/claudeacp"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// workerPair is newChatPair with Claude's session in cb, whose waits for an
// answer to an ended task are held in the quiets, and cb's turn running on
// a message of ca's that asked to be told (notify), at hop 9: the last the
// tools let through.
func workerPair(t *testing.T, o Options) (chatPair, *quiets) {
	t.Helper()
	q := &quiets{}
	o.Timing.AnswerAfter = q.after
	p := newChatPair(t, o)
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &p.b.session))
	p.asks(t)
	return p, q
}

// asks has ca send cb a message that asks to be told, and waits for its turn
// to run until ends.
func (p chatPair) asks(t *testing.T) {
	t.Helper()
	p.b.mu.Lock()
	p.b.gate = make(chan struct{})
	p.b.mu.Unlock()
	run := p.from(true)
	run.Hop = 9
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, run, "Merge once the checks pass, then report.")
	testcheck.NoErr(t, err)
	eventually(t, p.cb, func() bool { return p.cb.turnRun != nil })
}

// ends lets cb's turn end.
func (p chatPair) ends(t *testing.T) {
	t.Helper()
	p.b.release()
	idle(t, p.cb)
}

// heard is the ended turns ca was told of, once none is on its way: each
// one's end, and how many commands ran on.
func (p chatPair) heard(t *testing.T) string {
	t.Helper()
	eventually(t, p.cb, func() bool { return p.cb.telling == 0 })
	idle(t, p.ca)
	p.ca.mu.Lock()
	defer p.ca.mu.Unlock()
	var out []string
	for _, l := range endedLabels(p.ca) {
		s := l.Ended
		if l.Background > 0 {
			s += "+" + strconv.Itoa(l.Background)
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

// mustHear says what ca was told so far.
func (p chatPair) mustHear(t *testing.T, when, want string) {
	t.Helper()
	if got := p.heard(t); got != want {
		t.Errorf("%s: told %q, want %q", when, got, want)
	}
}

// runs leaves a background command of cb's running, as call.
func (p chatPair) runs(call string) {
	p.cb.mu.Lock()
	defer p.cb.mu.Unlock()
	p.cb.addLocked(model.Item{ID: call, Kind: model.ToolCall, Tool: "Bash", Title: call, Status: "completed",
		BackgroundCommand: &model.BackgroundCommand{ID: "b" + call, State: model.RunRunning, Started: time.Now()}})
}

// over has Claude say cb's background command call ended so.
func (p chatPair) over(t *testing.T, call, status string) {
	t.Helper()
	feed(p.cb, updatesOf(t, `{"sessionId":"s1","update":{"sessionUpdate":"tool_call_update","toolCallId":"`+call+
		`","_meta":{"claudeCode":{"toolName":"Bash","task":{"id":"b`+call+`","type":"local_bash","status":"`+status+`"}}}}}`))
}

// goesOn runs a turn of cb's own that leaves launches running.
func (p chatPair) goesOn(t *testing.T, launches ...string) {
	t.Helper()
	p.goes(t, launches...)
	feed(p.cb, []acp.SessionNotification{ownUsage(t)})
}

// goes is goesOn with the turn still running.
func (p chatPair) goes(t *testing.T, launches ...string) {
	t.Helper()
	send(p.cb, chunk("m-own-"+strings.Join(launches, "-")+time.Now().String(), "Going on."))
	if !ownTurnOf(p.cb) {
		t.Fatal("no turn of the agent's own began")
	}
	for _, call := range launches {
		p.runs(call)
	}
}

// watches is monitorCall with what its answer says of its end.
func watches(t *testing.T, says string) []acp.SessionNotification {
	t.Helper()
	notes := monitorCall(t)
	notes[3] = updatesOf(t, `{"sessionId":"s1","update":{"sessionUpdate":"tool_call_update","toolCallId":"toolu_watch",
		"_meta":{"claudeCode":{"toolName":"Monitor","toolResponse":{"taskId":"bwatch42"`+says+`}}}}}`)[0]
	return notes
}

// A Monitor with a timeout ends by itself, so the sender hears once: when it
// has ended and the agent's own turn on that has.
func TestNotifyWaitsForAMonitorWithATimeout(t *testing.T) {
	p, _ := workerPair(t, Options{})
	feed(p.cb, monitorCall(t))
	p.ends(t)
	p.mustHear(t, "while it watches", "")
	feed(p.cb, []acp.SessionNotification{monitorTask(t, "completed")})
	p.mustHear(t, "before the answer", "")
	p.goes(t)
	p.mustHear(t, "during the answer", "")
	feed(p.cb, []acp.SessionNotification{ownUsage(t)})
	p.mustHear(t, "after the answer", "done")
	p.goesOn(t)
	p.mustHear(t, "after another turn of its own", "done")
}

// One that runs on past its timeout is taken for one that may never end.
func TestNotifyWaitsNoLongerThanTheTimeout(t *testing.T) {
	p, _ := workerPair(t, Options{})
	feed(p.cb, monitorCall(t))
	p.ends(t)
	p.mustHear(t, "while it watches", "")
	p.cb.mu.Lock()
	sh := *p.cb.itemLocked("toolu_watch").BackgroundCommand
	sh.Started = time.Now().Add(-7 * time.Minute) // of five
	p.cb.itemLocked("toolu_watch").BackgroundCommand = &sh
	p.cb.tellEndedLocked() // as each minute does
	p.cb.mu.Unlock()
	p.mustHear(t, "past its timeout", "done+1")
}

// A Monitor that doesn't say it ends is told of at once, as a command is,
// and once more when its work is done.
func TestNotifyTwiceForAMonitorWithNoEndTold(t *testing.T) {
	for name, says := range map[string]string{"nothing said": "", "a timeout alone": `,"timeoutMs":300000`,
		"no timeout": `,"persistent":false`, "a zero one": `,"persistent":false,"timeoutMs":0`, "persistent": `,"persistent":true,"timeoutMs":300000`} {
		t.Run(name, func(t *testing.T) {
			p, _ := workerPair(t, Options{})
			feed(p.cb, watches(t, says))
			p.ends(t)
			p.mustHear(t, "while it watches", "done+1")
			p.goesOn(t) // on an event of its
			p.mustHear(t, "after an event", "done+1")
			feed(p.cb, []acp.SessionNotification{monitorTask(t, "completed")})
			p.mustHear(t, "before the answer", "done+1")
			p.goesOn(t)
			p.mustHear(t, "after the answer", "done+1, done")
		})
	}
}

// A Monitor whose answer starts two watches of its own, side by side: the
// sender, asleep between its turns, hears of what it waits for next and then
// of the end of it all, at the hop of its own turn. The worker stays at its
// own, where a chat_send of its is refused.
func TestNotifyThroughAChainOfWatches(t *testing.T) {
	for _, first := range []string{`,"persistent":false,"timeoutMs":3600000`, `,"persistent":true`, ""} {
		p, _ := workerPair(t, Options{})
		sleep := func() {
			t.Helper()
			idle(t, p.ca)
			testcheck.NoErr(t, p.svc.Sleep(p.ca.id))
		}
		bounded := strings.Contains(first, "false")
		feed(p.cb, watches(t, first))
		sleep()
		p.ends(t)
		told := "done+1"
		if bounded {
			told = ""
		}
		p.mustHear(t, first+": while it watches", told)
		if !bounded {
			sleep()
		}
		feed(p.cb, []acp.SessionNotification{monitorTask(t, "completed")})
		p.goesOn(t, "push", "manual")
		if bounded {
			told = "done+2"
		}
		p.mustHear(t, first+": with two more", told)
		if bounded {
			sleep()
		}
		p.over(t, "push", "completed")
		p.goesOn(t)
		p.mustHear(t, first+": with one more", told)
		p.over(t, "manual", "completed")
		p.goes(t)
		if hop, _ := p.svc.Chain(p.cb.id, false); hop != 9 {
			t.Errorf("the worker's own turn is at hop %d, want 9", hop)
		}
		feed(p.cb, []acp.SessionNotification{ownUsage(t)})
		p.mustHear(t, first+": after them all", told+", done")
		p.ca.mu.Lock()
		if p.ca.chain.hop != 8 {
			t.Errorf("the sender is at hop %d, want its 8", p.ca.chain.hop)
		}
		p.ca.mu.Unlock()
		p.goesOn(t, "later")
		p.over(t, "later", "completed")
		p.goesOn(t)
		p.mustHear(t, first+": after what isn't its", told+", done")
	}
}

// Beside a server that runs on, the sender hears once, and nothing holds the
// chats but the server itself. It hears the end of the rest once the server's
// has come too, by itself or as the user stops it.
func TestNotifyBesideAServer(t *testing.T) {
	for _, stopped := range []bool{false, true} {
		p, _ := workerPair(t, Options{})
		p.b.answers = map[string]string{claudeacp.StopTaskMethod: "{}"}
		p.runs("serve")
		p.runs("push")
		p.ends(t)
		p.mustHear(t, "as the turn ends", "done+2")
		p.over(t, "push", "failed") // the checks did, not the agent
		p.goesOn(t)
		p.cb.mu.Lock()
		sh := *p.cb.itemLocked("serve").BackgroundCommand
		sh.Started = time.Now().Add(-26 * time.Hour)
		p.cb.itemLocked("serve").BackgroundCommand = &sh
		p.cb.tellEndedLocked() // as each minute does
		if p.cb.owesLocked(p.ca.id) {
			t.Error("the sender can't be archived while it may hear more")
		}
		if !p.cb.quietBesidesBackgroundLocked() || p.ca.holdsRestartLocked() {
			t.Error("more than the server holds the chats")
		}
		p.cb.mu.Unlock()
		p.mustHear(t, "a day later", "done+2")
		if stopped {
			testcheck.NoErr(t, p.svc.StopTask(t.Context(), p.cb.id, "serve"))
			p.over(t, "serve", "killed")
		} else {
			p.over(t, "serve", "completed")
			p.goesOn(t)
		}
		p.mustHear(t, "after the server's end", "done+2, done")
		if ok, holding := p.svc.Rest(); !ok {
			t.Errorf("the restart waits for %q", holding)
		}
	}
}

// What ran before the turn is none of its work: not counted, not waited
// for, and its end and the agent's answer to it tell nobody.
func TestNotifyLeavesOutWhatRanBefore(t *testing.T) {
	p, _ := workerPair(t, Options{})
	p.ends(t)
	p.mustHear(t, "the first turn", "done")
	p.runs("serve")
	feed(p.cb, monitorCall(t))
	p.asks(t)
	p.runs("push")
	p.ends(t)
	p.mustHear(t, "the second", "done, done+1")
	p.over(t, "serve", "failed")
	p.goesOn(t, "serve2")
	p.mustHear(t, "after the server went", "done, done+1")
	p.goesOn(t) // on an event of the Monitor's, or on what else runs
	p.cb.mu.Lock()
	if e := p.cb.ended; len(e) != 1 || e[0].went || len(e[0].work) != 1 {
		t.Errorf("another's turn counted: %+v", e)
	}
	p.cb.mu.Unlock()
	p.over(t, "push", "completed")
	p.goesOn(t)
	p.mustHear(t, "after its own watch", "done, done+1, done")
}

// A sender that asks again meanwhile is told of each turn, with all that runs
// of both, and of the end of each: in one note where they end alike together.
func TestNotifyOfTwoMessages(t *testing.T) {
	two := func(t *testing.T) (chatPair, string) {
		t.Helper()
		p, _ := workerPair(t, Options{})
		p.runs("push")
		p.ends(t)
		p.asks(t)
		p.runs("manual")
		p.ends(t)
		p.mustHear(t, "both turns", "done+1, done+2")
		return p, "done+1, done+2"
	}
	t.Run("one after the other", func(t *testing.T) {
		p, told := two(t)
		p.over(t, "manual", "completed")
		p.goesOn(t)
		p.mustHear(t, "the second's end", told+", done+1")
		p.over(t, "push", "completed")
		p.goesOn(t)
		p.mustHear(t, "the first's", told+", done+1, done")
	})
	t.Run("together", func(t *testing.T) {
		p, told := two(t)
		p.over(t, "manual", "completed")
		p.over(t, "push", "completed")
		p.goesOn(t)
		p.mustHear(t, "after both", told+", done")
	})
	t.Run("of two chats", func(t *testing.T) {
		p, _ := workerPair(t, Options{})
		id, err := p.svc.StartOn(t.Context(), "a", t.TempDir(), StartOptions{})
		testcheck.NoErr(t, err)
		other := p
		other.ca = p.svc.opened(id)
		p.runs("push")
		p.ends(t)
		p.mustHear(t, "the first turn", "done+1")
		other.asks(t)
		p.runs("manual")
		p.ends(t)
		other.mustHear(t, "the other's turn", "done+1")
		p.over(t, "manual", "completed")
		p.over(t, "push", "completed")
		p.goesOn(t)
		p.mustHear(t, "after both", "done+1, done")
		other.mustHear(t, "after both, the other", "done+1, done")
	})
	t.Run("one failed", func(t *testing.T) {
		p, told := two(t)
		p.over(t, "manual", "completed")
		p.goes(t)
		p.over(t, "push", "completed")
		p.errs()
		p.mustHear(t, "the other unanswered", told)
		p.goesOn(t)
		p.mustHear(t, "after both", told+", done, failed")
	})
}

// errs ends the turn cb's agent runs by itself with an error.
func (p chatPair) errs() {
	p.cb.mu.Lock()
	defer p.cb.mu.Unlock()
	p.cb.endOwnTurnLocked(model.TurnFailed, "Overloaded")
}

// An answer that fails is told of with the end of all the work, which a later one
// that is done doesn't undo.
func TestNotifyOfAFailedAnswer(t *testing.T) {
	for _, says := range []string{"", `,"persistent":false,"timeoutMs":300000`} {
		p, _ := workerPair(t, Options{})
		feed(p.cb, watches(t, says))
		if says == "" {
			p.runs("push")
		}
		p.ends(t)
		told := p.heard(t)
		if says == "" {
			p.over(t, "push", "completed")
		} // else on an event of the watch's
		p.goes(t)
		p.errs()
		p.mustHear(t, "after it failed", told)
		feed(p.cb, []acp.SessionNotification{monitorTask(t, "completed")})
		p.goesOn(t)
		p.mustHear(t, "after the rest", strings.TrimPrefix(told+", failed", ", "))
	}
}

// Nor does the user's stop of what is left after a failure.
func TestNotifyOfAFailureThenAStop(t *testing.T) {
	p, _ := workerPair(t, Options{})
	p.b.answers = map[string]string{claudeacp.StopTaskMethod: "{}"}
	feed(p.cb, watches(t, ""))
	p.ends(t)
	p.goes(t)
	p.errs()
	testcheck.NoErr(t, p.svc.StopTask(t.Context(), p.cb.id, "toolu_watch"))
	feed(p.cb, []acp.SessionNotification{monitorTask(t, "killed"), monitorTask(t, "stopped")})
	p.mustHear(t, "stopped", "done+1, failed")
}

// A watch's line starts a turn that starts two more, and the watch ends during
// that turn: they are the message's work all the same, beside a server of before,
// and the sender, asleep, hears of the true end.
func TestNotifyOfWatchesAWatchStarts(t *testing.T) {
	for _, says := range []string{"", `,"persistent":false,"timeoutMs":300000`} {
		p, _ := workerPair(t, Options{})
		p.ends(t)
		p.mustHear(t, "the first turn", "done")
		p.runs("serve")
		p.asks(t)
		feed(p.cb, watches(t, says))
		p.ends(t)
		told := p.heard(t)
		testcheck.NoErr(t, p.svc.Sleep(p.ca.id))
		p.goes(t, "push", "manual")
		feed(p.cb, []acp.SessionNotification{monitorTask(t, "completed"), ownUsage(t)})
		if got := p.heard(t); got != told {
			t.Errorf("before the watch's end is answered: told %q, want %q", got, told)
		}
		p.goesOn(t)
		if says != "" {
			told += ", done+2"
		}
		p.mustHear(t, "with two more", told)
		if says != "" { // else it sleeps on
			testcheck.NoErr(t, p.svc.Sleep(p.ca.id))
		}
		p.over(t, "push", "completed")
		p.goesOn(t)
		p.over(t, "manual", "completed")
		p.goesOn(t)
		p.mustHear(t, "after them all", told+", done")
	}
}

// A turn that nothing says whose it is, with another's watch running too, is
// nobody's; with only the sender's it is on each message with one.
func TestNotifyOfATurnThatMayBeAnothers(t *testing.T) {
	for _, others := range []bool{true, false} {
		p, _ := workerPair(t, Options{})
		watch := func(call string) {
			p.runs(call)
			p.cb.mu.Lock()
			p.cb.itemLocked(call).TaskEvents = true
			p.cb.mu.Unlock()
		}
		if !others {
			watch("logs")
		}
		p.ends(t)
		was := p.heard(t)
		if others {
			watch("logs") // the user's
		}
		p.asks(t)
		watch("push")
		p.ends(t)
		told, want := was+", done+1", 1
		if !others {
			told, want = was+", done+2", 2
		}
		p.mustHear(t, "as the turn ends", told)
		p.goesOn(t, "more")
		p.cb.mu.Lock()
		for _, e := range p.cb.ended {
			if len(e.work) != want {
				t.Errorf("another's %v: its work is %q, want %d", others, e.work, want)
			}
		}
		p.cb.mu.Unlock()
	}
}

// Two watches that end more than an hour apart, on a clock of the test's: the
// sender, asleep, wakes at the end of the second, at the hop of its own turn,
// and hears nothing in between.
func TestNotifyOfWatchesHoursApart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newChatPair(t, Options{})
		defer p.svc.Close()
		testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &p.b.session))
		p.asks(t)
		p.runs("push")
		p.runs("manual")
		p.ends(t)
		p.mustHear(t, "as the turn ends", "done+2")
		testcheck.NoErr(t, p.svc.Sleep(p.ca.id))
		time.Sleep(12 * time.Minute)
		p.over(t, "push", "completed")
		p.goesOn(t)
		time.Sleep(97 * time.Minute)
		p.ca.mu.Lock()
		if p.ca.agent != nil || len(endedLabels(p.ca)) != 1 {
			t.Error("the sender woke with one still running")
		}
		p.ca.mu.Unlock()
		p.over(t, "manual", "completed")
		time.Sleep(2 * time.Second) // the model starts
		p.goesOn(t)
		p.mustHear(t, "after both", "done+2, done")
		p.ca.mu.Lock()
		defer p.ca.mu.Unlock()
		if p.ca.agent == nil || p.ca.chain.hop != 8 {
			t.Errorf("the sender is at hop %d, awake %v, want its 8", p.ca.chain.hop, p.ca.agent != nil)
		}
	})
}

// A task that ends as the agent takes the last step of a turn gets a turn of its
// own after it, however long that step takes: the sender hears after that one.
func TestNotifyWaitsForAnEndDuringATurn(t *testing.T) {
	p, q := workerPair(t, Options{})
	p.runs("lint")
	p.over(t, "lint", "completed")
	if n := q.pass(); n != 0 {
		t.Errorf("%d waits for an answer run during the turn", n)
	}
	p.ends(t)
	p.mustHear(t, "after the message's turn", "")
	p.goes(t, "push")
	p.over(t, "push", "completed")
	q.pass()
	feed(p.cb, []acp.SessionNotification{ownUsage(t)})
	p.mustHear(t, "after the first answer", "")
	if n := q.pass(); n != 1 { // it was in that turn already
		t.Errorf("%d waits for an answer passed, want 1", n)
	}
	p.mustHear(t, "with no other", "done")
	p.cb.mu.Lock()
	defer p.cb.mu.Unlock()
	if !p.cb.quietLocked() {
		t.Error("the chat isn't quiet")
	}
}

// A workflow's end is answered as a command's is: where another chat waits to
// hear, during the message's turn or after it, the chat waits for that.
func TestNotifyWaitsForAWorkflowsAnswer(t *testing.T) {
	for _, tc := range []struct {
		name          string
		after, off    bool
		runs, answers bool
	}{
		{name: "during the turn", answers: true},
		{name: "during it, switched off", off: true},
		{name: "after it, with more to hear", after: true, runs: true, answers: true},
		{name: "after it, all told", after: true},
	} {
		var off atomic.Bool
		p, _ := workerPair(t, Options{ChatMessages: func() bool { return !off.Load() }})
		if tc.runs {
			p.runs("push")
		}
		if tc.after {
			p.ends(t)
			p.heard(t)
		}
		off.Store(tc.off)
		p.cb.mu.Lock()
		p.cb.applyLocked(model.TaskTold{Call: "bake", Task: model.TaskUpdate{ID: "w1", Of: model.TaskWorkflow, State: model.RunDone}})
		if got := p.cb.answeringLocked(); got != tc.answers {
			t.Errorf("%s: the answer is waited for %v", tc.name, got)
		}
		p.cb.mu.Unlock()
		if !tc.after {
			p.ends(t)
			p.mustHear(t, tc.name, "")
		}
	}
}

// The second note can be due before the first has arrived, and comes after it,
// or not at all where the first was refused or the setting is off.
func TestNotifyInOrder(t *testing.T) {
	for _, tc := range []struct {
		name string
		cut  func(p chatPair, refuse *atomic.Bool)
		want string
	}{
		{"taken", func(chatPair, *atomic.Bool) {}, "done+1, done"},
		{"refused", func(_ chatPair, refuse *atomic.Bool) { refuse.Store(true) }, ""}, // the first alone
		{"switched off", func(p chatPair, _ *atomic.Bool) {
			p.cb.mu.Lock()
			defer p.cb.mu.Unlock()
			p.cb.dropEndedLocked()
		}, "done+1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var refuse atomic.Bool
			p, _ := workerPair(t, Options{ChatMessages: func() bool { return !refuse.CompareAndSwap(true, false) }})
			p.runs("lint")
			p.ca.mu.Lock() // the first can't arrive
			p.b.release()
			eventually(t, p.cb, func() bool { return p.cb.telling == 1 })
			p.over(t, "lint", "completed")
			p.goesOn(t)
			eventually(t, p.cb, func() bool { return p.cb.telling == 2 && len(p.cb.words[p.ca.id]) == 2 })
			tc.cut(p, &refuse)
			p.ca.mu.Unlock()
			p.mustHear(t, "both ended", tc.want)
			p.cb.mu.Lock()
			defer p.cb.mu.Unlock()
			if len(p.cb.ended)+len(p.cb.words) != 0 {
				t.Errorf("%d wait and %d are on their way", len(p.cb.ended), len(p.cb.words))
			}
		})
	}
}

// A command whose end the agent never answers is told of once the answer's
// quiet has passed, as a subagent's is.
func TestNotifyWhenNoAnswerComes(t *testing.T) {
	p, q := workerPair(t, Options{})
	p.runs("push")
	p.ends(t)
	p.over(t, "push", "completed")
	p.mustHear(t, "ended", "done+1")
	if n := q.pass(); n != 1 {
		t.Fatalf("%d waits for an answer passed, want 1", n)
	}
	p.mustHear(t, "with no answer", "done+1, done")
}

// How the work ends when it isn't by itself. The user's stops and archive
// tell nothing more; an agent's stop or archive, and an agent that quits, tell
// that it failed, but not the chat that did it.
func TestNotifyOfWorkCutShort(t *testing.T) {
	self := func(p chatPair) model.FromChat { return model.FromChat{ID: p.ca.id, Title: "Checkout rework"} }
	for _, tc := range []struct {
		name string
		cut  func(t *testing.T, p chatPair) error
		// more is what the sender told once hears then, and held what one
		// that waits for a Monitor does.
		more, held string
	}{
		{"the user stops the answer", func(t *testing.T, p chatPair) error {
			t.Helper()
			p.goes(t)
			_, err := p.svc.Stop(t.Context(), p.cb.id, false)
			return err
		}, "", ""},
		{"an agent stops the answer", func(t *testing.T, p chatPair) error {
			t.Helper()
			p.goes(t)
			err := p.svc.StopBy(t.Context(), p.cb.id, tidy(true).From)
			feed(p.cb, []acp.SessionNotification{monitorTask(t, "completed")})
			return err
		}, "failed", "failed"},
		{"the sender stops the answer", func(t *testing.T, p chatPair) error {
			t.Helper()
			p.goes(t)
			return p.svc.StopBy(t.Context(), p.cb.id, self(p))
		}, "", ""},
		{"the user stops the command", func(t *testing.T, p chatPair) error {
			t.Helper()
			err := p.svc.StopTask(t.Context(), p.cb.id, "toolu_watch")
			feed(p.cb, []acp.SessionNotification{monitorTask(t, "killed"), monitorTask(t, "stopped")})
			return err
		}, "", "done"},
		{"the user stops the command after an event of its", func(t *testing.T, p chatPair) error {
			t.Helper()
			p.goesOn(t)
			err := p.svc.StopTask(t.Context(), p.cb.id, "toolu_watch")
			feed(p.cb, []acp.SessionNotification{monitorTask(t, "killed"), monitorTask(t, "stopped")})
			return err
		}, "", "done"},
		{"the user archives it", func(t *testing.T, p chatPair) error {
			t.Helper()
			return p.svc.Archive(p.cb.id, true)
		}, "", ""},
		{"an agent archives it", func(t *testing.T, p chatPair) error {
			t.Helper()
			return p.svc.ArchiveBy(p.cb.id, tidy(true))
		}, "failed", "failed"},
		{"the sender archives it", func(t *testing.T, p chatPair) error {
			t.Helper()
			return p.svc.ArchiveBy(p.cb.id, model.ByAgent{From: self(p), Stop: true})
		}, "", ""},
		{"the user puts it to sleep", func(t *testing.T, p chatPair) error {
			t.Helper()
			return p.svc.Sleep(p.cb.id)
		}, "", "failed"},
		{"its agent quits", func(t *testing.T, p chatPair) error {
			t.Helper()
			p.b.quit()
			eventually(t, p.cb, func() bool { return p.cb.agent == nil })
			return nil
		}, "failed", "failed"},
		{"its agent quits as it answers", func(t *testing.T, p chatPair) error {
			t.Helper()
			p.goes(t, "push")
			p.b.quit()
			eventually(t, p.cb, func() bool { return p.cb.agent == nil })
			return nil
		}, "failed", "failed"},
	} {
		for _, held := range []bool{false, true} {
			p, q := workerPair(t, Options{})
			p.b.answers = map[string]string{claudeacp.StopTaskMethod: "{}"}
			says, want := "", strings.TrimSuffix("done+1, "+tc.more, ", ")
			if held {
				says, want = `,"persistent":false,"timeoutMs":300000`, tc.held
			}
			feed(p.cb, watches(t, says))
			p.ends(t)
			p.heard(t)
			testcheck.NoErr(t, tc.cut(t, p))
			q.pass()
			p.mustHear(t, tc.name, want)
			p.cb.mu.Lock()
			if len(p.cb.ended) != 0 {
				t.Errorf("%s: %+v still wait", tc.name, p.cb.ended[0])
			}
			p.cb.mu.Unlock()
		}
	}
}

// A worker that sleeps and wakes once its work was told tells nothing again.
func TestNotifyNothingAgainAfterAReopen(t *testing.T) {
	p, _ := workerPair(t, Options{})
	p.runs("push")
	p.ends(t)
	p.over(t, "push", "completed")
	p.goesOn(t)
	p.mustHear(t, "after the answer", "done+1, done")
	testcheck.NoErr(t, p.svc.Sleep(p.cb.id))
	testcheck.NoErr(t, p.svc.Wake(p.cb.id))
	eventually(t, p.cb, func() bool { return p.cb.agent != nil && !p.cb.busyLocked() })
	p.mustHear(t, "after a reopen", "done+1, done")
}

// The switch off drops what is still to be told, for good.
func TestNotifyNothingOnceSwitchedOff(t *testing.T) {
	for _, says := range []string{"", `,"persistent":false,"timeoutMs":300000`} {
		var off atomic.Bool
		p, _ := workerPair(t, Options{ChatMessages: func() bool { return !off.Load() }})
		feed(p.cb, watches(t, says))
		p.ends(t)
		was := p.heard(t)
		off.Store(true)
		p.svc.DropChatMessages()
		off.Store(false)
		feed(p.cb, []acp.SessionNotification{monitorTask(t, "completed")})
		p.goesOn(t)
		p.mustHear(t, "on again", was)
	}
}

// A sender that takes no message as the turn ends, stopped by its user,
// isn't told later either.
func TestNotifyNothingMoreOnceRefused(t *testing.T) {
	p, _ := workerPair(t, Options{})
	p.a.gate = make(chan struct{})
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.ca.id, model.Message{Text: "Bake"}, SendIdle))
	eventually(t, p.ca, func() bool { return !p.ca.started.IsZero() })
	_, err := p.svc.Stop(t.Context(), p.ca.id, false)
	testcheck.NoErr(t, err)
	p.runs("push")
	p.ends(t)
	p.mustHear(t, "stopped", "")
	p.a.mu.Lock()
	p.a.gate = nil
	p.a.mu.Unlock()
	turn(t, p.svc, p.ca, "Go on")
	p.over(t, "push", "completed")
	p.goesOn(t)
	p.mustHear(t, "after its user went on", "")
}

// An agent in the daemon's own process answers a command that ended between
// its turns, or during one, too, and the sender hears once that turn is over. One
// nobody waits to hear of holds nothing.
func TestNotifyWaitsForABuiltInAgentsAnswer(t *testing.T) {
	for _, tc := range []struct {
		name          string
		ended         []*endedTurn
		during, holds bool
	}{
		{"between turns", []*endedTurn{{to: "nobody", end: model.ChatEndedDone, told: true, work: []string{"bake"}}}, false, true},
		{"during a turn", []*endedTurn{{to: "nobody", end: model.ChatEndedDone, told: true, work: []string{"bake"}}}, true, true},
		{"another's", []*endedTurn{{to: "nobody", end: model.ChatEndedDone, told: true, work: []string{"serve"}}}, false, false},
		{"nobody asked", nil, false, false},
		{"nobody asked, during a turn", nil, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, a, c, _ := insideChat(t)
			call := func(id string, state model.RunState) {
				a.tell(model.CallChanged{Item: model.Item{ID: id, Kind: model.ToolCall, Title: id, Status: "completed", BackgroundCommand: &model.BackgroundCommand{ID: id, State: state, Started: time.Now()}}})
			}
			call("serve", model.RunRunning)
			call("bake", model.RunRunning)
			c.mu.Lock()
			c.ended = tc.ended
			c.mu.Unlock()
			waits := func(when string, held bool) {
				t.Helper()
				c.mu.Lock()
				defer c.mu.Unlock()
				if got := c.answeringLocked(); got != held {
					t.Errorf("%s: it waits for an answer %v", when, got)
				}
				if len(c.ended) != len(tc.ended) {
					t.Errorf("%s: %d ended turns wait, want %d", when, len(c.ended), len(tc.ended))
				}
			}
			began := model.TurnStarted{Shown: true}
			over := model.TurnEnded{Went: &model.TurnWent{End: model.TurnDone}}
			if tc.during {
				a.tell(began)
				call("bake", model.RunDone)
				a.tell(over)
			} else {
				call("bake", model.RunDone)
			}
			waits("after its end", tc.holds)
			a.tell(began)
			waits("during the answer", false)
			if tc.holds {
				tc.ended = nil
			}
			a.tell(over)
			waits("after the answer", false)
		})
	}
}

// The note says how many commands run on, and reads back so.
func TestTheEndedNoteSaysWhatRunsOn(t *testing.T) {
	f := model.FromChat{ID: "c1", Title: "Price labels", Ended: model.ChatEndedDone, Background: 2}
	tag := fromNote(f)
	if want := `<nushi-chat-ended id="c1" title="Price labels" end="done" background="2"/>`; tag != want {
		t.Errorf("note = %s", tag)
	}
	if got := fromChat(tag); got == nil || *got != f {
		t.Errorf("read back as %+v", got)
	}
}
