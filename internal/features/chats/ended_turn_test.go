package chats

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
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

// A server that runs on keeps no sender waiting, and beside it a watch that
// ended is told of once nothing more has for a while. Nothing holds the
// chats meanwhile but the server itself.
func TestNotifyBesideAServer(t *testing.T) {
	p, _ := workerPair(t, Options{})
	p.runs("serve")
	p.runs("push")
	p.ends(t)
	p.mustHear(t, "as the turn ends", "done+2")
	p.over(t, "push", "failed") // the checks did, not the agent
	p.goesOn(t)
	p.mustHear(t, "after the answer", "done+2")
	p.cb.mu.Lock()
	owes := p.cb.owesLocked(p.ca.id)
	p.cb.mu.Unlock()
	if owes {
		t.Error("the sender can't be archived while it may hear more")
	}
	p.cb.mu.Lock()
	p.cb.ended[0].moved = time.Now().Add(-lingerFor)
	p.cb.tellEndedLocked() // as each minute does
	left := len(p.cb.ended)
	p.cb.mu.Unlock()
	p.mustHear(t, "a while later", "done+2, done+1")
	if left != 0 {
		t.Errorf("%d still wait", left)
	}
	p.over(t, "serve", "completed")
	p.goesOn(t)
	p.mustHear(t, "after the server's end", "done+2, done+1")
	if ok, holding := p.svc.Rest(); !ok {
		t.Errorf("the restart waits for %q", holding)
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
	if e := p.cb.ended; len(e) != 1 || !e[0].moved.IsZero() || len(e[0].work) != 1 {
		t.Errorf("another's turn counted: %+v", e)
	}
	p.cb.mu.Unlock()
	p.over(t, "push", "completed")
	p.goesOn(t)
	p.mustHear(t, "after its own watch", "done, done+1, done")
}

// A sender that asks again meanwhile is told of each turn, and once more for
// all the work together.
func TestNotifyOnceMoreForTwoMessages(t *testing.T) {
	p, _ := workerPair(t, Options{})
	p.runs("push")
	p.ends(t)
	p.asks(t)
	p.runs("manual")
	p.ends(t)
	both := strings.Repeat("done+1, ", 2)
	p.mustHear(t, "both turns", strings.TrimSuffix(both, ", "))
	p.over(t, "manual", "completed")
	p.goesOn(t)
	p.mustHear(t, "with one more", strings.TrimSuffix(both, ", "))
	p.over(t, "push", "completed")
	p.goesOn(t)
	p.mustHear(t, "after them all", both+"done")
}

// The agent's own turn that fails is told of as a failure, at once.
func TestNotifyOfAFailedAnswer(t *testing.T) {
	p, _ := workerPair(t, Options{})
	p.runs("push")
	p.runs("manual")
	p.ends(t)
	p.over(t, "push", "completed")
	p.goes(t)
	p.cb.mu.Lock()
	p.cb.endOwnTurnLocked(model.TurnFailed, "Overloaded")
	p.cb.mu.Unlock()
	p.mustHear(t, "after it failed", "done+2, failed+1")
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
			return p.svc.StopBy(t.Context(), p.cb.id, tidy(true).From)
		}, "failed+1", "failed+1"},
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
// its turns too, and the sender hears once that turn is over.
func TestNotifyWaitsForABuiltInAgentsAnswer(t *testing.T) {
	_, a, c, _ := insideChat(t)
	call := model.Item{ID: "bake", Kind: model.ToolCall, Title: "Bake", Status: "completed", BackgroundCommand: &model.BackgroundCommand{ID: "bake", State: model.RunRunning, Started: time.Now()}}
	a.tell(model.CallChanged{Item: call})
	c.mu.Lock()
	c.ended = []*endedTurn{{to: "nobody", end: model.ChatEndedDone, told: true, work: []string{"bake"}}}
	c.mu.Unlock()
	waits := func(when string, want bool) {
		t.Helper()
		c.mu.Lock()
		defer c.mu.Unlock()
		if got := len(c.ended) == 1; got != want {
			t.Errorf("%s: it waits %v", when, got)
		}
	}
	call.BackgroundCommand = &model.BackgroundCommand{ID: "bake", State: model.RunDone}
	a.tell(model.CallChanged{Item: call})
	waits("after its end", true)
	a.tell(model.TurnStarted{Shown: true})
	waits("during the answer", true)
	a.tell(model.TurnEnded{Went: &model.TurnWent{End: model.TurnDone}})
	waits("after the answer", false)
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
