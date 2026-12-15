package chats

import (
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// retryLine is a fake agent's line for a model request tried again: the
// chunk "RETRY" alone, as Freehand's is its line alone.
type retryLine struct{ model.HarnessInfo }

func (retryLine) Notice(_ Meta, text string) (model.AgentNotice, bool) {
	return model.AgentNotice{Retried: true}, text == "RETRY"
}

// retriedChat is a chat of retryLine's agent, and what an app following
// its events would show.
func retriedChat() (*chat, *[]model.Item) {
	shown := &[]model.Item{}
	c := &chat{svc: &Service{remembered: &memModes{}}, id: "s1", sid: "s1", kind: testKind(retryLine{model.HarnessInfo{Name: "fake"}}),
		publish: func(e model.Event) { *shown = applyEvent(*shown, e) }, record: model.ChatRecord{Folder: "/w"}}
	return c, shown
}

// retriedTexts is items as kind:text, in order.
func retriedTexts(items []model.Item) string {
	var out []string
	for _, it := range items {
		k := map[model.ItemKind]string{model.AgentMessage: "agent", model.Thought: "thought", model.ToolCall: "tool",
			model.UserMessage: "user", model.Notice: "notice:" + it.Status}[it.Kind]
		out = append(out, k+":"+it.Text)
	}
	return strings.Join(out, " | ")
}

// retriedUpdate is a test chunk as the agent's update: "THINK:" starts a
// thought's chunk, "TOOL" is a tool call, any other text the agent's
// message chunk; none has an id.
func retriedUpdate(text string) acp.SessionUpdate {
	if t, ok := strings.CutPrefix(text, "THINK:"); ok {
		return acp.SessionUpdate{SessionUpdate: "agent_thought_chunk", AgentThoughtChunk: &acp.ContentChunk{
			Content: acp.ContentBlock{Text: &acp.TextContent{Text: t}}}}
	}
	if text == "TOOL" {
		return toolCall("call-1", "completed")
	}
	return chunk("", text)
}

// The agent's line where it tries its model request again is a quiet
// mark, not the model's words: what streamed before it and what streams
// after are messages of their own, each as the model wrote it, so no
// blank paragraph is left where the line was and nothing is glued to a
// cut part; the retries of one message, in a row or with its restarted
// text between, are one mark that counts them, where the first was; a
// tool call or a user message between starts another; a repeated part
// stays.
func TestARetriedLineIsAMark(t *testing.T) {
	for _, tc := range []struct {
		name   string
		chunks []string
		want   string
	}{
		{"once, text around it", []string{"Let me check the oven sched", "RETRY", "Let me check the oven schedule."},
			"agent:Let me check the oven sched | notice:retried:Retried | agent:Let me check the oven schedule."},
		{"three in a row", []string{"The dough ", "RETRY", "RETRY", "RETRY", "The dough rests overnight."},
			"agent:The dough  | notice:retried:Retried 3 times | agent:The dough rests overnight."},
		{"before any text", []string{"RETRY", "RETRY", "Rye needs a warm room."},
			"notice:retried:Retried 2 times | agent:Rye needs a warm room."},
		{"text between", []string{"Pr", "RETRY", "Proof it", "RETRY", "Proof it twice."},
			"agent:Pr | notice:retried:Retried 2 times | agent:Proof it | agent:Proof it twice."},
		{"text between, three", []string{"Pr", "RETRY", "Proof", "RETRY", "Proof it", " now", "RETRY", "Proof it now."},
			"agent:Pr | notice:retried:Retried 3 times | agent:Proof | agent:Proof it now | agent:Proof it now."},
		{"thinking between", []string{"THINK:Warm", "RETRY", "THINK:Warm room", "RETRY", "THINK:Warm room, ", "THINK:then bake", "Bake it."},
			"thought:Warm | notice:retried:Retried 2 times | thought:Warm room | thought:Warm room, then bake | agent:Bake it."},
		{"a tool call between", []string{"Look", "RETRY", "Looking.", "TOOL", "It is", "RETRY", "It is 40 minutes."},
			"agent:Look | notice:retried:Retried | agent:Looking. | tool: | agent:It is | notice:retried:Retried | agent:It is 40 minutes."},
		{"a user message between", []string{"Rye", "RETRY", "USER:and spelt?", "Spelt", "RETRY", "Spelt too."},
			"agent:Rye | notice:retried:Retried | user:and spelt? | agent:Spelt | notice:retried:Retried | agent:Spelt too."},
		{"last", []string{"Knead it", "RETRY"},
			"agent:Knead it | notice:retried:Retried"},
		{"the words in the model's text", []string{"I will say RETRY when ", "RETRY ", "it fails."},
			"agent:I will say RETRY when RETRY it fails."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, shown := retriedChat()
			for _, text := range tc.chunks {
				if prompt, ok := strings.CutPrefix(text, "USER:"); ok { // the user's next prompt
					c.mu.Lock()
					c.addLocked(model.Item{Kind: model.UserMessage, Text: prompt})
					c.ownNoted = true // its answer is the prompt's turn's, not the agent's own
					c.mu.Unlock()
					continue
				}
				send(c, retriedUpdate(text))
			}
			c.mu.Lock()
			got := retriedTexts(c.items)
			c.mu.Unlock()
			if got != tc.want {
				t.Errorf("transcript:\n%s\nwant:\n%s", got, tc.want)
			}
			if app := retriedTexts(*shown); app != got {
				t.Errorf("an app following along shows:\n%s\nthe chat has:\n%s", app, got)
			}
		})
	}
}

func TestRetriedWords(t *testing.T) {
	for n, want := range map[int]string{1: "Retried", 2: "Retried 2 times", 12: "Retried 12 times"} {
		if got := retriedWords(n); got != want {
			t.Errorf("retriedWords(%d) = %q, want %q", n, got, want)
		}
		if got := retriedCount(want); got != n {
			t.Errorf("retriedCount(%q) = %d, want %d", want, got, n)
		}
	}
	for _, text := range []string{"", "Retried", "Retried x times", "Retried 1 times", "Retried 3"} {
		if got := retriedCount(text); got != 1 {
			t.Errorf("retriedCount(%q) = %d, want 1", text, got)
		}
	}
}
