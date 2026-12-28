package otherchats

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/tools"
)

// chats_update pins and colors chats, puts them on another model or effort and
// stops their turns, as the user does in the sidebar and in each chat (ADR
// 0174). It sends no agent a message, so it is there whatever the setting for
// messages says, and counts against no budget.

const updateTool = "chats_update"

// noColor is the color of a chat that has none.
const noColor = "none"

var (
	errUpdateArgs = errors.New("chats_update takes ids, 1 to 20 chats' ids from chats_list (this chat when left out), and at least one of pinned, color, model, effort and stop")
	errPutAway    = errors.New("it is archived: bring it back first with chats_archive, archived false")
)

// Changer is what chats_update needs of the chats: chats.Service. StopBy and
// PickFor refuse what a chat can't do now with a model.ChatHeldError, and
// PickFor a model or effort its agent doesn't offer with a model.PickError,
// giving what it changed before that.
type Changer interface {
	StopBy(ctx context.Context, id string, by model.FromChat) error
	PinOne(id string, on bool) error
	SetColor(id, color string) error
	PickFor(ctx context.Context, id, modelName, effort string) (model.ChatPicks, error)
	Offerer // the models it takes (agents.go)
}

// updateListed is chats_update as MCP lists it.
func updateListed() tools.Tool {
	return tools.Tool{Name: updateTool, Annotations: &tools.Annotations{IdempotentHint: true}, Description: "Pins, unpins or colors Nushi chats, changes their model or effort, " +
		"or stops their running turn, as the user can. Use it when the user asks. ids are chats from chats_list, 20 at most; left out, this chat. " +
		"model and effort are named as for chat_new and are that chat's alone; a sleeping chat wakes for them. " +
		"Returns what changed, with was, the values before, later where a model or effort waits for the turn there to end, and what was left alone and why.",
		InputSchema: tools.Schema(idsSchema("Chats' ids, from chats_list; this chat when left out.") +
			fmt.Sprintf(`,"pinned":{"type":"boolean","description":"True pins at the bottom of Pinned, false unpins."},`+
				`"color":{"type":"string","enum":["%s"],"description":"The color the sidebar shows; none takes it off."},`+
				`"model":{"type":"string","minLength":1,"maxLength":%d,"description":"One the chat's agent offers, as for chat_new."},`+
				`"effort":{"type":"string","minLength":1,"maxLength":%d,"description":"One the chat's model offers, as for chat_new."},`+
				`"stop":{"type":"boolean","description":"True stops the running turn, before the other changes."}`,
				strings.Join(append(slices.Clone(model.ChatColors), noColor), `","`), maxModel, maxEffort))}
}

// updateArgs are chats_update's arguments, nil for one left out.
type updateArgs struct {
	IDs    *[]string `json:"ids"`
	Pinned *bool     `json:"pinned"`
	Color  *string   `json:"color"`
	Model  *string   `json:"model"`
	Effort *string   `json:"effort"`
	Stop   bool      `json:"stop"`
}

// good says the arguments ask for something, each for something there can be.
func (a updateArgs) good() bool {
	named := func(s *string, most int) bool { return s == nil || strings.TrimSpace(*s) != "" && len(*s) <= most }
	return (a.IDs == nil || goodIDs(*a.IDs)) &&
		(a.Color == nil || *a.Color == noColor || slices.Contains(model.ChatColors, *a.Color)) &&
		named(a.Model, maxModel) && named(a.Effort, maxEffort) &&
		(a.Pinned != nil || a.Color != nil || a.picks() || a.Stop)
}

func (a updateArgs) picks() bool { return a.Model != nil || a.Effort != nil }

// updatedChat is a chat chats_update changed, and what it was. Later says its
// new model or effort waits for the running turn's end.
type updatedChat struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Was   *wasLike `json:"was,omitempty"`
	Later bool     `json:"later,omitempty"`
}

