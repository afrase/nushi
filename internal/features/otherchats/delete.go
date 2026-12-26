package otherchats

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/tools"
)

// chats_delete deletes chats for good, as the user does with Delete… (ADR
// 0174). Worktrees and branches stay: git removes those, and only Nushi knows
// which other chats work in one, so the answer says. It stands apart from
// chats_archive, as harnesses ask by the tool and its annotations.

const deleteTool = "chats_delete"

var (
	errDeleteArgs = errors.New("chats_delete takes ids, 1 to 20 chats' ids from chats_list, and optionally stop")
	errDeleteSelf = errors.New("that is this chat")
)

// deleteListed is chats_delete as MCP lists it.
func deleteListed() tools.Tool {
	return tools.Tool{Name: deleteTool, Annotations: &tools.Annotations{DestructiveHint: true}, Description: "Deletes Nushi chats for good, each with its scratch folder and its agent's history of it. " +
		"It can't be undone. Use it only when the user asks to delete; to tidy up, use chats_archive. " +
		"ids are chats from chats_list, archived ones too, 20 at most, never this chat. " +
		"A chat where something runs or waits is left alone, and the answer says why; stop true ends what runs. " +
		"Worktrees and branches stay: the answer names them, and the other chats that work there.",
		InputSchema: tools.Schema(idsSchema("Chats' ids, from chats_list.")+`,`+stopSchema, "ids")}
}

// deletedChat is a chat chats_delete deleted: how many files went with its
// scratch folder, and what stays.
type deletedChat struct {
	ID        string         `json:"id"`
	Title     string         `json:"title"`
	Files     int            `json:"files,omitempty"`
	Unread    bool           `json:"unread,omitempty"`
	Note      string         `json:"note,omitempty"`
	Worktrees []leftWorktree `json:"worktrees,omitempty"`
}

// leftWorktree is a deleted chat's worktree, which stays, and the titles of
// the chats that work in it, archived ones too.
type leftWorktree struct {
	Path   string   `json:"path"`
	Branch string   `json:"branch,omitempty"`
	UsedBy []string `json:"used_by,omitempty"`
}

// remove is chats_delete for the chat g names.
func (s *Set) remove(ctx context.Context, g tools.Grant, raw json.RawMessage) (string, error) {
	var args struct {
		IDs  []string `json:"ids"`
		Stop bool     `json:"stop"`
	}
	if err := tools.Decode(raw, &args, "ids", "stop"); err != nil || !goodIDs(args.IDs) {
		return "", errDeleteArgs
	}
	records, err := s.chats.List()
	if err != nil {
		return "", errList
	}
	by := askedBy(g, records, args.Stop)
	out := struct {
		Deleted []deletedChat `json:"deleted"`
		Left    []leftChat    `json:"left,omitempty"`
	}{}
	var titles []string
	out.Left = s.each(ctx, deleteTool, args.IDs, records, func(r model.ChatRecord) error {
		if r.ID == g.Chat {
			return errDeleteSelf
		}
		d, err := s.chats.DeleteBy(ctx, r.ID, by)
		if err != nil {
			return whyLeft(err, r.ID, "Nushi couldn't delete it")
		}
		done := deletedChat{ID: r.ID, Title: title(r), Files: d.Files, Unread: r.Done, Note: d.Note}
		for _, w := range d.Worktrees {
			done.Worktrees = append(done.Worktrees, leftWorktree{Path: w.Path, Branch: w.Branch})
		}
		out.Deleted = append(out.Deleted, done)
		titles = append(titles, done.Title)
		return nil
	})
	if len(out.Deleted) == 0 {
		return "", nothingDoneError{did: "deleted", left: out.Left}
	}
	s.sayWhoWorksThere(out.Deleted)
	s.sayDone(g, "Deleted", titles)
	return marshal(out), nil
}

// sayWhoWorksThere fills in the chats that work in the worktrees left behind.
// It is asked once all are deleted, so none of those is named.
func (s *Set) sayWhoWorksThere(deleted []deletedChat) {
	if !slices.ContainsFunc(deleted, func(d deletedChat) bool { return len(d.Worktrees) > 0 }) {
		return
	}
	records, err := s.chats.List()
	if err != nil {
		return // the paths are there, and git says the rest
	}
	for _, d := range deleted {
		for i := range d.Worktrees {
			w := &d.Worktrees[i]
			for _, r := range records {
				if realpath.Within(r.Folder, w.Path) {
					w.UsedBy = append(w.UsedBy, shortTitle(title(r)))
				}
			}
		}
	}
}
