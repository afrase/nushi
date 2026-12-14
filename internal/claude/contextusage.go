package claude

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/afrase/claude-acp-go/claudeacp"
	"github.com/afrase/claude-acp-go/claudeagent"

	"github.com/afrase/nushi/internal/model"
)

// Context asks Claude's Go agent, through call, what fills the session's
// context: claude's get_context_usage (claudeacp.ContextUsageMethod), so
// no turn, no fork and nothing written to the transcript (ADR 0017). It
// asks "full": a "summary" answer has no category for the conversation
// (docs/facts/claude.md).
//
// A category is classified on claude's kind and id, never its English
// name, which is shown as claude words it but for a trailing
// " (deferred)" (the app adds that to a deferred row itself). Its share
// is of maxTokens, the window, as /context's table gave it (a free space
// of 954.3k showed as 95.4% of 1m), so the free space and the buffer
// count too. Markdown is left empty: the app shows it only for an answer
// without categories, and has since before API 120.
func (Harness) Context(ctx context.Context, call func(ctx context.Context, method string, params, result any) error, sessionID string) (model.ContextUsage, error) {
	var raw json.RawMessage
	if err := call(ctx, claudeacp.ContextUsageMethod, claudeacp.ContextUsageRequest{SessionID: sessionID, Detail: "full"}, &raw); err != nil {
		return model.ContextUsage{}, err
	}
	var u struct { // only what's read: one claude retypes can't fail the card
		Categories []claudeagent.ContextCategory `json:"categories"`
		MaxTokens  int                           `json:"maxTokens"`
	}
	if err := json.Unmarshal(raw, &u); err != nil {
		return model.ContextUsage{}, err
	}
	out := model.ContextUsage{Lists: contextLists(raw), AutoCompact: autoCompact(raw)}
	for _, c := range u.Categories {
		cat := model.ContextCategory{Name: strings.TrimSuffix(c.Name, " (deferred)"), Tokens: int64(c.Tokens)}
		if u.MaxTokens > 0 {
			cat.Percent = float64(c.Tokens) * 100 / float64(u.MaxTokens)
		}
		switch {
		case c.Kind == "free":
			cat.Kind = "free"
		case c.Kind == "deferred" || c.IsDeferred: // listed, loaded on demand
			cat.Kind = "deferred"
		}
		switch {
		case c.ID == "messages":
			cat.Part = model.PartMessages
		case c.Kind == "buffer":
			cat.Part = model.PartBuffer
		}
		out.Categories = append(out.Categories, cat)
	}
	out.Categories = withConversation(out.Categories)
	return out, nil
}

// withConversation is cats with a row for the conversation. claude's answer
// can leave it out (docs/facts/claude.md), and the app counts what the
// conversation holds from the agent's usage only into a category that is
// the conversation: without one the widget's rows came to less than its
// total. The row is at nothing, named as claude names it, where claude
// puts it: before the buffer and the free space. An answer without
// categories gets none.
func withConversation(cats []model.ContextCategory) []model.ContextCategory {
	if len(cats) == 0 || slices.ContainsFunc(cats, func(c model.ContextCategory) bool { return c.Part == model.PartMessages }) {
		return cats
	}
	at := slices.IndexFunc(cats, func(c model.ContextCategory) bool { return c.Part == model.PartBuffer || c.Kind == "free" })
	if at < 0 {
		at = len(cats)
	}
	return slices.Insert(cats, at, model.ContextCategory{Name: "Messages", Part: model.PartMessages})
}

