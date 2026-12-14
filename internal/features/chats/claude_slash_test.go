package chats

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A slash command claude answers itself shows its output once, live and
// after a reopen: claude sends it as a "<synthetic>" message before its
// echo of the command, then its result repeats it, and claude-acp-go up
// to v0.9.1 sent both. Each output is read from claude's own recording,
// so the check holds whatever the agent sent at the time.
func TestClaudeSlashCommandShowsOnce(t *testing.T) {
	dir := filepath.Join("testdata", "claude-parity", "slash-commands")
	skipUnrecorded(t, dir)
	outputs := localOutputs(t, filepath.Join(dir, "cli.jsonl"))
	if len(outputs) < 4 {
		t.Fatalf("the recording has %d outputs of a slash command, want 4", len(outputs))
	}
	recorded, sent := readACP(t, filepath.Join(dir, "acp.jsonl"))
	goRun := runGoAgent(t, dir, sent, nil)
	for name, events := range map[string][]event{"the recording": recorded, "the Go agent": goRun} {
		var sid string
		for _, e := range events {
			if e.method == "session/load" && !e.done {
				sid = e.session
			}
		}
		if sid == "" {
			t.Fatalf("%s has no load", name)
		}
		live := copyOf(t, events, sid)
		reopened := merge(live, replayOf(t, events, sid), claudeHarness)
		for _, out := range outputs {
			if n := timesShown(live, out); n != 1 {
				t.Errorf("%s shows %q %d times live", name, out, n)
			}
			if n := timesShown(reopened, out); n != 1 {
				t.Errorf("%s shows %q %d times after a reopen", name, out, n)
			}
		}
	}
}

// localOutputs are the texts of the "<synthetic>" messages that carry a
// slash command's output (local_command_source) in a cassette.
func localOutputs(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	testcheck.NoErr(t, err)
	var outs []string
	for line := range bytes.Lines(b) {
		var l struct {
			Dir   string `json:"dir"`
			Frame struct {
				Type    string          `json:"type"`
				Source  json.RawMessage `json:"local_command_source"`
				Message struct {
					Model   string `json:"model"`
					Content []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"message"`
			} `json:"frame"`
		}
		if json.Unmarshal(line, &l) != nil || l.Dir != "out" || l.Frame.Type != "assistant" || l.Frame.Source == nil {
			continue
		}
		for _, c := range l.Frame.Message.Content {
			if c.Type == "text" && c.Text != "" {
				outs = append(outs, c.Text)
			}
		}
	}
	return outs
}

// timesShown counts the main agent's messages that say text.
func timesShown(items []model.Item, text string) int {
	n := 0
	for _, it := range items {
		if it.Kind == model.AgentMessage && it.Parent == "" && it.Text == text {
			n++
		}
	}
	return n
}
