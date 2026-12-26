package otherchats

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/tools"
)

// chats_archive archives chats and brings them back, as the user does in the
// sidebar (ADR 0174). It sends no agent anything, so it is there whatever the
// setting for messages says, and counts against no budget. The calling chat
// goes once its turn has ended.

const archiveTool = "chats_archive"

var (
	errArchiveArgs = errors.New("chats_archive takes ids, 1 to 20 chats' ids from chats_list (this chat when left out), and optionally archived and stop")
	errSideArchive = errors.New("a side chat can't archive the chat beside it")
)

// archiveListed is chats_archive as MCP lists it. Its annotations are what it
// does: all of it can be undone, and the same call twice changes nothing more.
func archiveListed() tools.Tool {
	return tools.Tool{Name: archiveTool, Annotations: &tools.Annotations{IdempotentHint: true}, Description: "Archives Nushi chats, or with archived false brings them back. " +
		"Archiving ends a chat's agent and terminals and keeps its conversation, its side chat and its files. Use it when the user asks. " +
		"ids are chats from chats_list, 20 at most; left out, this chat, which is archived once its turn has ended. " +
		"A chat where something runs or waits is left alone, and the answer says why; stop true ends what runs. " +
		"Returns what changed, with was, the values before, and unread where the user hasn't seen the last answer.",
		InputSchema: tools.Schema(idsSchema("Chats' ids, from chats_list; this chat when left out.") +
			`,"archived":{"type":"boolean","description":"False brings back; true when left out."},` + stopSchema)}
}

// archivedChat is a chat chats_archive changed. Later says it is the calling
// one, which goes as its turn ends.
type archivedChat struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Was    *wasThen `json:"was,omitempty"`
	Unread bool     `json:"unread,omitempty"`
	Later  bool     `json:"later,omitempty"`
}

// wasThen is what an archive takes off a chat, as it was.
type wasThen struct {
	Pinned bool `json:"pinned,omitempty"`
}

// archive is chats_archive for the chat g names.
func (s *Set) archive(ctx context.Context, g tools.Grant, raw json.RawMessage) (string, error) {
	var args struct {
		IDs      *[]string `json:"ids"`
		Archived *bool     `json:"archived"`
		Stop     bool      `json:"stop"`
	}
	if err := tools.Decode(raw, &args, "ids", "archived", "stop"); err != nil || args.IDs != nil && !goodIDs(*args.IDs) {
		return "", errArchiveArgs
	}
	ids := []string{g.Chat}
	if args.IDs != nil {
		ids = *args.IDs
	}
	records, err := s.chats.List()
	if err != nil {
		return "", errList
	}
	back := args.Archived != nil && !*args.Archived
	by := askedBy(g, records, args.Stop)
	out := struct {
		Changed []archivedChat `json:"changed"`
		Left    []leftChat     `json:"left,omitempty"`
	}{}
	var titles []string // of those archived now
	out.Left = s.each(ctx, archiveTool, ids, records, func(r model.ChatRecord) error {
		done := archivedChat{ID: r.ID, Title: title(r)}
		var err error
		switch {
		case back:
			err = whyLeft(s.chats.BringBack(r.ID), r.ID, "Nushi couldn't bring it back")
		case r.ID == g.Chat && g.Side:
			err = errSideArchive
		case r.ID == g.Chat:
			done.Later = true
			err = whyLeft(s.chats.ArchiveAtTurnEnd(r.ID, args.Stop), r.ID, "Nushi couldn't archive it")
		default:
			err = whyLeft(s.chats.ArchiveBy(r.ID, by), r.ID, "Nushi couldn't archive it")
		}
		if err != nil {
			return err
		}
		if !back {
			done.Unread = r.Done
			if r.Pin > 0 {
				done.Was = &wasThen{Pinned: true}
			}
			if !done.Later {
				titles = append(titles, done.Title)
			}
		}
		out.Changed = append(out.Changed, done)
		return nil
	})
	if len(out.Changed) == 0 {
		did := "archived"
		if back {
			did = "brought back"
		}
		return "", nothingDoneError{did: did, left: out.Left}
	}
	s.sayDone(g, "Archived", titles)
	return marshal(out), nil
}
