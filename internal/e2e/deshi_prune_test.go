//go:build unix

package e2e

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/features/chats"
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

// The model gets context warnings only when it can act on them.
func TestDeshiPruneContextWarning(t *testing.T) {
	yes := fake.Reply{fake.Text("Yes.")}
	b := newBakery(t, yes, yes)
	saysOfOven(t, func(c *deshi.Connection) { c.Limits = map[string]deshi.Limits{"rye-1": {Window: 64_000}} })
	id := deshiChat(b.app, b.folder)
	// Fill most of the 48,000 tokens available before automatic compaction.
	b.say(id, strings.Repeat("rye ", 28_000))
	const warning = "context-usage"
	if strings.Contains(b.model(), warning) {
		t.Fatal("unexpected context warning with pruning off")
	}
	b.allowPruning(true)
	b.say(id, strings.Repeat("oat ", 7_000))
	if !strings.Contains(b.model(), warning) {
		t.Fatal("no context warning after enabling pruning in an open chat")
	}
	if strings.Contains(transcript(b.get(id).Items), warning) {
		t.Error("the model's context warning appeared in the transcript")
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

func TestDeshiInitialModelPrompt(t *testing.T) {
	yes := fake.Reply{fake.Text("Yes.")}
	b := newBakery(t, yes, yes, yes, yes, yes)
	b.server.SetModels(
		fake.Model{ID: "rye-1", Name: "Rye", Window: 200_000, Output: 8000},
		fake.Model{ID: "oat-2", Name: "Oat", Window: 200_000, Output: 8000},
		fake.Model{ID: "corn-3", Name: "Corn"},
	)
	if r := must(b.c.TestConnection(t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{Name: "oven"}))); r.Models != 3 || r.Problem != "" {
		t.Fatal(r.Problem)
	}
	saysOfOven(t, func(c *deshi.Connection) { c.Limits = map[string]deshi.Limits{"rye-1": {Window: 64_000}} })
	testcheck.Write(t, filepath.Join(b.d.dataDir, "User", "settings.json"), `{
		"deshi.prompt":"{{.ModelID}}/{{.ModelName}}/{{.ContextWindow}}/{{.PruneContext}}",
		"deshi.instructions":"{{if and .PruneContext (gt .ContextWindow 0) (lt .ContextWindow 128000)}}Trim results.{{end}}",
		"deshi.pruneContext":true
	}`)
	b.d.settings.Look()
	check := func(id, want string, trim bool) {
		t.Helper()
		b.say(id, "Ready?")
		var sent struct{ System string }
		testcheck.NoErr(t, json.Unmarshal([]byte(b.model()), &sent))
		if !strings.HasPrefix(sent.System, want+"\n") || strings.Contains(sent.System, "Trim results.") != trim {
			t.Errorf("unexpected initial model or instructions: %q", sent.System)
		}
	}
	start := func(name string) string {
		t.Helper()
		id, err := b.d.chats.StartOn(t.Context(), "deshi", b.folder, chats.StartOptions{Model: name})
		testcheck.NoErr(t, err)
		return id
	}
	id := start("") // remembered pick
	check(id, "rye-1/Rye/64000/true", true)
	check(start("Oat"), "oat-2/Oat/200000/true", false)
	check(start("Corn"), "corn-3/Corn/0/true", false)
	b.allowPruning(false)
	b.pick(id, "model", "oven/oat-2")
	check(id, "rye-1/Rye/64000/true", true)
	check(start("oven/rye-1"), "rye-1/Rye/64000/false", false)
}
