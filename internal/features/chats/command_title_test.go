package chats

import (
	"encoding/json"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A chat's first prompt that is one of its agent's commands alone, or
// /compact or /autocompact (a press of the Context card's Compact or its
// auto-compact menu sends one), leaves the chat untitled; the next prompt
// titles it. A command with words after it (a skill) titles the chat as
// typed, and a slash word the agent didn't list is a prompt like any.
func TestACommandDoesntTitleAChat(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prompts []string
		want    string
	}{
		{"a command, then a prompt", []string{"/autocompact 300k", "plant the tulips\nin rows"}, "plant the tulips"},
		{"a bare command", []string{"/compact", "water the ferns"}, "water the ferns"},
		{"a command on its own line", []string{"  /compact\nkeep the plan", "water the ferns"}, "water the ferns"},
		{"a slash word not listed", []string{"/tmp holds the seeds", "water the ferns"}, "/tmp holds the seeds"},
		{"a command alone", []string{"/autocompact auto"}, ""},
		{"a bare skill", []string{"/review", "water the ferns"}, "water the ferns"},
		{"a skill with words", []string{"/review the hedge plan\nfirst the roots", "water the ferns"}, "/review the hedge plan"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent := &fakeAgent{}
			testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
			agent.early = []acp.SessionUpdate{{SessionUpdate: "available_commands_update",
				AvailableCommandsUpdate: &acp.AvailableCommandsUpdate{AvailableCommands: []acp.AvailableCommand{{Name: "compact"}, {Name: "autocompact"}, {Name: "review"}}}}}
			svc := newService(t, []Kind{{Harness: model.HarnessInfo{Name: "other"}, Launch: agent.launch}}, Options{})
			t.Cleanup(svc.Close)
			c := startChat(t, svc, t.TempDir())
			for _, p := range tc.prompts {
				turn(t, svc, c, p)
			}
			c.mu.Lock()
			got := c.record.Title
			c.mu.Unlock()
			if got != tc.want {
				t.Errorf("title %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUntitled(t *testing.T) {
	cmds := []model.Command{{Name: "compact"}, {Name: "autocompact"}, {Name: "review"}}
	for prompt, want := range map[string]bool{
		"/compact":               true,
		"/autocompact 300k":      true,
		"/autocompact\t1m":       true,
		"\n/compact\nfocus":      true,
		"/compact keep the plan": true,
		"/review":                true,
		"/review\nthe hedge":     true,
		"/review the hedge":      false,
		"/compacting":            false,
		"/":                      false,
		"compact":                false,
		"please /compact":        false,
		"/reviews the change":    false,
		"":                       false,
	} {
		if got := untitled(prompt, cmds); got != want {
			t.Errorf("untitled(%q) = %v, want %v", prompt, got, want)
		}
	}
}
