//go:build unix

package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// sees waits until the chat shows text.
func (b *bakery) sees(text string) {
	b.t.Helper()
	until(b.t, text, func() bool { return strings.Contains(transcript(b.get(b.id).Items), text) })
}

// steer sends text into the turn that runs.
func (b *bakery) steer(text string) {
	b.t.Helper()
	must(b.c.SendPrompt(b.t.Context(), connect.NewRequest(&nushiv1.SendPromptRequest{ChatId: b.id, Text: text, Queue: true})))
	b.sees(text)
}

// stop stops the turn and waits for its end.
func (b *bakery) stop() {
	b.t.Helper()
	must(b.c.CancelTurn(b.t.Context(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: b.id})))
	until(b.t, "the end of the turn", func() bool { return !b.get(b.id).Status.Busy })
}

// reopen starts the daemon again and waits until chat id is back.
func (b *bakery) reopen(id string) {
	b.t.Helper()
	b.app = b.d.reopen(b.t)
	b.awaitReplay(id)
}

// awaitReplay needs Deshi's replay, not just the saved transcript. A fork
// without a turn of its own can stay asleep when shown after a restart.
func (b *bakery) awaitReplay(id string) {
	b.t.Helper()
	if b.get(id).Status.Asleep {
		testcheck.NoErr(b.t, wake(b.t.Context(), b.app, id))
	}
	until(b.t, "Deshi to replay the chat", func() bool {
		got := b.get(id)
		return len(got.Config) > 0 && !got.Status.Busy && !got.Status.Asleep
	})
}

// untilFile is a command that ends once name is in the chat's folder.
func untilFile(name string) string {
	return "for i in $(seq 200); do test -e " + name + " && exit 0; sleep 0.1; done"
}

// A message steered into deshi's own turn, which a /compact waits for, stays
// deshi's when both are stopped.
func TestDeshiStopsACompactionThatWaits(t *testing.T) {
	hold := make(chan struct{})
	b := newBakery(t,
		fake.Reply{fake.Command{Command: untilFile("risen"), Wait: 1}},
		fake.Reply{fake.Text("It rises.")},
		fake.Reply{fake.Text("It has risen."), fake.Silence(hold), fake.Command{Command: "echo hot"}},
		fake.Reply{fake.Text("Seeds, sure."), fake.Command{Command: "echo seeds; sleep 50", Wait: 60}},
		fake.Reply{fake.Text("Shaped.")})
	b.say(b.id, "Prove the dough")
	testcheck.Write(t, filepath.Join(b.folder, "risen"), "")
	b.sees("It has risen.")
	b.send(b.id, "/compact")
	b.steer("Add seeds")
	close(hold)
	b.sees("Seeds, sure.")
	b.stop()
	if got := transcript(b.get(b.id).Items); strings.Count(got, "Add seeds") != 1 || len(b.get(b.id).Queue.GetMessages()) != 0 {
		t.Errorf("the queue is %v, after the Stop it shows\n%s", b.get(b.id).Queue, got)
	}
	b.say(b.id, "Shape it")
	if n := strings.Count(b.model(), "Add seeds"); n != 1 {
		t.Errorf("the model has it %d times", n)
	}
}

// A fork of a chat in which a command ran on after a rewind keeps how a later
// turn ended.
func TestDeshiForksAfterACommandRanOn(t *testing.T) {
	b := newBakery(t,
		fake.Reply{fake.Command{Command: "sleep 50", Wait: 1}},
		fake.Reply{fake.Text("It proves.")},
		fake.Reply{fake.Text("I shape."), fake.Command{Command: "echo shaped; sleep 50", Wait: 60}},
		fake.Reply{fake.Text("Baked.")})
	b.say(b.id, "Prove it")
	b.rewind("Prove it")
	b.send(b.id, "Shape it")
	b.sees("I shape.")
	b.stop()
	b.say(b.id, "Bake it")
	fork := must(b.c.ForkAsChat(t.Context(), connect.NewRequest(&nushiv1.ForkAsChatRequest{ChatId: b.id}))).ChatId
	got := transcript(b.get(fork).Items)
	if !strings.Contains(got, "NOTICE:Stopped:cancelled\nUSER_MESSAGE:Bake it:") || strings.Contains(got, "still running") || strings.Contains(got, "<job ") {
		t.Errorf("the fork shows\n%s", got)
	}
}

