package chats

import (
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// This file translates the agent's ACP updates to the events a chat takes
// (model.AgentEvent; applyLocked in apply.go): it reads what the harness
// says of an update beyond ACP, and knows a replay's updates and a
// subagent's session's from the chat's own.

// update takes one of the agent's updates. from is the subagent's session it
// came on, if it did (children.go): only its steps are taken, as the steps
// of the subagent call it works for.
func (c *chat) update(n *acp.SessionNotification, from *child) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.updateLocked(n, from)
}

func (c *chat) updateLocked(n *acp.SessionNotification, from *child) {
	replayed := slices.Contains(replayKinds, n.Update.SessionUpdate)
	if c.outlived && replayed {
		return // session/load's replay of a transcript the chat still has
	}
	parent, ok := c.stepOfLocked(n, from)
	if !ok {
		return
	}
	if c.replaying && replayed { // it goes aside, to be merged with the copy
		c.items, c.replay, c.muted = c.replay, c.items, true
		defer func() { c.items, c.replay, c.muted = c.replay, c.items, false }()
	}
	if c.taskLocked(n.Update) {
		return // a task's word, told on its call: no step of the agent's work
	}
	c.guessOwnTurnLocked(n.Update, parent)
	c.stirOwnTurnLocked()
	c.translateLocked(n.Update, parent)
}

// translateLocked applies what an update says as the chat's events. An
// update can depend on the ones before it (a call's says only what
// changed), so it is read as it comes, against the chat as it stands.
// parent is the subagent call it is a step of, when its session says.
func (c *chat) translateLocked(u acp.SessionUpdate, parent string) {
	switch u.SessionUpdate {
	case "user_message_chunk": // replayed by session/load
		c.chunkLocked(model.UserMessage, u.UserMessageChunk, "")
	case "agent_message_chunk":
		c.chunkLocked(model.AgentMessage, u.AgentMessageChunk, parent)
	case "agent_thought_chunk":
		c.chunkLocked(model.Thought, u.AgentThoughtChunk, parent)
	case "plan":
		plan := make([]model.PlanEntry, 0, len(u.Plan.Entries))
		for _, e := range u.Plan.Entries {
			plan = append(plan, model.PlanEntry{Content: e.Content, Status: string(e.Status)})
		}
		c.applyLocked(model.PlanSet{Entries: plan})
	case "tool_call":
		c.applyLocked(model.CallChanged{Item: c.calledLocked(u.ToolCall, parent)})
	case "tool_call_update":
		if it := c.itemLocked(string(u.ToolCallUpdate.ToolCallID)); it != nil {
			c.applyLocked(model.CallChanged{Item: c.updatedLocked(*it, u.ToolCallUpdate)})
		}
	case "available_commands_update":
		listed := []model.Command{}
		for _, a := range u.AvailableCommandsUpdate.AvailableCommands {
			cmd := model.Command{Name: a.Name, Description: a.Description}
			if a.Input != nil && a.Input.Unstructured != nil {
				cmd.Hint = a.Input.Unstructured.Hint
			}
			listed = append(listed, cmd)
		}
		// One it can't run here is neither shown nor remembered.
		c.applyLocked(model.CommandsListed{Commands: c.kind.offered(listed)})
	case "config_option_update":
		c.applyLocked(model.OptionsListed{Options: c.optionsLocked(u.ConfigOptionUpdate.ConfigOptions)})
	case "current_mode_update":
		c.applyLocked(model.ModeChanged{Mode: string(u.CurrentModeUpdate.CurrentModeID)})
	case "usage_update":
		// The agent's own turn ends with the usage_update its harness says
		// ends it (Transcript.OwnTurnEnded); without a Transcript, any,
		// unless the agent tells its turns (TurnTeller).
		t := c.kind.transcript
		ends := t == nil && !c.ownTold || t != nil && t.OwnTurnEnded(u.UsageUpdate)
		c.applyLocked(c.kind.usageTold(u.UsageUpdate))
		c.limitsInLocked(u.UsageUpdate.Meta)
		if ends {
			c.applyLocked(model.TurnEnded{})
		}
	case "session_info_update":
		c.toldTurnLocked(u.SessionInfoUpdate.Meta)
		c.limitsInLocked(u.SessionInfoUpdate.Meta) // before there is usage to report
		if t := c.toldTitleLocked(u.SessionInfoUpdate); t != "" {
			c.applyLocked(model.Titled{Title: t})
		}
	}
}

