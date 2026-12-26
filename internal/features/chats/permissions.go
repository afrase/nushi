package chats

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/secrets"
)

// entryName is the name a preview_start call's input gives: `name`,
// inside `arguments` on Codex; "" when it gives none. The keys are read
// as written, as the app's card reads them and the tool takes them
// (tools.Decode), not without case as encoding/json would.
func entryName(input string) string {
	var in map[string]json.RawMessage
	if json.Unmarshal([]byte(input), &in) != nil {
		return ""
	}
	if args, ok := in["arguments"]; ok && string(args) != "null" { // as the app's `arguments ?? input`
		in = nil // the arguments alone
		if json.Unmarshal(args, &in) != nil {
			return ""
		}
	}
	var name string
	if json.Unmarshal(in["name"], &name) != nil {
		return ""
	}
	return name
}

// saysWhat is an ask's title with what it would run or touch after it: the
// command in its input, masked as an input is, else its files, unless its
// title says them already or its diffs show them. An ask for a call the
// agent never showed (a Codex subagent's) may be titled only "Run command".
func saysWhat(ask model.Item, input json.RawMessage, paths []string) string {
	var in map[string]json.RawMessage // its keys as written, as entryName reads them
	_ = json.Unmarshal(input, &in)
	var what string
	_ = json.Unmarshal(in["command"], &what) // an input of another shape names no command
	what = strings.TrimSpace(what)
	said := ask.Title == what || ask.Title == "$ "+what || strings.HasSuffix(ask.Title, "`"+what+"`")
	if what == "" && len(ask.Diffs) == 0 {
		what = strings.Join(paths, ", ")
		// Said only as words of its own: "Edit cocoa" doesn't say coa.
		before, ends := strings.CutSuffix(strings.TrimRight(ask.Title, "`"), what)
		said = ends && (before == "" || strings.ContainsAny(before[len(before)-1:], " `/"))
	}
	if what == "" || said {
		return ask.Title
	}
	what, whole := secrets.MaskInputHead(what, shellCap)
	if !whole {
		what += "\n…"
	}
	if ask.Title == "" {
		return what
	}
	return ask.Title + ": " + what
}

// requestPermission shows the agent's permission prompt and waits for the
// user's answer. Nushi never answers one itself.
func (c *chat) requestPermission(ctx context.Context, req *acp.RequestPermissionRequest) (*acp.RequestPermissionResponse, error) {
	item := model.Item{Kind: model.Permission, Status: "pending", Title: req.ToolCall.Title}
	for _, o := range req.Options {
		item.Options = append(item.Options, model.Option{ID: string(o.OptionID), Name: o.Name, Kind: string(o.Kind)})
	}
	answer := make(chan string, 1)
	c.mu.Lock()
	c.setOutput(&item, req.ToolCall.Content) // under the lock: it reads the chat's folder
	if t := c.kind.askTitler; t != nil {
		item.Title = t.AskTitle(item.Title, string(req.ToolCall.Kind), c.paths(req.ToolCall.Locations))
	}
	call := c.itemLocked(string(req.ToolCall.ToolCallID))
	if call != nil {
		if item.Title == "" {
			item.Title = call.Title
		}
		if item.Text == "" && item.Diffs == nil {
			item.Text, item.Diffs = call.Text, call.Diffs
		}
		item.MCPServer, item.MCPTool = call.MCPServer, call.MCPTool
	}
	// An ask for a call not seen: its harness reads the request's.
	c.mcpLocked(&item, req.ToolCall.Meta, req.ToolCall.RawInput)
	if call == nil && item.MCPServer == "" { // no row above the card says what it would do
		item.Title = saysWhat(item, req.ToolCall.RawInput, c.paths(req.ToolCall.Locations))
	}
	if item.MCPServer == ToolsServer { // the card says which file, server or chats: what's being allowed (ADR 0068, 0100, 0174)
		item.Input = inputText(req.ToolCall.RawInput)
		if item.Input == "" && call != nil {
			item.Input = call.Input
		}
		// A call without arguments is about its own chat, one whose
		// arguments aren't known may be about any: the card tells them apart.
		if raw := bytes.TrimSpace(req.ToolCall.RawInput); item.Input == "" && string(raw) == "{}" {
			item.Input = "{}"
		}
	}
	askID := ""
	if isPreviewStart(item) { // and the command it runs, read outside the lock (Servers.Command)
		chatID := c.id
		if c.parent != nil {
			chatID = c.parent.id // a side chat's tools are its chat's
		}
		// The name is read from the call's raw input, not item.Input, which
		// is display text: a name that looks secret is masked there, and the
		// card would ask about no entry while the start runs the real one.
		// Codex's request has no input, and its call's is masked as well;
		// the servers take a name no entry could have as none, so that
		// card's start is refused.
		input := req.ToolCall.RawInput
		if empty(bytes.TrimSpace(input)) {
			input = json.RawMessage(item.Input)
		}
		// A stop meanwhile cancelled what the agent waits on; this ask,
		// not yet a card, is one of them (ACP's cancel).
		drops := c.drops
		c.mu.Unlock()
		item.ServerCommand, askID = c.svc.serverCommand(chatID, entryName(string(input)))
		c.mu.Lock()
		if c.drops != drops {
			c.mu.Unlock()
			c.svc.serverAnswered(askID, false)
			return &acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{Cancelled: true}}, nil
		}
	}
	id := c.addLocked(item)
	c.waiting[id] = answer
	callID := string(req.ToolCall.ToolCallID)
	c.askedLocked(callID)
	c.statusChangedLocked()
	c.mu.Unlock()

	var picked string
	select {
	case picked = <-answer:
	case <-ctx.Done():
	}
	if askID != "" { // before the agent hears it, and runs the start that follows
		c.svc.serverAnswered(askID, allows(item.Options, picked))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.waiting, id)
	c.statusChangedLocked()
	c.permittedLocked(callID, allows(item.Options, picked))
	it := c.itemLocked(id) // nil once rewound or reloaded past
	if picked == "" {
		if it != nil {
			it.Status = "cancelled"
			c.publishLocked(*it)
		}
		return &acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{Cancelled: true}}, nil
	}
	if it != nil {
		it.Status, it.Answer = "answered", picked
		c.publishLocked(*it)
	}
	return &acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{
		Selected: &acp.SelectedPermissionOutcome{OptionID: acp.PermissionOptionID(picked)},
	}}, nil
}

