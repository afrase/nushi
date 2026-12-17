package chats

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"
	"github.com/afrase/claude-acp-go/claudeacp"
	"github.com/afrase/claude-acp-go/claudeagent/claudetest"

	"github.com/afrase/nushi/internal/agentproc"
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

// Through the Go agent (claudeacp) on a fake claude: /autocompact 300k
// as a chat's first prompt is a command claude runs itself, which neither
// Nushi nor claude names the chat after; the next prompt is what claude
// is asked to title it from, once, and its title is the chat's.
func TestTheGoAgentTitlesAChatAfterTheCommand(t *testing.T) {
	ok := `{"type":"control_response","response":{"subtype":"success","request_id":"$req","response":{}}}`
	idleLine := claudetest.Send(`{"type":"system","subtype":"session_state_changed","state":"idle"}`)
	echo := claudetest.Send(`{"type":"user","uuid":"$uuid","message":{"role":"user","content":"…"},"isReplay":true}`)
	result := func(text string, tokens int) claudetest.Step {
		return claudetest.Send(fmt.Sprintf(`{"type":"result","subtype":"success","is_error":false,"result":%q,"total_cost_usd":0.01,`+
			`"usage":{"input_tokens":%d,"output_tokens":%d},"user_message_uuids":["$uuid"]}`, text, tokens, tokens))
	}
	output := "Auto-compact window set to 300k tokens"
	fake := claudetest.New(
		claudetest.Expect(`{"type":"user"}`), // the command: claude prints its output, no model call
		claudetest.Send(`{"type":"assistant","message":{"id":"local-1","model":"<synthetic>","role":"assistant","stop_reason":"end_turn",`+
			`"content":[{"type":"text","text":"`+output+`"}]},"parent_tool_use_id":null,"uuid":"out-1",`+
			`"local_command_run":{"command":"autocompact","args":"300k"}}`),
		echo, result(output, 0), idleLine,
		claudetest.Expect(`{"type":"user"}`), // the real prompt
		echo,
		claudetest.Send(`{"type":"assistant","message":{"id":"msg-2","model":"claude-opus-5-5","role":"assistant",`+
			`"content":[{"type":"text","text":"Rows of six, a hand apart."}]},"parent_tool_use_id":null}`),
		result("Rows of six, a hand apart.", 5), idleLine,
	)
	fake.Respond(`{"type":"control_request","request":{"subtype":"initialize"}}`,
		`{"type":"control_response","response":{"subtype":"success","request_id":"$req","response":{"commands":[`+
			`{"name":"autocompact","description":"Set how full the context gets before auto-summarizing","argumentHint":"[auto|<tokens>]"}]}}}`)
	fake.Respond(`{"type":"control_request","request":{"subtype":"generate_session_title"}}`,
		`{"type":"control_response","response":{"subtype":"success","request_id":"$req","response":{"title":"Tulips in rows"}}}`)
	fake.Respond(`{"type":"control_request"}`, ok)
	launch := func(h acp.Client, log *slog.Logger) (Agent, error) {
		toAgentR, toAgentW := io.Pipe()
		fromAgentR, fromAgentW := io.Pipe()
		go func() {
			_ = claudeacp.Serve(context.Background(), toAgentR, fromAgentW, claudeacp.Config{CLIPath: "/claude", ConfigDir: t.TempDir(), Spawn: fake.Spawn})
			_ = fromAgentW.Close()
		}()
		conn := acp.NewAgentConn(fromAgentR, toAgentW, func(*acp.AgentConn) acp.Client { return h }, acp.WithLogger(log))
		return agentproc.Connect(conn, log), nil
	}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude", Title: "Claude"}, Launch: launch}}, Options{})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, t.TempDir())
	// claude's list, not the harness's own commands a chat has till then
	eventually(t, c, func() bool {
		return slices.ContainsFunc(c.commands, func(cmd model.Command) bool { return strings.TrimPrefix(cmd.Name, "/") == "autocompact" })
	})
	asks := func() []string {
		return slices.DeleteFunc(fake.Responded(), func(l string) bool { return !strings.Contains(l, "generate_session_title") })
	}

	turn(t, svc, c, "/autocompact 300k")
	c.mu.Lock()
	first := c.record.Title
	c.mu.Unlock()
	if first != "" || len(asks()) != 0 {
		t.Fatalf("after the command: title %q, claude asked %q", first, asks())
	}
	turn(t, svc, c, "plant the tulips in rows")
	eventually(t, c, func() bool { return c.record.Title == "Tulips in rows" })
	got := asks()
	if len(got) != 1 {
		t.Fatalf("claude was asked for a title %d times: %q", len(got), got)
	}
	var ask struct {
		Request struct{ Description string } `json:"request"`
	}
	testcheck.NoErr(t, json.Unmarshal([]byte(got[0]), &ask))
	// The look the command's turn started may run once the next prompt is
	// sent, before its answer: what it is made from starts at that prompt.
	if d := ask.Request.Description; !strings.HasPrefix(d, "plant the tulips in rows\n") || strings.Contains(d, "autocompact") || strings.Contains(d, output) {
		t.Errorf("the title was asked from %q, not from the prompt after the command", d)
	}
}
