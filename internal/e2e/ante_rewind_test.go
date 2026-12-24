package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// A message sent while Ante works is steered into the turn as a tool call
// ends, and Ante can't go back into a turn: what Nushi shows of a chat and
// what Ante keeps of it must stay the same whatever a rewind is asked to.

const (
	cantGoBack = "Ante can only go back to the start of a turn"
	takenBack  = "Your message is back in the box to edit; the agent still has it in its history."
)

// anteTurn is a chat on the fake Ante with a turn that says "Looking.",
// writes a file, and then goes step by step (antetest's steps), queued the
// messages waiting for its call's end.
type anteTurn struct {
	*app
	d       *daemon
	id      string
	dataDir string
	steps   chan string
}

func startAnteTurn(t *testing.T, prompt string, queued ...string) *anteTurn {
	t.Helper()
	dataDir := t.TempDir()
	steps := make(chan string)
	anteStores(dataDir).Waiting = steps
	d := startDaemon(t, dataDir, &acptest.History{})
	x := &anteTurn{app: open(t, d), d: d, dataDir: dataDir, steps: steps}
	x.id = x.start(&nushiv1.StartChatRequest{Agent: "ante", Folder: t.TempDir()})
	x.send(x.id, prompt)
	perm := x.waitFor("the permission", pendingPermission).GetItem().Item
	for _, text := range queued {
		must(x.c.SendPrompt(t.Context(), connect.NewRequest(&nushiv1.SendPromptRequest{ChatId: x.id, Text: text, Queue: true})))
	}
	must(x.c.AnswerPermission(t.Context(), connect.NewRequest(&nushiv1.AnswerPermissionRequest{ChatId: x.id, ItemId: perm.Id, OptionId: "allow_once"})))
	return x
}

// shows waits for a message with text.
func (x *anteTurn) shows(text string) {
	x.t.Helper()
	x.waitFor(text, func(e *nushiv1.EventsResponse) bool { return e.GetItem().GetItem().GetText() == text })
}

// item is the id of the last message with text.
func (x *anteTurn) item(text string) string {
	x.t.Helper()
	items := x.get(x.id).Items
	for _, it := range slices.Backward(items) {
		if it.Text == text {
			return it.Id
		}
	}
	x.t.Fatalf("no message %q in:\n%s", text, transcript(items))
	return ""
}

func (x *anteTurn) rewind(text string) error {
	x.t.Helper()
	_, err := x.c.RewindChat(x.t.Context(), connect.NewRequest(&nushiv1.RewindChatRequest{ChatId: x.id, ItemId: x.item(text)}))
	return err
}

// kept is Ante's own log of the chat's session.
func (x *anteTurn) kept() string {
	x.t.Helper()
	b, err := os.ReadFile(filepath.Join(x.dataDir, "ante", "sessions", x.get(x.id).Chat.SessionId, "events.jsonl"))
	if err != nil {
		x.t.Fatal(err)
	}
	return string(b)
}

// onEach runs check on x's chat as it is, then after it slept, then after
// a daemon's restart.
func (x *anteTurn) onEach(check func(when string)) {
	x.t.Helper()
	check("live")
	must(x.c.SleepChat(x.t.Context(), connect.NewRequest(&nushiv1.SleepChatRequest{ChatId: x.id})))
	check("after a sleep")
	x.app = x.d.reopen(x.t)
	x.follow(x.id, x.get(x.id))
	check("after a restart")
}

// A rewind to a steered message, and a fork before it, are refused, saying
// so, and change nothing: also when the message was sent into a text under
// way, which Ante's log has after it, and also once the bridge has the
// session from that log alone. The message that started the turn rewinds.
func TestAnAnteRewindToASteeredMessageIsRefused(t *testing.T) {
	x := startAnteTurn(t, "look, then write and wait, in steps", "see this", "turn left")
	x.shows("see this")
	<-x.steps // its text begins
	x.shows("Slow")
	<-x.steps // the host reads "see this", so "turn left" goes, into the text
	<-x.steps
	<-x.steps
	x.waitFor("the turn's end", turnEnded(x.id))
	if got := transcript(x.get(x.id).Items); !strings.HasSuffix(got, "\nUSER_MESSAGE:see this:\nAGENT_MESSAGE:Slowly.:\nUSER_MESSAGE:turn left:\nAGENT_MESSAGE:Steered: see this, turn left:") {
		t.Fatalf("the messages weren't steered in around the text:\n%s", got)
	}
	x.onEach(func(when string) {
		want := transcript(x.get(x.id).Items)
		for _, text := range []string{"see this", "turn left"} {
			if err := x.rewind(text); err == nil || !strings.Contains(err.Error(), cantGoBack) {
				t.Errorf("%s: the rewind to %q: %v, want it refused", when, text, err)
			}
		}
		for _, text := range []string{"Looking.", "Slowly."} {
			if _, err := x.c.ForkAsChat(t.Context(), connect.NewRequest(&nushiv1.ForkAsChatRequest{ChatId: x.id, ItemId: x.item(text)})); err == nil || !strings.Contains(err.Error(), cantGoBack) {
				t.Errorf("%s: the fork at %q: %v, want it refused", when, text, err)
			}
		}
		if got := transcript(x.get(x.id).Items); !strings.HasPrefix(got, want) {
			t.Errorf("%s: after the refusals:\n%s\nwant all of:\n%s", when, got, want)
		}
	})
	if err := x.rewind("look, then write and wait, in steps"); err != nil {
		t.Errorf("a rewind to the message that started the turn: %v", err)
	}
	if got := transcript(x.get(x.id).Items); got != "" {
		t.Errorf("rewound:\n%s", got)
	}
}