// toldTitleLocked is the title an update gives the session, "" for none. One
// cleared (null) is left as it was, and so is a fork's own for the session
// it was forked from.
func (c *chat) toldTitleLocked(u *acp.SessionInfoUpdate) string {
	v := u.Title.Value
	if v == nil {
		return ""
	}
	// Without Nushi's notes: an agent that titles a session by its
	// first message (Codex) takes a note before it, such as another
	// chat's <nushi-from-chat/> (from_chat.go). One of notes alone
	// (an ended turn's label) gives none.
	t := strings.TrimSpace(unnotedText(strings.TrimLeftFunc(*v, unicode.IsSpace)))
	if c.kind.transcript != nil && c.kind.transcript.ForkTitle(t, c.record.Title) {
		return ""
	}
	return t
}

// calledLocked is the call a tool_call says, whole.
func (c *chat) calledLocked(t *acp.ToolCall, parent string) model.Item {
	it := model.Item{ID: string(t.ToolCallID), Kind: model.ToolCall, Title: t.Title,
		ToolKind: string(t.Kind), Status: string(t.Status), Paths: c.paths(t.Locations), Parent: parent}
	c.setOutput(&it, t.Content)
	c.toolCallLocked(&it, t.Meta, t.RawInput)
	keepRaw(&it, t.RawInput, t.RawOutput)
	return it
}

// updatedLocked is it, a call of the chat's, with what a tool_call_update
// says changed.
func (c *chat) updatedLocked(it model.Item, t *acp.ToolCallUpdate) model.Item {
	if t.Title != "" {
		it.Title = t.Title
	}
	if t.Kind != "" {
		it.ToolKind = string(t.Kind)
	}
	if t.Status != "" {
		it.Status = string(t.Status)
	}
	if t.Locations != nil {
		it.Paths = c.paths(t.Locations)
	}
	if own := c.toolCallLocked(&it, t.Meta, t.RawInput); !own && t.Content != nil {
		c.setOutput(&it, t.Content)
	}
	keepRaw(&it, t.RawInput, t.RawOutput)
	return it
}

// stepOfLocked says whether to take an update, and which subagent call it
// is a step of when it came on a subagent's session (from): only its steps
// are taken, and not as replayed (the copy has them, as for an agent
// without such sessions).
func (c *chat) stepOfLocked(n *acp.SessionNotification, from *child) (parent string, ok bool) {
	if from == nil {
		return "", true
	}
	if !slices.Contains(stepKinds, n.Update.SessionUpdate) || c.replaying {
		return "", false
	}
	return c.childOfLocked(from, string(n.SessionID)), true
}

// parentLocked is the subagent tool call an update comes from, if one
// does (see Subagents.Parent).
func (c *chat) parentLocked(u acp.SessionUpdate) string {
	sub := c.kind.subagents
	if sub == nil {
		return ""
	}
	switch {
	case u.AgentMessageChunk != nil:
		return sub.Parent(u.AgentMessageChunk.Meta)
	case u.AgentThoughtChunk != nil:
		return sub.Parent(u.AgentThoughtChunk.Meta)
	case u.ToolCall != nil:
		return sub.Parent(u.ToolCall.Meta)
	case u.ToolCallUpdate != nil:
		if it := c.itemLocked(string(u.ToolCallUpdate.ToolCallID)); it != nil {
			return it.Parent
		}
		return sub.Parent(u.ToolCallUpdate.Meta)
	}
	return ""
}

