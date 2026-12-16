package e2e

import (
	"os"
	"strings"
	"testing"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// settingsText is the daemon's settings file as written.
func (as *assistantRun) settingsText() string {
	as.t.Helper()
	st, _ := as.d.settings.State()
	b, err := os.ReadFile(st.Path)
	if err != nil && !os.IsNotExist(err) {
		as.t.Fatal(err)
	}
	return string(b)
}

// The Offers switch is a setting of the file (ADR 0166's 2026-12-15
// amendment): the place's switch and the agent's write of options.json
// go into settings.json, and a hand edit of settings.json writes
// options.json and reaches the app at once.
func TestOffersInTheSettingsFile(t *testing.T) {
	as := turnOn(t)
	ctx := t.Context()

	must(as.a.c.SetAssistantOffers(ctx, connect.NewRequest(&nushiv1.SetAssistantOffersRequest{On: false})))
	until(t, "the switch in settings.json", func() bool {
		return strings.Contains(as.settingsText(), `"assistant.offers": false`)
	})

	st, _ := as.d.settings.State()
	// The assistant stays on: the file holds its switch too.
	testcheck.Write(t, st.Path, "{\n  // offers back\n  \"assistant.enable\": true,\n  \"assistant.offers\": true\n}\n")
	as.d.settings.Look()
	if got := as.read("options.json"); got != "{\"offers\": true}\n" {
		t.Fatalf("options.json %q after a hand edit", got)
	}
	a := must(as.a.c.GetAssistant(ctx, connect.NewRequest(&nushiv1.GetAssistantRequest{}))).Assistant
	if a.GetOffersOff() {
		t.Fatalf("offers still off: %v", a)
	}

	// The agent turns them off, as asked: the next check reads it.
	as.write("options.json", "{\"offers\": false}\n")
	as.tick()
	until(t, "the agent's write in settings.json", func() bool {
		return strings.Contains(as.settingsText(), `"assistant.offers": false`)
	})
	if got := as.settingsText(); !strings.Contains(got, "// offers back") {
		t.Errorf("the comment was lost: %q", got)
	}
}