// Back to a step whose next one only started a command that runs on, how the
// turn failed goes with the rest of it.
func TestDeshiRewindsBeforeACommandThatRunsOn(t *testing.T) {
	refusal := fake.HTTPError{Status: 401, Body: `{"type":"error","error":{"type":"authentication_error","message":"no such key"}}`}
	b := newBakery(t,
		fake.Reply{fake.Text("I knead."), fake.Command{Command: "echo dough"}},
		fake.Reply{fake.Command{Command: "sleep 50", Wait: 1}},
		refusal, refusal) // twice: the key goes in the other header too
	b.say(b.id, "Knead it")
	b.sees("The turn failed")
	b.rewind("dough")
	for range 2 {
		if got := transcript(b.get(b.id).Items); strings.Contains(got, "The turn failed") || !strings.Contains(got, "completed\n"+rewoundLine+"\nTOOL_CALL:") {
			t.Errorf("it shows\n%s", got)
		}
		b.reopen(b.id)
	}
}

// How a turn ended is shown after every restart, not after every second one:
// of one that was cut off, and of one that a rewind took back and an undo
// brought back.
func TestDeshiSaysAnEndAfterEachRestart(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("I bake."), fake.Command{Command: "echo hot; sleep 50", Wait: 60}})
	b.send(b.id, "Bake it")
	b.sees("hot")
	for range 3 {
		b.reopen(b.id)
		if got := transcript(b.get(b.id).Items); !strings.HasSuffix(got, "NOTICE:The turn was interrupted:turn_failed") {
			t.Errorf("it shows\n%s", got)
		}
	}
	b.rewind("Bake it")
	b.rewind("Rewound")
	want := transcript(b.get(b.id).Items)
	if !strings.HasSuffix(want, "NOTICE:The turn was interrupted:turn_failed\nNOTICE:Rewind undone:rewound") {
		t.Errorf("undone it shows\n%s", want)
	}
	for range 2 {
		b.shows(b.id, want)
	}
}

// A message that deshi never took is no place to go back to, before and after
// a restart, until it is sent again.
func TestDeshiDoesNotRewindToAMessageItNeverTook(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Kneaded.")}, fake.Reply{fake.Text("Baked.")})
	b.say(b.id, "Knead it")
	must(b.c.SendPrompt(t.Context(), connect.NewRequest(&nushiv1.SendPromptRequest{ChatId: b.id, Text: "Bake it",
		Images: []*nushiv1.ImageData{{MimeType: "image/png", Data: make([]byte, 4<<20)}}})))
	b.sees("The turn failed")
	for range 2 { // the image is too large
		if b.find(b.id, "Bake it").Rewindable || !b.find(b.id, "Knead it").Rewindable {
			t.Errorf("it can go back to %v", b.get(b.id).Items)
		}
		b.reopen(b.id)
	}
}

// A message that an undo brings back has its files again, also when the daemon
// was started again in between.
func TestDeshiGivesFilesBackAfterAnUndo(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Kneaded.")})
	testcheck.Write(t, filepath.Join(b.folder, "recipe.md"), "Rye")
	must(b.c.SendPrompt(t.Context(), connect.NewRequest(&nushiv1.SendPromptRequest{ChatId: b.id, Text: "Knead this", Files: []string{"recipe.md"}})))
	b.sees("Kneaded.")
	until(t, "the end of the turn", func() bool { return !b.get(b.id).Status.Busy })
	for range 2 {
		if m := b.rewind("Knead this"); len(m.GetFiles()) != 1 {
			t.Errorf("it gave back %v", m)
		}
		b.reopen(b.id)
		b.rewind("Rewound")
		if it := b.find(b.id, "Knead this"); len(it.Files) != 1 || it.Files[0] != "recipe.md" {
			t.Errorf("it is back as %v", it)
		}
	}
}

// Back at a step, deshi goes on from there when told to, with no new message.
func TestDeshiGoesOnFromAStep(t *testing.T) {
	b := newBakery(t,
		fake.Reply{fake.Text("I knead."), fake.Command{Command: "echo dough"}},
		fake.Reply{fake.Text("Kneaded.")},
		fake.Reply{fake.Text("Kneaded well.")})
	b.say(b.id, "Knead it")
	b.rewind("dough")
	b.reopen(b.id)
	if it := b.find(b.id, "Rewound"); !it.Unfinished {
		t.Errorf("the line is %v", it)
	}
	must(b.c.ContinueTurn(t.Context(), connect.NewRequest(&nushiv1.ContinueTurnRequest{ChatId: b.id})))
	b.sees("Kneaded well.")
	if sent := b.model(); !strings.Contains(sent, "dough") || strings.Contains(sent, "Kneaded.") {
		t.Errorf("the model got %s", sent)
	}
}
