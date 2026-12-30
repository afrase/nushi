//go:build unix

package e2e

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

func (b *bakery) allowPruning(on bool) {
	b.t.Helper()
	must(b.c.EditSettings(b.t.Context(), connect.NewRequest(&nushiv1.EditSettingsRequest{
		Edits: []*nushiv1.SettingsEdit{{Key: "deshi.pruneContext", Value: strconv.FormatBool(on)}},
	})))
}

// The switch follows the settings file in an open chat. A model that still
// remembers the tool after it is disabled cannot use it.
func TestDeshiPruneContext(t *testing.T) {
	b := newBakery(t,
		fake.Reply{fake.Command{Command: "cat flour"}, fake.Command{Command: "cat loaves"}},
		fake.Reply{fake.Text("Counted.")},
		listNushi(),
		fake.Reply{toNushi("prune_context", `{}`)},
		fake.Reply{toNushi("prune_context", `{"calls":["c1"]}`)},
		fake.Reply{fake.Text("Kept the loaves.")},
		fake.Reply{toNushi("prune_context", `{"calls":["c2"]}`)},
		fake.Reply{fake.Text("Still here.")})
	flour, loaves := strings.Repeat("spelt ", 1000), strings.Repeat("loaf ", 1000)
	testcheck.Write(t, filepath.Join(b.folder, "flour"), flour)
	testcheck.Write(t, filepath.Join(b.folder, "loaves"), loaves)
	b.say(b.id, "Count both")
	if requests := modelRequests(b.server); len(requests) != 2 || strings.Contains(string(requests[1].Body), "prune_context") || !strings.Contains(string(requests[1].Body), flour) {
		t.Fatal("expected full output and no pruning tool by default")
	}

	b.allowPruning(true)
	b.say(b.id, "Keep the loaves")
	requests := modelRequests(b.server)
	if len(requests) != 6 || !strings.Contains(string(requests[2].Body), "- nushi (tools changed)") || strings.Contains(string(requests[2].Body), "prune_context") ||
		!strings.Contains(string(requests[3].Body), "- prune_context: ") || !strings.Contains(string(requests[4].Body), "0 cat flour") {
		t.Fatal("the open chat didn't receive the pruning tool and candidates")
	}
	check := func(body string) {
		t.Helper()
		if strings.Contains(body, flour) || !strings.Contains(body, "$DESHI_CHAT/out/c1.txt") || !strings.Contains(body, loaves) {
			t.Error("only the selected output should be replaced by a file reference")
		}
	}
	check(string(requests[5].Body))
	shown := transcript(b.get(b.id).Items)
	if !strings.Contains(shown, flour) || !strings.Contains(shown, "The model omitted 1 older output") || strings.Contains(shown, "server refused") {
		t.Error("expected the original result and a pruning notice, not a server refusal")
	}
	b.allowPruning(false)
	b.say(b.id, "Check again")
	requests = modelRequests(b.server)
	if len(requests) != 8 || !strings.Contains(string(requests[7].Body), "has no tool") {
		t.Fatal("the chat could still call the tool after disabling pruning")
	}
	check(string(requests[7].Body))
	was := b.items(b.id)
	b.reopen(b.id)
	if b.items(b.id) != was {
		t.Error("the transcript changed on reopen")
	}
}

// The model can ask for the next batch without waiting for a user message.
func TestDeshiPruneAgainInOneTurn(t *testing.T) {
	b := newBakery(t,
		fake.Reply{fake.Command{Command: "cat flour"}, fake.Command{Command: "cat loaves"}},
		fake.Reply{toNushi("prune_context", `{"calls":["c1"]}`)},
		fake.Reply{toNushi("prune_context", `{}`)},
		fake.Reply{toNushi("prune_context", `{"calls":["c2"]}`)},
		fake.Reply{fake.Text("Counted.")})
	flour, loaves := strings.Repeat("spelt ", 1000), strings.Repeat("loaf ", 1000)
	testcheck.Write(t, filepath.Join(b.folder, "flour"), flour)
	testcheck.Write(t, filepath.Join(b.folder, "loaves"), loaves)
	b.allowPruning(true)
	b.say(b.id, "Count both")
	reqs := modelRequests(b.server)
	if len(reqs) != 5 || !strings.Contains(string(reqs[3].Body), "1 of 1") {
		t.Fatal("the second list should offer only the remaining output")
	}
	last := string(reqs[4].Body)
	if strings.Contains(last, flour) || strings.Contains(last, loaves) ||
		!strings.Contains(last, "$DESHI_CHAT/out/c1.txt") || !strings.Contains(last, "$DESHI_CHAT/out/c2.txt") {
		t.Error("expected both batches to take effect during the same turn")
	}
	shown := transcript(b.get(b.id).Items)
	if !strings.Contains(shown, flour) || !strings.Contains(shown, loaves) {
		t.Error("the transcript should retain both results")
	}
}