// A message Ante took in only once the next text streamed is shown before
// that text. Stopped there, the text is the last of the turn, and a rewind
// to the next prompt, which started a turn of its own, forks at it: it is
// never refused, and Ante keeps the turn before and nothing of the prompt.
func TestAnAnteRewindToAPromptAfterASteeredTurn(t *testing.T) {
	for _, when := range []string{"live", "after a sleep", "after a restart"} {
		t.Run(when, func(t *testing.T) {
			x := startAnteTurn(t, "look, then write and wait, in steps", "see this")
			x.shows("see this")
			<-x.steps
			x.shows("Slow")
			<-x.steps
			<-x.steps // taken in, within the text
			must(x.c.CancelTurn(t.Context(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: x.id})))
			x.waitFor("the stop", turnEnded(x.id))
			x.say(x.id, "something else")
			switch when {
			case "after a sleep":
				must(x.c.SleepChat(t.Context(), connect.NewRequest(&nushiv1.SleepChatRequest{ChatId: x.id})))
			case "after a restart":
				x.app = x.d.reopen(t)
				x.follow(x.id, x.get(x.id))
			}
			if err := x.rewind("something else"); err != nil {
				t.Fatalf("the rewind to the prompt: %v", err)
			}
			if got := transcript(x.get(x.id).Items); !strings.Contains(got, "\nUSER_MESSAGE:see this:\nAGENT_MESSAGE:Slow:") || strings.Contains(got, "something else") {
				t.Errorf("rewound:\n%s", got)
			}
			if kept := x.kept(); !strings.Contains(kept, `"see this"`) || !strings.Contains(kept, `"AgentMessage":"Slow"`) || strings.Contains(kept, "something else") {
				t.Errorf("Ante keeps:\n%s", kept)
			}
		})
	}
}

// A Stop right after a steered message gives it back for the box with the
// notice that Ante still has it, as it can't be taken out, and no error.
func TestAStopAfterAMessageSteeredIntoAnte(t *testing.T) {
	x := startAnteTurn(t, "look, then write and wait quietly, in steps", "turn left")
	<-x.steps
	<-x.steps // taken in
	stopped := must(x.c.CancelTurn(t.Context(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: x.id, TakeBack: true})))
	if got := stopped.GetMessage().GetText(); got != "turn left" {
		t.Errorf("the message back: %q", got)
	}
	x.givenBack(x.id, "turn left")
}

// givenBack checks chat id after a Stop gave text back but its agent kept
// it: the message stays, with the one notice that says so.
func (a *app) givenBack(id, text string) {
	a.t.Helper()
	got := transcript(a.get(id).Items)
	if !strings.Contains(got, "\nUSER_MESSAGE:"+text+":") || strings.Count(got, takenBack) != 1 || strings.Contains(got, "Couldn't rewind") {
		a.t.Errorf("after the stop:\n%s", got)
	}
}

// A note of the bridge's own is shown as Ante's message, and a rewind to
// the message after it forks there: Ante keeps the turns before the note,
// not the message rewound to.
func TestAnAnteRewindToTheMessageAfterANote(t *testing.T) {
	for _, when := range []string{"live", "after a restart"} {
		t.Run(when, func(t *testing.T) {
			dataDir := t.TempDir()
			d := startDaemon(t, dataDir, &acptest.History{})
			x := &anteTurn{app: open(t, d), d: d, dataDir: dataDir}
			x.id = x.start(&nushiv1.StartChatRequest{Agent: "ante", Folder: t.TempDir()})
			for _, text := range []string{"/model", "first", "/model", "second"} {
				x.say(x.id, text)
			}
			if when == "after a restart" {
				x.app = d.reopen(t)
				x.follow(x.id, x.get(x.id))
			}
			if err := x.rewind("second"); err != nil {
				t.Fatal(err)
			}
			if kept := x.kept(); !strings.Contains(kept, "You said: first") || strings.Contains(kept, "second") {
				t.Errorf("Ante keeps:\n%s", kept)
			}
			if err := x.rewind("first"); err != nil {
				t.Fatal(err)
			}
			if kept := x.kept(); strings.Contains(kept, "first") {
				t.Errorf("rewound to the first prompt, Ante keeps:\n%s", kept)
			}
			x.say(x.id, "third")
			if got := transcript(x.get(x.id).Items); !strings.HasSuffix(got, "\nUSER_MESSAGE:third:\nAGENT_MESSAGE:You said: third:") || strings.Contains(got, "first") {
				t.Errorf("went on:\n%s", got)
			}
		})
	}
}
