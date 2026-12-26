package chats

import (
	"strings"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/plaintext"
	"github.com/afrase/nushi/internal/secrets"
)

// What a chat that needs the user waits on, in a line, for a list that
// shows the chat but not its transcript (the phone's Needs you). It comes
// with the chat's status, so a list asks for nothing more, and wakes no
// chat: only a running agent waits.

const (
	// maxAsk is the characters of an ask's label: about two lines on a
	// phone at its largest text.
	maxAsk = 160
	// askHead is the bytes of an ask's words a label is made from: those
	// of maxAsk characters, however long each is, and as many again for
	// the blanks between them, which become one.
	askHead = 8 * maxAsk
)

// pendingAskLocked is the ask a list shows of the chat: the oldest in the
// transcript the agent still waits on, so it stays the same while later
// ones come, and the next takes its place once it's answered. None for one
// whose item is gone (rewound past): Waiting alone says the chat waits.
func (c *chat) pendingAskLocked() model.PendingAsk {
	if !c.waitsLocked() {
		return model.PendingAsk{}
	}
	for i := range c.items {
		it := &c.items[i]
		switch {
		case c.waiting[it.ID] != nil:
			return model.PendingAsk{Kind: model.AsksPermission, Label: askLabel(permissionWords(it))}
		case c.questions[it.ID] != nil:
			return model.PendingAsk{Kind: model.AsksQuestion, Label: askLabel(questionWords(it))}
		}
	}
	return model.PendingAsk{}
}

// permissionWords is what a permission prompt asks for: its card's title,
// or for a call to an MCP server, whose title is a raw name, its tool and
// server as the card names them. Never the call's input: a card of a tool
// of Nushi's own reads its file or server out of that, so here it is only
// what the tool does.
func permissionWords(it *model.Item) string {
	switch {
	case isShow(*it):
		return "Show a file or page"
	case isPreviewStart(*it):
		return "Start a dev server"
	case it.MCPServer != "" && it.MCPTool != "":
		return it.MCPTool + " (" + it.MCPServer + ")"
	}
	return it.Title
}

// questionWords is what a question asks, as its card heads it: its first
// field's description (the question itself, where an agent asks several),
// else the message, else that field's title. The note beside a choice
// (OtherFor) is no question of its own. Never an option.
func questionWords(it *model.Item) string {
	var title string
	for _, f := range it.Fields {
		if f.OtherFor != "" {
			continue
		}
		if strings.TrimSpace(f.Description) != "" {
			return f.Description
		}
		title = f.Title
		break
	}
	if strings.TrimSpace(it.Text) != "" {
		return it.Text
	}
	return title
}

// askLabel is an ask's words on one line of at most maxAsk characters:
// what hides or reorders text dropped first, so that nothing splits a
// secret's shape, then what looks secret masked, as in a tool call's text.
func askLabel(words string) string {
	head, whole := secrets.MaskInputHead(plaintext.Text(words, len(words)), askHead)
	line := strings.Join(strings.Fields(head), " ")
	r := []rune(line)
	if len(r) <= maxAsk && whole {
		return line
	}
	return strings.TrimRight(string(r[:min(len(r), maxAsk-1)]), " ") + "…"
}
