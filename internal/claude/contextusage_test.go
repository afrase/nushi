package claude

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/afrase/claude-acp-go/claudeacp"

	"github.com/afrase/nushi/internal/model"
)

// answering is an agent's call that answers claudeacp.ContextUsageMethod
// with answer, for session s1 asked in full.
func answering(t *testing.T, answer json.RawMessage) func(context.Context, string, any, any) error {
	t.Helper()
	return func(_ context.Context, method string, params, result any) error {
		want := claudeacp.ContextUsageRequest{SessionID: "s1", Detail: "full"}
		if method != claudeacp.ContextUsageMethod || params != want {
			t.Errorf("call(%q, %+v); want %q, %+v", method, params, claudeacp.ContextUsageMethod, want)
		}
		return json.Unmarshal(answer, result)
	}
}

// Claude's own answers to get_context_usage (the context-usage scenario's,
// Claude Code 2.1.331: the first session after a prompt, then a second
// session once a CLAUDE.md and an agent were written; gridRows cut and the
// run's folder written /tmp/claude/work) read as the card read the
// /context markdown of the same kind of session (the context scenario's):
// claude's categories in its order, the deferred tools by kind, the
// conversation by id, the buffer by kind, each a share of the window, and
// the lists /context put under them, each with rows.
func TestContextFromTheRecording(t *testing.T) {
	data, err := os.ReadFile("testdata/context-usage.json")
	if err != nil {
		t.Fatal(err)
	}
	var answers []json.RawMessage
	if err := json.Unmarshal(data, &answers); err != nil || len(answers) != 2 {
		t.Fatalf("%d answers, %v", len(answers), err)
	}
	skills := model.ContextList{Name: "Skills", Rows: []model.ContextRow{{Name: "dataviz", Tokens: 482}, {Name: "update-config", Tokens: 236},
		{Name: "keybindings-help", Tokens: 83}, {Name: "code-review", Tokens: 283}, {Name: "simplify", Tokens: 63}, {Name: "fewer-permission-prompts", Tokens: 64},
		{Name: "loop", Tokens: 115}, {Name: "claude-api", Tokens: 390}, {Name: "workflow-authoring", Tokens: 84}, {Name: "run", Tokens: 123},
		{Name: "plugin-authoring", Tokens: 92}, {Name: "init", Tokens: 22}, {Name: "security-review", Tokens: 30}}}
	// 2.1.331 said no autoWindow: its own pick was the model's window.
	modelDefault := &model.AutoCompact{Enabled: true, Window: 1000000, Auto: true, AutoWindow: 1000000, Limit: 1000000}
	for i, tc := range []struct {
		name string
		want model.ContextUsage
	}{
		{"after a prompt", model.ContextUsage{
			Categories: []model.ContextCategory{{Name: "System prompt", Tokens: 1997, Percent: 0.1997}, {Name: "System tools", Tokens: 6832, Percent: 0.6832},
				{Name: "System tools", Tokens: 5371, Percent: 0.5371, Kind: "deferred"}, {Name: "Skills", Tokens: 2067, Percent: 0.2067},
				{Name: "Messages", Tokens: 2736, Percent: 0.2736, Part: model.PartMessages}, {Name: "Autocompact buffer", Tokens: 33000, Percent: 3.3, Part: model.PartBuffer},
				{Name: "Free space", Tokens: 953368, Percent: 95.3368, Kind: "free"}},
			Lists:       []model.ContextList{{Name: "MCP tools", Rows: []model.ContextRow{{Name: "mcp__echo__echo"}}}, skills},
			AutoCompact: modelDefault,
		}},
		{"with a CLAUDE.md and an agent", model.ContextUsage{
			Categories: []model.ContextCategory{{Name: "System prompt", Tokens: 1997, Percent: 0.1997}, {Name: "System tools", Tokens: 6677, Percent: 0.6677},
				{Name: "System tools", Tokens: 5371, Percent: 0.5371, Kind: "deferred"}, {Name: "Custom agents", Tokens: 27, Percent: 0.0027},
				{Name: "Memory files", Tokens: 28, Percent: 0.0028}, {Name: "Skills", Tokens: 2067, Percent: 0.2067},
				{Name: "Messages", Tokens: 20, Percent: 0.002, Part: model.PartMessages}, {Name: "Autocompact buffer", Tokens: 33000, Percent: 3.3, Part: model.PartBuffer},
				{Name: "Free space", Tokens: 956184, Percent: 95.6184, Kind: "free"}},
			Lists: []model.ContextList{{Name: "Custom agents", Rows: []model.ContextRow{{Name: "helper", Tokens: 27}}},
				{Name: "Memory files", Rows: []model.ContextRow{{Name: "/tmp/claude/work/CLAUDE.md", Tokens: 28}}}, skills},
			AutoCompact: modelDefault,
		}},
	} {
		got, err := Harness{}.Context(context.Background(), answering(t, answers[i]), "s1")
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		for j := range got.Categories { // shares to a millionth of the window
			got.Categories[j].Percent = float64(int64(got.Categories[j].Percent*1e4+0.5)) / 1e4
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: Context =\n%+v\nwant\n%+v", tc.name, got, tc.want)
		}
	}
}

