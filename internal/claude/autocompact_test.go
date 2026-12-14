package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// The autocompact parity recording (Claude Code 2.1.346 through the Go
// agent: a prompt, then /autocompact 300k and /autocompact auto, the
// context asked after each) read as the card reads it: Claude's own pick,
// the size set, then its own pick again, each answer right after its
// command; and each command's reply sent once.
func TestAutoCompactFromTheRecording(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "features", "chats", "testdata", "claude-parity", "autocompact", "acp.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	asks := map[string]bool{} // the context asks' ids
	var answers []json.RawMessage
	replies := map[string]int{}
	for l := range bytes.Lines(b) {
		var line struct {
			Dir string `json:"dir"`
			Msg struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Result json.RawMessage `json:"result"`
				Params struct {
					Update struct {
						Kind    string `json:"sessionUpdate"`
						Content struct {
							Text string `json:"text"`
						} `json:"content"`
					} `json:"update"`
				} `json:"params"`
			} `json:"msg"`
		}
		if err := json.Unmarshal(l, &line); err != nil {
			t.Fatal(err)
		}
		m := line.Msg
		switch {
		case line.Dir == "in" && m.Method == "_session/contextUsage":
			asks[string(m.ID)] = true
		case line.Dir == "out" && m.Method == "" && asks[string(m.ID)]:
			answers = append(answers, m.Result)
		case line.Dir == "out" && m.Method == "session/update" && m.Params.Update.Kind == "agent_message_chunk":
			replies[m.Params.Update.Content.Text]++
		}
	}
	auto := &model.AutoCompact{Enabled: true, Window: 400000, Auto: true, AutoWindow: 400000}
	want := []*model.AutoCompact{auto, {Enabled: true, Window: 300000, AutoWindow: 400000}, auto}
	if len(answers) != len(want) {
		t.Fatalf("%d answers, want %d", len(answers), len(want))
	}
	for i, raw := range answers {
		got, err := Harness{}.Context(context.Background(), func(_ context.Context, _ string, _, result any) error {
			return json.Unmarshal(raw, result)
		}, "s1")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.AutoCompact, want[i]) {
			t.Errorf("answer %d: AutoCompact = %+v, want %+v", i+1, got.AutoCompact, want[i])
		}
	}
	for _, reply := range []string{"Auto-compact window for Opus 5.5 set to 300k tokens", "Auto-compact window for Opus 5.5 set to auto (400k tokens)"} {
		if replies[reply] != 1 {
			t.Errorf("%q was sent %d times, want once", reply, replies[reply])
		}
	}
}