// autoCompact reads when claude compacts on its own from its answer
// (docs/facts/claude.md's /autocompact): maxTokens is the window it
// compacts at, isAutoCompactEnabled false says it doesn't, and
// autocompactSource says where the window comes from. "model-default",
// "experiment" and "auto" are claude's own pick: "auto" the model's whole
// window, as "model-default" is before the first turn, when
// autoWindowAhead says where the pick goes after it; "experiment" the
// pick in autoWindow. "settings" is a size the user chose, in whichever
// settings file; "env" is CLAUDE_CODE_AUTO_COMPACT_WINDOW, which claude
// says /autocompact can't change. A source not known yet reads as chosen.
// An answer without the keys (an older claude, or a retyped one) gives
// nil, so the app offers nothing for it.
func autoCompact(raw json.RawMessage) *model.AutoCompact {
	var a struct {
		Enabled    *bool   `json:"isAutoCompactEnabled"`
		Source     *string `json:"autocompactSource"`
		MaxTokens  int64   `json:"maxTokens"`
		AutoWindow int64   `json:"autoWindow"`
		Ahead      int64   `json:"autoWindowAhead"`
	}
	if json.Unmarshal(raw, &a) != nil || a.Enabled == nil || a.Source == nil || a.MaxTokens <= 0 {
		return nil
	}
	out := &model.AutoCompact{Enabled: *a.Enabled, Window: a.MaxTokens, AutoWindow: max(a.AutoWindow, 0)}
	if out.AutoWindow == 0 {
		out.AutoWindow = max(a.Ahead, 0)
	}
	switch *a.Source {
	case "model-default", "auto":
		out.Auto, out.Limit = true, a.MaxTokens
		if out.AutoWindow == 0 {
			out.AutoWindow = a.MaxTokens
		}
	case "experiment":
		out.Auto = true
	case "env":
		out.FixedBy = "env"
	}
	return out
}

// contextLists reads the lists in claude's answer that /context put under
// its categories, in /context's order and named as the card named its
// headings: "MCP tools" (each tool's name), "Custom agents" (each agent's
// type), "Memory files" (each file's path) and "Skills" (each skill's
// name). They are claude's own, undocumented shape: one it leaves out or
// retypes is skipped, never an error for the card; one without rows is
// left out, as /context had no table for it.
func contextLists(raw json.RawMessage) []model.ContextList {
	var a map[string]json.RawMessage
	_ = json.Unmarshal(raw, &a) // the categories decoded, so it's an object
	var skills struct {
		Frontmatter json.RawMessage `json:"skillFrontmatter"`
	}
	_ = json.Unmarshal(a["skills"], &skills) // none when retyped
	var out []model.ContextList
	add := func(l model.ContextList) {
		if len(l.Rows) > 0 {
			out = append(out, l)
		}
	}
	add(contextList(a["mcpTools"], "MCP tools", func(r struct {
		Name   string `json:"name"`
		Tokens int64  `json:"tokens"`
	}) model.ContextRow {
		return model.ContextRow{Name: r.Name, Tokens: r.Tokens}
	}))
	add(contextList(a["agents"], "Custom agents", func(r struct {
		AgentType string `json:"agentType"`
		Tokens    int64  `json:"tokens"`
	}) model.ContextRow {
		return model.ContextRow{Name: r.AgentType, Tokens: r.Tokens}
	}))
	add(contextList(a["memoryFiles"], "Memory files", func(r struct {
		Path   string `json:"path"`
		Tokens int64  `json:"tokens"`
	}) model.ContextRow {
		return model.ContextRow{Name: r.Path, Tokens: r.Tokens}
	}))
	add(contextList(skills.Frontmatter, "Skills", func(r struct {
		Name   string `json:"name"`
		Tokens int64  `json:"tokens"`
	}) model.ContextRow {
		return model.ContextRow{Name: r.Name, Tokens: r.Tokens}
	}))
	return out
}

// contextList is the list named name of data's rows, each read by row;
// none when data isn't an array of rows as T has them.
func contextList[T any](data json.RawMessage, name string, row func(T) model.ContextRow) model.ContextList {
	var rows []T
	if err := json.Unmarshal(data, &rows); err != nil {
		return model.ContextList{}
	}
	l := model.ContextList{Name: name}
	for _, r := range rows {
		l.Rows = append(l.Rows, row(r))
	}
	return l
}