// allows says whether the option picked allows the call (ACP's allow_once
// or allow_always); "" is cancelled.
func allows(options []model.Option, picked string) bool {
	i := slices.IndexFunc(options, func(o model.Option) bool { return o.ID == picked })
	return picked != "" && i >= 0 && strings.HasPrefix(options[i].Kind, "allow")
}

// AnswerPermission sends the user's pick for a pending permission prompt.
func (s *Service) AnswerPermission(chatID, itemID, optionID string) error {
	c, err := s.reopened(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	answer, it := c.waiting[itemID], c.itemLocked(itemID)
	if answer == nil || it == nil {
		return fmt.Errorf("no pending permission prompt %q", itemID)
	}
	if !slices.ContainsFunc(it.Options, func(o model.Option) bool { return o.ID == optionID }) {
		return fmt.Errorf("the prompt has no option %q", optionID)
	}
	delete(c.waiting, itemID)
	answer <- optionID
	return nil
}

// A prompt or question is answered only by the agent that asked it, while
// it waits: once that agent stops (sleep, a crash, the daemon's restart) it
// ends "cancelled", saved, and a resumed agent that wants an answer asks
// again, with a card of its own.

// asking says an item is a permission prompt or a question still pending.
func asking(it model.Item) bool {
	return (it.Kind == model.Permission || it.Kind == model.Question) && it.Status == "pending"
}

// liveLocked says the agent still waits on the prompt or question id.
func (c *chat) liveLocked(id string) bool {
	return c.waiting[id] != nil || c.questions[id] != nil
}

// waitsLocked says whether the agent waits on the user: a permission
// prompt or a question.
func (c *chat) waitsLocked() bool {
	return len(c.waiting)+len(c.questions) > 0
}

// dropPromptsLocked cancels the prompts and questions the agent waits on,
// as ACP asks of a client that stops a turn: each request answers
// "cancelled" and marks its item so once it has the lock.
func (c *chat) dropPromptsLocked() {
	c.drops++
	if !c.waitsLocked() {
		return
	}
	for _, answer := range c.waiting {
		answer <- ""
	}
	for _, answer := range c.questions {
		close(answer)
	}
	clear(c.waiting)
	clear(c.questions)
	c.statusChangedLocked()
}

// endPromptsLocked marks the pending prompts and questions no agent waits
// on cancelled (left by an agent that stopped, or by a copy written before
// it did), and tells the app.
func (c *chat) endPromptsLocked() {
	for i, it := range c.items {
		if asking(it) && !c.liveLocked(it.ID) {
			c.items[i].Status = "cancelled"
			c.publishLocked(c.items[i])
		}
	}
}
