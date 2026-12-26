package otherchats

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/tools"
)

// What chats_archive, chats_delete and chats_update share: each takes several chats, so a
// tidy-up is one call and, where the harness asks, one question to the user.
// A chat that can't go is left with why, and the others go on.

// Keeper is what the first two need of the chats: chats.Service. Each refuses a
// chat where something runs or waits with a model.ChatHeldError.
type Keeper interface {
	ArchiveBy(id string, by model.ByAgent) error
	DeleteBy(ctx context.Context, id string, by model.ByAgent) (model.DeletedChat, error)
	ArchiveAtTurnEnd(id string, stop bool) error // the calling chat's own
	BringBack(id string) error
	// SayInCode writes text into the calling chat when its calls show as
	// plain commands there (MCPInCode).
	SayInCode(id, text string)
}

// maxChats is how many chats one call takes. MCP calls end at two minutes, so
// a call begins no further chat once callTime has passed.
const (
	maxChats = 20
	callTime = 90 * time.Second
)

// Why a chat is left alone, in the words of the answer, beside the chats' own
// (model.ChatHeldError).
var (
	errNoSuchChat   = errors.New("no chat has this id: chats_list lists them")
	errAssistantOwn = errors.New("the assistant's chat stays as it is")
	errThisChat     = errors.New("that is this chat")
	errOutOfTime    = errors.New("not reached in time: call again")
)

// idsSchema is the ids argument of all three.
func idsSchema(about string) string {
	return fmt.Sprintf(`"ids":{"type":"array","minItems":1,"maxItems":%d,"items":{"type":"string","maxLength":%d},"description":%q}`, maxChats, maxID, about)
}

// stopSchema is the stop argument of the first two.
const stopSchema = `"stop":{"type":"boolean","description":"True also ends what still runs there. Only for chats the user said to stop."}`

// goodIDs says ids are 1 to maxChats that could be chats'.
func goodIDs(ids []string) bool {
	return len(ids) > 0 && len(ids) <= maxChats && !slices.ContainsFunc(ids, func(id string) bool { return id == "" || len(id) > maxID })
}

// leftChat is a chat a call left alone, and why.
type leftChat struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
	Why   string `json:"why"`
}

// each runs act on every chat ids name, each once, in their order, and gives
// those it refused with why. tool names the call in the log.
func (s *Set) each(ctx context.Context, tool string, ids []string, records []model.ChatRecord, act func(model.ChatRecord) error) []leftChat {
	until := s.clock().Add(callTime)
	var left []leftChat
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		l := leftChat{ID: id}
		err := errNoSuchChat
		if i := slices.IndexFunc(records, func(r model.ChatRecord) bool { return r.ID == id }); i >= 0 {
			l.Title = title(records[i])
			switch {
			case records[i].Assistant:
				err = errAssistantOwn
			case ctx.Err() != nil || !s.clock().Before(until):
				err = errOutOfTime
			default:
				err = act(records[i])
			}
		}
		if err != nil {
			l.Why = err.Error()
			slog.Info("chat left alone", "tool", tool, "chat", id)
			left = append(left, l)
		}
	}
	return left
}

// whyLeft is err when it says what holds the chat, or that the call's time is
// up, else failed: what broke is for the log.
func whyLeft(err error, chat, failed string) error {
	if err == nil {
		return nil
	}
	if held, ok := errors.AsType[*model.ChatHeldError](err); ok {
		return held
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errOutOfTime
	}
	slog.Warn(failed, "chat", chat, "err", err)
	return errors.New(failed)
}

// nothingDoneError is a call that changed no chat at all. The agent sees which
// chats and why; the log only that, as it has no titles (tools.Logged).
type nothingDoneError struct {
	did  string // "archived"
	left []leftChat
}

func (e nothingDoneError) Error() string {
	var b strings.Builder
	b.WriteString("Nothing was " + e.did + ".")
	for _, l := range e.left {
		name := l.ID
		if l.Title != "" {
			name = "“" + shortTitle(l.Title) + "”"
		}
		b.WriteString(" " + name + ": " + l.Why + ".")
	}
	return b.String()
}

func (e nothingDoneError) Logged() string { return "nothing was " + e.did }

// shortTitle is a title in a sentence: one line, not too long, and never none.
func shortTitle(t string) string {
	own, _ := ownTitle(t)
	return cmp.Or(own, "a chat without a title")
}

// sayDone writes what a call did into the calling chat, where its own row
// doesn't say it, such as "Archived 2 chats: Price labels, Rye test.".
func (s *Set) sayDone(g tools.Grant, did string, titles []string) {
	if len(titles) == 0 {
		return
	}
	short := make([]string, len(titles))
	for i, t := range titles {
		short[i] = shortTitle(t)
	}
	chats := "chats"
	if len(titles) == 1 {
		chats = "chat"
	}
	s.chats.SayInCode(g.Chat, fmt.Sprintf("%s%s %d %s: %s.", strings.ToUpper(did[:1]), did[1:], len(titles), chats, strings.Join(short, ", ")))
}

// askedBy is the chat g names, as the chats it changes are told of it.
func askedBy(g tools.Grant, records []model.ChatRecord, stop bool) model.ByAgent {
	by := model.ByAgent{From: model.FromChat{ID: g.Chat}, Stop: stop}
	if i := slices.IndexFunc(records, func(r model.ChatRecord) bool { return r.ID == g.Chat }); i >= 0 {
		by.From.Title = title(records[i])
	}
	return by
}