// The lists are claude's own, undocumented: one it drops or retypes is
// left out, and the rest of the answer stands.
func TestContextSkipsAListItCantRead(t *testing.T) {
	answer := json.RawMessage(`{"categories":[{"id":"messages","name":"Messages","tokens":500,"kind":"used"}],"maxTokens":1000,
		"memoryFiles":{"path":"CLAUDE.md"},"agents":[{"agentType":7}],"skills":{"skillFrontmatter":"none"},
		"mcpTools":[{"name":"mcp__x__y","tokens":12}]}`)
	got, err := Harness{}.Context(context.Background(), answering(t, answer), "s1")
	want := model.ContextUsage{Categories: []model.ContextCategory{{Name: "Messages", Tokens: 500, Percent: 50, Part: model.PartMessages}},
		Lists: []model.ContextList{{Name: "MCP tools", Rows: []model.ContextRow{{Name: "mcp__x__y", Tokens: 12}}}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Context = %+v, %v; want %+v", got, err, want)
	}
	failing := func(context.Context, string, any, any) error { return errors.New("gone") }
	if _, err := (Harness{}).Context(context.Background(), failing, "s1"); err == nil {
		t.Error("a failed call answered")
	}
}

// An answer that leaves the conversation out still has its row, at
// nothing, where claude puts it (before the buffer and the free space): the
// app counts what the conversation holds from the agent's usage, and only
// into a category that is the conversation, so without one the widget's
// rows came to less than its total (a live chat, 2026-11-27). An answer
// without categories gets none.
func TestContextKeepsARowForTheConversation(t *testing.T) {
	answer := json.RawMessage(`{"categories":[
		{"id":"system_prompt","name":"System prompt","tokens":2200,"kind":"used"},
		{"id":"system_tools_deferred","name":"System tools (deferred)","tokens":20100,"kind":"deferred","isDeferred":true},
		{"id":"autocompact_buffer","name":"Autocompact buffer","tokens":33000,"kind":"buffer"},
		{"id":"free_space","name":"Free space","tokens":964800,"kind":"free"}],"maxTokens":1000000}`)
	got, err := Harness{}.Context(context.Background(), answering(t, answer), "s1")
	want := []model.ContextCategory{
		{Name: "System prompt", Tokens: 2200, Percent: 0.22},
		{Name: "System tools", Tokens: 20100, Percent: 2.01, Kind: "deferred"},
		{Name: "Messages", Part: model.PartMessages},
		{Name: "Autocompact buffer", Tokens: 33000, Percent: 3.3, Part: model.PartBuffer},
		{Name: "Free space", Tokens: 964800, Percent: 96.48, Kind: "free"},
	}
	if err != nil || !reflect.DeepEqual(got.Categories, want) {
		t.Errorf("Context = %+v, %v; want %+v", got.Categories, err, want)
	}

	// With nothing after it to come before, it is the last.
	answer = json.RawMessage(`{"categories":[{"id":"skills","name":"Skills","tokens":40,"kind":"used"}],"maxTokens":1000}`)
	got, err = Harness{}.Context(context.Background(), answering(t, answer), "s1")
	want = []model.ContextCategory{{Name: "Skills", Tokens: 40, Percent: 4}, {Name: "Messages", Part: model.PartMessages}}
	if err != nil || !reflect.DeepEqual(got.Categories, want) {
		t.Errorf("Context = %+v, %v; want %+v", got.Categories, err, want)
	}

	// One that has it keeps it as claude gave it, once.
	answer = json.RawMessage(`{"categories":[{"id":"messages","name":"Messages","tokens":0,"kind":"used"},
		{"id":"free_space","name":"Free space","tokens":1000,"kind":"free"}],"maxTokens":1000}`)
	got, err = Harness{}.Context(context.Background(), answering(t, answer), "s1")
	want = []model.ContextCategory{{Name: "Messages", Part: model.PartMessages}, {Name: "Free space", Tokens: 1000, Percent: 100, Kind: "free"}}
	if err != nil || !reflect.DeepEqual(got.Categories, want) {
		t.Errorf("Context = %+v, %v; want %+v", got.Categories, err, want)
	}

	got, err = Harness{}.Context(context.Background(), answering(t, json.RawMessage(`{"categories":[],"maxTokens":1000}`)), "s1")
	if err != nil || len(got.Categories) != 0 {
		t.Errorf("Context of an answer without categories = %+v, %v; want none", got.Categories, err)
	}
}

// Only the categories and the window are read: a field Nushi doesn't read
// that claude retypes can't fail the card.
func TestContextIgnoresAFieldItDoesntRead(t *testing.T) {
	answer := json.RawMessage(`{"categories":[{"id":"messages","name":"Messages","tokens":500,"kind":"used"}],"maxTokens":1000,
		"model":{"id":"opus"},"totalTokens":"many","rawMaxTokens":null,"percentage":"half"}`)
	got, err := Harness{}.Context(context.Background(), answering(t, answer), "s1")
	want := model.ContextUsage{Categories: []model.ContextCategory{{Name: "Messages", Tokens: 500, Percent: 50, Part: model.PartMessages}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Context = %+v, %v; want %+v", got, err, want)
	}
}

// When claude compacts on its own, as its answers said it in the live
// runs of /autocompact (2026-12-14, Claude Code 2.1.346; the keys only,
// beside the categories): its own pick by source, a size the user chose,
// one an environment variable holds, and off.
func TestAutoCompactFromTheAnswer(t *testing.T) {
	for _, tc := range []struct {
		name, answer string
		want         *model.AutoCompact
	}{
		{"before the first turn", `"maxTokens":1000000,"autocompactSource":"model-default","autoWindowAhead":400000,"isAutoCompactEnabled":true`,
			&model.AutoCompact{Enabled: true, Window: 1000000, Auto: true, AutoWindow: 400000, Limit: 1000000}},
		{"claude's pick after it", `"maxTokens":400000,"autocompactSource":"experiment","autoWindow":400000,"isAutoCompactEnabled":true`,
			&model.AutoCompact{Enabled: true, Window: 400000, Auto: true, AutoWindow: 400000}},
		{"a model of 200k", `"maxTokens":200000,"autocompactSource":"auto","isAutoCompactEnabled":true`,
			&model.AutoCompact{Enabled: true, Window: 200000, Auto: true, AutoWindow: 200000, Limit: 200000}},
		{"a size chosen", `"maxTokens":300000,"autocompactSource":"settings","autoWindow":400000,"isAutoCompactEnabled":true`,
			&model.AutoCompact{Enabled: true, Window: 300000, AutoWindow: 400000}},
		{"a project's size", `"maxTokens":250000,"autocompactSource":"settings","isAutoCompactEnabled":true`,
			&model.AutoCompact{Enabled: true, Window: 250000}},
		{"the environment's", `"maxTokens":250000,"autocompactSource":"env","isAutoCompactEnabled":true`,
			&model.AutoCompact{Enabled: true, Window: 250000, FixedBy: "env"}},
		{"off", `"maxTokens":1000000,"autocompactSource":"auto","isAutoCompactEnabled":false`,
			&model.AutoCompact{Window: 1000000, Auto: true, AutoWindow: 1000000, Limit: 1000000}},
		{"a source not known yet", `"maxTokens":600000,"autocompactSource":"account","isAutoCompactEnabled":true`,
			&model.AutoCompact{Enabled: true, Window: 600000}},
		{"no keys", `"maxTokens":1000000`, nil},
		{"no source", `"maxTokens":1000000,"isAutoCompactEnabled":true`, nil},
		{"a source retyped", `"maxTokens":1000000,"autocompactSource":7,"isAutoCompactEnabled":true`, nil},
	} {
		answer := json.RawMessage(`{"categories":[{"id":"messages","name":"Messages","tokens":10,"kind":"used"}],` + tc.answer + `}`)
		got, err := Harness{}.Context(context.Background(), answering(t, answer), "s1")
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if !reflect.DeepEqual(got.AutoCompact, tc.want) {
			t.Errorf("%s: AutoCompact = %+v, want %+v", tc.name, got.AutoCompact, tc.want)
		}
	}
}
