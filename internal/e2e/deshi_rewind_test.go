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
