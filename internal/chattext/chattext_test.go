package chattext

import (
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// Messages and the agent's own tool calls are readable; a subagent's
// step, a thought and a notice are not.
func TestReadable(t *testing.T) {
	for _, c := range []struct {
		it   model.Item
		want bool
	}{
		{model.Item{Kind: model.UserMessage}, true},
		{model.Item{Kind: model.AgentMessage}, true},
		{model.Item{Kind: model.ToolCall}, true},
		{model.Item{Kind: model.ToolCall, Parent: "item-1"}, false},
		{model.Item{Kind: model.Thought}, false},
		{model.Item{Kind: model.Notice}, false},
		{model.Item{Kind: model.UserMessage, FromChat: &model.FromChat{ID: "k3Xq"}}, true},
		{model.Item{Kind: model.UserMessage, FromChat: &model.FromChat{ID: "k3Xq", Ended: model.ChatEndedDone}}, false},
	} {
		if got := Readable(c.it); got != c.want {
			t.Errorf("Readable(%+v) = %v", c.it, got)
		}
	}
}

// A message's heading names its writer and its time in the zone given;
// the user's always says User.
func TestEntryInAZone(t *testing.T) {
	tokyo := time.FixedZone("JST", 9*3600)
	sent := time.Date(2026, 3, 4, 0, 30, 0, 0, time.UTC)
	if got := Entry(model.Item{Kind: model.UserMessage, Text: " Where is the meeting? \n", Sent: sent}, "Codex", tokyo); got != "## User (2026-03-04 09:30)\nWhere is the meeting?\n" {
		t.Errorf("user: %q", got)
	}
	if got := Entry(model.Item{Kind: model.AgentMessage, Text: "Room four."}, "Codex", tokyo); got != "## Codex\nRoom four.\n" {
		t.Errorf("agent, no time: %q", got)
	}
}

// Another chat's message is headed with that chat, never as the user's
// (ADR 0170).
func TestEntryFromAChat(t *testing.T) {
	it := model.Item{Kind: model.UserMessage, Text: "Run the tests.", FromChat: &model.FromChat{ID: "k3Xq", Title: "Checkout rework"}}
	if got := Entry(it, "Codex", time.UTC); got != "## From chat \"Checkout rework\"\nRun the tests.\n" {
		t.Errorf("got %q", got)
	}
	it.FromChat.Title = ""
	if got := Entry(it, "Codex", time.UTC); !strings.HasPrefix(got, "## From chat \"untitled\"\n") {
		t.Errorf("untitled: %q", got)
	}
}

// A tool call is one line of its title, or its tool's name, cut at
// maxTitle characters, with whether it failed; never its output.
func TestToolLine(t *testing.T) {
	if got := ToolLine(model.Item{Kind: model.ToolCall, Title: "Run make\n  test", Status: "failed", RawOutput: "FAIL"}); got != "- Tool call: Run make test (failed)" {
		t.Errorf("got %q", got)
	}
	if got := ToolLine(model.Item{Kind: model.ToolCall, Tool: "Read"}); got != "- Tool call: Read" {
		t.Errorf("by tool: %q", got)
	}
	if got := ToolLine(model.Item{Kind: model.ToolCall}); got != "- Tool call: a tool" {
		t.Errorf("nameless: %q", got)
	}
	long := ToolLine(model.Item{Kind: model.ToolCall, Title: strings.Repeat("é", 300)})
	if want := "- Tool call: " + strings.Repeat("é", maxTitle) + "…"; long != want {
		t.Errorf("long: %d bytes", len(long))
	}
	if Entry(model.Item{Kind: model.ToolCall, Title: "Grep"}, "Claude", time.UTC) != "- Tool call: Grep\n" {
		t.Error("a tool call's entry isn't its line")
	}
}
