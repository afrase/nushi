//go:build unix

package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/testcheck"
)

// With titles turned on in the settings file, a new chat's first message goes
// to the picked model alone, beside the turn, and its answer is the chat's
// title, after a restart too. Turned off, nothing is sent.
func TestDeshiTitlesAChat(t *testing.T) {
	loaf := fake.Reply{fake.Text("Seeded rye")} // of the turn and of the title, whichever comes first
	b := newBakery(t, loaf, loaf, loaf, loaf)
	set := func(text string) {
		st, _ := b.d.settings.State()
		testcheck.Write(t, st.Path, text)
		b.d.settings.Look()
	}
	set(`{"chats.generateTitles": true, "chats.titleModel": "deshi/oven/rye-1"}`)
	const typed = "Bake a loaf of rye with sunflower seeds."
	b.say(b.id, typed)
	until(t, "the title", func() bool { return b.get(b.id).Chat.Title == "Seeded rye" })

	requests := modelRequests(b.server)
	i := slices.IndexFunc(requests, func(r fake.Request) bool { return !strings.Contains(string(r.Body), `"tools"`) })
	if len(requests) != 2 || i < 0 {
		t.Fatalf("%d requests, the title's at %d", len(requests), i)
	}
	var sent struct {
		Messages []struct {
			Role    string
			Content []struct{ Text string }
		}
	}
	testcheck.NoErr(t, json.Unmarshal(requests[i].Body, &sent))
	if len(sent.Messages) != 1 || len(sent.Messages[0].Content) != 1 || sent.Messages[0].Content[0].Text != typed || strings.Contains(string(requests[i].Body), b.folder) {
		t.Errorf("the title's request: %s", requests[i].Body)
	}
	for name, values := range requests[i].Header {
		if id := requests[1-i].Header.Get("X-Session-Id"); id == "" || slices.Contains(values, id) || slices.Contains(values, b.id) {
			t.Errorf("the title's request names the chat in %s, whose session is %q", name, id)
		}
	}
	if title, turn := requests[i].Header.Get("X-Title"), requests[1-i].Header.Get("X-Title"); title != "Nushi Titles" || turn != "Deshi" {
		t.Errorf("X-Title is %q for the title and %q for the turn", title, turn)
	}
	b.reopen(b.id)
	if got := b.get(b.id).Chat.Title; got != "Seeded rye" {
		t.Errorf("after a restart it is titled %q", got)
	}

	set(`{"chats.titleModel": "deshi/oven/rye-1"}`)
	plain := deshiChat(b.app, b.folder)
	b.say(plain, "Bake a cake.")
	if got := b.get(plain).Chat.Title; got != "Bake a cake." || len(modelRequests(b.server)) != 3 {
		t.Errorf("turned off, titled %q after %d requests", got, len(modelRequests(b.server)))
	}
}
