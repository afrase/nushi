package otherchats

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/tools"
)

// chat_rename sets a chat's title as the user's Rename does (ADR 0170's
// amendment of 2026-12-22). It sends nothing to an agent, so it is there
// whatever the setting for messages says, and counts against no budget;
// its answer has the old title, to put back. A chat's own title that is no
// title an agent may give comes cut (ownTitle), and given back takes the
// name off, so the chat shows it whole again.

const renameTool = "chat_rename"

var (
	errRenameArgs      = errors.New("chat_rename takes title, the chat's new title, and optionally id, a chat's id from chats_list")
	errRenameNoChat    = errors.New("No open chat has this id. chats_list lists them; side chats can't be renamed.") //nolint:revive // shown as it is
	errRenameArchived  = errors.New("That chat is archived. Only an open chat can be renamed.")                      //nolint:revive // shown as it is
	errRenameAssistant = errors.New("The assistant's chat keeps its name.")                                          //nolint:revive // shown as it is
	errRenameFailed    = errors.New("Nushi couldn't rename that chat.")                                              //nolint:revive // shown as it is
)

// renameListed is chat_rename as MCP lists it. Its annotations are what it
// does: it writes, a name alone, which can be put back, and the same call
// twice changes nothing more.
func renameListed() tools.Tool {
	return tools.Tool{Name: renameTool, Annotations: &tools.Annotations{IdempotentHint: true}, Description: "Renames a Nushi chat: sets the title the user sees in the sidebar, " +
		"as the user's own Rename does. Use it when the user asks for a rename. id is a chat from chats_list; left out, this chat. " +
		"It changes only the title, and works on open chats, not archived ones, side chats or the assistant's. Returns the new title and the old one, which as title puts it back.",
		InputSchema: tools.Schema(fmt.Sprintf(`"title":{"type":"string","minLength":1,"maxLength":%d,"description":"The new title: one line, a few words, what sets the chat apart first."},`+
			`"id":{"type":"string","maxLength":%d,"description":"The chat's id, from chats_list; this chat when left out."}`, maxTitle, maxID), "title")}
}

// renameResult is chat_rename's answer: the chat, its title now, and the
// one it had, a name the user gave it whole.
type renameResult struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Old   string `json:"old"`
}

// rename is chat_rename for the chat g names, whose side session acts for
// it.
func (s *Set) rename(g tools.Grant, raw []byte) (string, error) {
	var args struct {
		ID    *string `json:"id"`
		Title string  `json:"title"`
	}
	if err := tools.Decode(raw, &args, "id", "title"); err != nil || args.ID != nil && (*args.ID == "" || len(*args.ID) > maxID) {
		return "", errRenameArgs
	}
	id := g.Chat
	if args.ID != nil {
		id = *args.ID
	}
	records, err := s.chats.List()
	if err != nil {
		return "", errList
	}
	i := slices.IndexFunc(records, func(r model.ChatRecord) bool { return r.ID == id })
	switch {
	case i < 0:
		return "", errRenameNoChat
	case records[i].Assistant:
		return "", errRenameAssistant
	case records[i].Archived:
		return "", errRenameArchived
	}
	own, cut := ownTitle(records[i].Title)
	name, err := titleOf(args.Title)
	shown := name
	if cut && own != "" && strings.TrimSpace(args.Title) == own {
		name, shown = "", own
	} else if err != nil {
		return "", err
	}
	if err := s.chats.Rename(id, name); err != nil {
		slog.Warn("chat_rename", "chat", id, "err", err)
		return "", errRenameFailed
	}
	return marshal(renameResult{ID: id, Title: shown, Old: cmp.Or(records[i].Name, own)}), nil
}
