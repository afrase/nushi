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
// to v0.9.1 sent both. After a /compact that follows it, claude sends
// the message again with its uuid (slash-repeats), which is not shown
// again either. A command run twice prints twice (slash-repeats' /cost,
// and /usage, which says the same), so a text is shown as many times as
// claude printed it under a new uuid, read from claude's own recording,
// so the check holds whatever the agent sent at the time.
func TestClaudeSlashCommandShowsOnce(t *testing.T) {
	for _, scenario := range []string{"slash-commands", "slash-repeats"} {
		t.Run(scenario, func(t *testing.T) {
			dir := filepath.Join("testdata", "claude-parity", scenario)
			skipUnrecorded(t, dir)
			outputs := localOutputs(t, filepath.Join(dir, "cli.jsonl"))
			if len(outputs) < 4 {
				t.Fatalf("the recording has %d outputs of a slash command, want 4", len(outputs))
			}
			recorded, sent := readACP(t, filepath.Join(dir, "acp.jsonl"))
			goRun := runGoAgent(t, dir, sent, nil)
			for name, events := range map[string][]event{"the recording": recorded, "the Go agent": goRun} {
				sid := firstLoad(events)
				if sid == "" {
					t.Fatalf("%s has no load", name)
				}
				live := copyOf(t, events, sid)
				reopened := merge(live, replayOf(t, events, sid), claudeHarness)
				for out, want := range outputs {
					if n := timesShown(live, out); n != want {
						t.Errorf("%s shows %q %d times live, want %d", name, out, n, want)
					}
					if n := timesShown(reopened, out); n != want {
						t.Errorf("%s shows %q %d times after a reopen, want %d", name, out, n, want)
					}
				}
			}
		})
	}
}

// firstLoad is the session the first session/load in events loads.
func firstLoad(events []event) string {
	for _, e := range events {
		if e.method == "session/load" && !e.done {
			return e.session
		}
	}
	return ""
}

// localOutputs are the texts of the "<synthetic>" messages that carry a
// slash command's output (local_command_source) in a cassette, each
// with the number of uuids claude sent it under.
func localOutputs(t *testing.T, path string) map[string]int {
	t.Helper()
	b, err := os.ReadFile(path)
	testcheck.NoErr(t, err)
	uuids := map[string]map[string]bool{}
	for line := range bytes.Lines(b) {
		var l struct {
			Dir   string `json:"dir"`
			Frame struct {
				Type    string          `json:"type"`
				UUID    string          `json:"uuid"`
				Source  json.RawMessage `json:"local_command_source"`
				Message struct {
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
				if uuids[c.Text] == nil {
					uuids[c.Text] = map[string]bool{}
				}
				uuids[c.Text][l.Frame.UUID] = true
			}
		}
	}
	outs := make(map[string]int, len(uuids))
	for text, ids := range uuids {
		outs[text] = len(ids)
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