// wasLike is what a chat was before, by the arguments that put it back; an
// effort also where only the new model brought another.
type wasLike struct {
	Pinned *bool  `json:"pinned,omitempty"`
	Color  string `json:"color,omitempty"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

// update is chats_update for the chat g names.
func (s *Set) update(ctx context.Context, g tools.Grant, raw json.RawMessage) (string, error) {
	var args updateArgs
	if err := tools.Decode(raw, &args, "ids", "pinned", "color", "model", "effort", "stop"); err != nil || !args.good() {
		return "", errUpdateArgs
	}
	ids := []string{g.Chat}
	if args.IDs != nil {
		ids = *args.IDs
	}
	records, err := s.chats.List()
	if err != nil {
		return "", errList
	}
	// A chat may have to wake, or its agent be slow to stop: neither keeps the
	// answer past the time the call has.
	ctx, cancel := context.WithTimeout(ctx, callTime)
	defer cancel()
	by := askedBy(g, records, false).From
	out := struct {
		Changed []updatedChat `json:"changed"`
		Left    []leftChat    `json:"left,omitempty"`
	}{}
	out.Left = s.each(ctx, updateTool, ids, records, func(r model.ChatRecord) error {
		if r.Archived {
			return errPutAway
		}
		done, changed, err := s.updateOne(ctx, args, r, by)
		if changed {
			out.Changed = append(out.Changed, done)
		}
		return err
	})
	if len(out.Changed) == 0 {
		return "", nothingDoneError{did: "changed", left: out.Left}
	}
	return marshal(out), nil
}

// updateOne makes the changes to chat r, the stop first, as an agent may take
// no other model in a turn. One that fails doesn't keep the others from being
// made, so a chat can be both changed and left alone in part: err says why.
func (s *Set) updateOne(ctx context.Context, args updateArgs, r model.ChatRecord, by model.FromChat) (updatedChat, bool, error) {
	var was wasLike
	var whys []string
	changed, later := false, false
	note := func(err error, failed string) bool {
		if err = whyLeft(err, r.ID, failed); err != nil {
			whys = append(whys, err.Error())
			return false
		}
		changed = true
		return true
	}
	if args.Stop {
		if r.ID == by.ID {
			whys = append(whys, errThisChat.Error())
		} else {
			note(s.chats.StopBy(ctx, r.ID, by), "Nushi couldn't stop it")
		}
	}
	if args.Pinned != nil && note(s.chats.PinOne(r.ID, *args.Pinned), "Nushi couldn't pin it") {
		was.Pinned = new(r.Pin > 0)
	}
	if args.Color != nil {
		color := *args.Color
		if color == noColor {
			color = ""
		}
		if note(s.chats.SetColor(r.ID, color), "Nushi couldn't color it") {
			was.Color = cmp.Or(r.Color, noColor)
		}
	}
	if args.picks() {
		picks, err := s.chats.PickFor(ctx, r.ID, trimmed(args.Model), trimmed(args.Effort))
		was.Model, was.Effort, later = picks.Model, picks.Effort, picks.Later
		changed = changed || picks != model.ChatPicks{}
		note(s.pickWhy(err, r.Agent), "Nushi couldn't change its model or effort")
	}
	out := updatedChat{ID: r.ID, Title: title(r), Later: later}
	if was != (wasLike{}) {
		out.Was = &was
	}
	if len(whys) == 0 {
		return out, changed, nil
	}
	return out, changed, errors.New(strings.Join(whys, "; "))
}

func trimmed(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

// pickWhy is PickFor's failure in chat_new's words where its agent has no such
// model or effort, as what holds the chat.
func (s *Set) pickWhy(err error, agent string) error {
	if pick, ok := errors.AsType[*model.PickError](err); ok {
		return &model.ChatHeldError{Why: strings.TrimSuffix(pickRefusedError{agent: s.chats.AgentTitle(agent), PickError: pick}.words(), ".")}
	}
	return err
}
