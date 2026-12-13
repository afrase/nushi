package chats

import (
	"path/filepath"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// compactionEvents are the recorded /compact run's events
// (testdata/claude-parity/compaction).
func compactionEvents(t *testing.T) []event {
	t.Helper()
	events, _ := readACP(t, filepath.Join("testdata", "claude-parity", "compaction", "acp.jsonl"))
	return events
}

// compactionNotes are those events' session updates: the compaction's
// tool call and its updates among them.
func compactionNotes(t *testing.T) []acp.SessionUpdate {
	t.Helper()
	var out []acp.SessionUpdate
	for _, e := range compactionEvents(t) {
		if e.note != nil {
			out = append(out, e.note.Update)
		}
	}
	return out
}

// compactionMarks are the chat's tool calls, each with whether it's marked.
func compactionMarks(c *chat) map[string]bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]bool{}
	for _, it := range c.items {
		if it.Kind == model.ToolCall {
			out[it.Title] = it.Compaction
		}
	}
	return out
}

// Claude's compaction, as claude-acp-go sends it, is marked; nothing else is.
func TestClaudesCompactionIsMarked(t *testing.T) {
	marked := 0
	for _, it := range views(t, compactionEvents(t))[0].Items {
		switch {
		case it.Compaction && it.Kind == model.ToolCall && it.Title == "Compact conversation":
			marked++
		case it.Compaction:
			t.Errorf("marked: %+v", it)
		}
	}
	if marked != 1 {
		t.Errorf("%d compaction items marked, want 1", marked)
	}
}

// Another tool of Claude's isn't a compaction, and a call marked stays
// marked through an update that doesn't say it again.
func TestOnlyTheCompactToolIsMarked(t *testing.T) {
	_, _, c := newChat(t, claudeSession, &memModes{})
	tool := func(id, title, name string) acp.SessionUpdate {
		return acp.SessionUpdate{SessionUpdate: "tool_call", ToolCall: &acp.ToolCall{ToolCallID: acp.ToolCallID(id), Title: title,
			Status: acp.ToolCallStatusInProgress, Meta: map[string]any{"claudeCode": map[string]any{"toolName": name}}}}
	}
	send(c, tool("t1", "List files", "Bash"), tool("t2", "Compact conversation", "compact"),
		acp.SessionUpdate{SessionUpdate: "tool_call_update", ToolCallUpdate: &acp.ToolCallUpdate{ToolCallID: "t2", Status: acp.ToolCallStatusCompleted}})
	if got := compactionMarks(c); got["List files"] || !got["Compact conversation"] {
		t.Errorf("marks: %v", got)
	}
}

// A kind whose harness can't tell a compaction marks none.
func TestNoCompactionMarkWithoutTheMethod(t *testing.T) {
	agent := &fakeAgent{}
	svc := newService(t, []Kind{{Harness: model.HarnessInfo{Name: "fake"}, Launch: agent.launch}}, Options{})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, t.TempDir())
	send(c, compactionNotes(t)...)
	marks := compactionMarks(c)
	if len(marks) == 0 {
		t.Fatal("no tool call taken")
	}
	for title, marked := range marks {
		if marked {
			t.Errorf("%q marked", title)
		}
	}
}
