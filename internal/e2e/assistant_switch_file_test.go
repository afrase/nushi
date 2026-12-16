package e2e

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/knownagents"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/usersettings"
)

// The agents assistant.agent takes are the agents Nushi knows, in the
// order it lists them: a new agent kind left out of list.json fails.
func TestTheAssistantsAgentsAreTheAgents(t *testing.T) {
	var names []string
	for _, a := range knownagents.All("") {
		names = append(names, a.Agent.Name)
	}
	s, _ := usersettings.Lookup(usersettings.AssistantAgent)
	if !slices.Equal(s.Values, names) {
		t.Fatalf("assistant.agent takes %q, the agents are %q", s.Values, names)
	}
	if !slices.Contains(names, string(s.Default[1:len(s.Default)-1])) {
		t.Fatalf("assistant.agent's default %s is no agent", s.Default)
	}
}

// The assistant's switch is a setting of the file (ADR 0166's amendment
// of 2026-12-16): Turn on writes it, a hand edit turns it off and on
// again on the chat it kept, Turn off takes it out, and a broken file
// refuses a Turn on.
func TestTheAssistantsSwitchInTheSettingsFile(t *testing.T) {
	as := turnOn(t)
	ctx := t.Context()
	if got := as.settingsText(); !strings.Contains(got, `"assistant.enable": true`) {
		t.Fatalf("Turn on wrote %q", got)
	}
	state := func() *nushiv1.Assistant {
		return must(as.a.c.GetAssistant(ctx, connect.NewRequest(&nushiv1.GetAssistantRequest{}))).Assistant
	}

	st, _ := as.d.settings.State()
	testcheck.Write(t, st.Path, "{\n  // off for the weekend\n  \"assistant.enable\": false\n}\n")
	as.d.settings.Look()
	until(t, "the assistant off from the file", func() bool { return !state().GetOn() })
	testcheck.Write(t, st.Path, "{\n  // off for the weekend\n  \"assistant.enable\": true\n}\n")
	as.d.settings.Look()
	until(t, "the assistant on from the file", func() bool { return state().GetOn() })
	if a := state(); a.GetChatId() != as.chat || a.GetAgent() != "fake" || a.GetProblem() != "" {
		t.Fatalf("on again from the file: %v", a)
	}

	must(as.a.c.SetAssistant(ctx, connect.NewRequest(&nushiv1.SetAssistantRequest{On: false})))
	if got := as.settingsText(); strings.Contains(got, `"assistant.enable"`) || !strings.Contains(got, "// off for the weekend") {
		t.Fatalf("Turn off wrote %q", got)
	}

	testcheck.Write(t, st.Path, "{\"assistant.enable\": false,}\n{")
	as.d.settings.Look()
	as.d.settings.Look() // a file newly broken counts at the second look
	if _, err := as.a.c.SetAssistant(ctx, connect.NewRequest(&nushiv1.SetAssistantRequest{On: true, Agent: "fake"})); err == nil || state().GetOn() {
		t.Fatalf("a broken file let it turn on: %v", err)
	}
}