// chunkLocked applies a chunk of a message, its text or an image: a piece
// of it, or a notice of the agent's own (NoticeReader). parent is the
// subagent call it is a step of, when its session says (else its _meta
// may).
func (c *chat) chunkLocked(kind model.ItemKind, m *acp.ContentChunk, parent string) {
	c.sentLocked(m)
	p := model.MessagePiece{Kind: kind, ID: string(m.MessageID), Parent: parent}
	switch {
	case m.Content.Text != nil:
		p.Text = m.Content.Text.Text
	case m.Content.Image != nil:
		img, ok := image(m.Content.Image)
		if !ok {
			return
		}
		p.Images = []model.Image{img}
	default:
		return
	}
	if kind == model.Thought && p.ID != "" {
		p.ID = "thought-" + p.ID // a thought may share its message's id
	}
	if c.kind.subagents != nil && parent == "" {
		p.Parent = c.kind.subagents.Parent(m.Meta)
	}
	if t := c.kind.transcript; t != nil && kind == model.UserMessage && t.Interrupted(p.Text) {
		return
	}
	if r := c.kind.notices; r != nil && kind == model.AgentMessage && p.Parent == "" && p.Text != "" {
		if n, ok := r.Notice(m.Meta, p.Text); ok {
			c.applyLocked(n)
			return
		}
	}
	if c.muted && kind != model.Thought {
		p.Sent = model.SentAt(m.Meta) // a zero time when not told: not known
	}
	c.applyLocked(p)
}

// sentLocked keeps when a replayed message was sent, as the first of its
// chunks to tell it says (SentReader), by the message's id whatever the
// chunk's kind: a message that begins with thinking tells it on its
// thought, and its text takes it (restoreLocked).
func (c *chat) sentLocked(m *acp.ContentChunk) {
	if !c.replaying || c.kind.sentReader == nil || m.MessageID == "" {
		return
	}
	id := string(m.MessageID)
	if _, told := c.replaySent[id]; told {
		return
	}
	if at := c.kind.sentReader.Sent(m.Meta); !at.IsZero() {
		if c.replaySent == nil {
			c.replaySent = map[string]time.Time{}
		}
		c.replaySent[id] = at
	}
}

// toolCallLocked adds what the agent tells of a tool call beyond ACP (see
// ToolReader), and where the main agent works once it completes (see
// worksInLocked).
func (c *chat) toolCallLocked(it *model.Item, meta Meta, input json.RawMessage) (ownText bool) {
	own := c.kind.toolReader != nil && c.kind.toolReader.ToolCall(it, meta, input)
	c.worksInLocked(it, meta)
	if c.kind.compactions != nil && c.kind.compactions.Compaction(meta) {
		it.Compaction = true // for good: a later update's _meta needn't say it again
	}
	return own
}

// setOutput sets a tool call's output from its content: the text as
// markdown, its diffs and images apart. A terminal shows nothing: Nushi
// offers agents none, so a command's output comes in the agent's _meta
// (ToolReader).
func (c *chat) setOutput(it *model.Item, content []acp.ToolCallContent) {
	var parts []string
	var diffs []model.FileChange
	var images []model.Image
	for _, tc := range content {
		switch {
		case tc.Content != nil && tc.Content.Content.Text != nil:
			parts = append(parts, tc.Content.Content.Text.Text)
		case tc.Content != nil && tc.Content.Content.Image != nil:
			if img, ok := image(tc.Content.Content.Image); ok {
				images = append(images, img)
			}
		case tc.Diff != nil:
			d := tc.Diff
			// No old text is a new file, "" an empty one (ACP's Diff).
			status, old := "added", ""
			if d.OldText != nil {
				status, old = "modified", *d.OldText
			}
			diffs = append(diffs, model.FileChange{Path: c.rel(d.Path), Status: status, Old: old, New: d.NewText})
		}
	}
	it.Text, it.Diffs, it.Images = strings.Join(parts, "\n\n"), diffs, images
	if r := c.kind.outputReader; r != nil {
		r.Output(it)
	}
}

// image decodes an image the agent sent, and takes its hash and size once,
// beside the decoding (model.Image.Hash); one given only by URI is left
// out.
func image(i *acp.ImageContent) (model.Image, bool) {
	data, err := base64.StdEncoding.DecodeString(i.Data)
	if err != nil || len(data) == 0 {
		return model.Image{}, false
	}
	return described(model.Image{MimeType: i.MimeType, Data: data}), true
}

func (c *chat) paths(locs []acp.ToolCallLocation) []string {
	var out []string
	for _, l := range locs {
		out = append(out, c.rel(l.Path))
	}
	return out
}

// rel makes path relative to the chat's folder when it is inside it.
func (c *chat) rel(path string) string {
	if r, err := filepath.Rel(c.record.Folder, path); err == nil && filepath.IsLocal(r) {
		return r
	}
	return path
}
