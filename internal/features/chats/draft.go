package chats

import (
	"errors"
	"fmt"
	"slices"

	"github.com/afrase/nushi/internal/model"
)

// draftStrategy is a way to find the models a draft in folder can start on, and
// the id of the option that picks one, which its pick is remembered by. It only
// reads, and its choices are the caller's to keep.
type draftStrategy interface {
	models(folder string) (offered model.SavedModels, option string, err error)
}

// draftStrategy is how k's models are found. An agent that saves them is taken at
// its word, also when that is that it can't say.
func (s *Service) draftStrategy(k *kind) draftStrategy {
	if k.Saved != nil {
		return savedStrategy{k.Saved}
	}
	return awakeStrategy{s, k}
}

// ErrDraftAgent and ErrDraftFolder are a draft that is wrong itself. Any other
// error of Draft's is of choices that couldn't be read.
var (
	ErrDraftAgent  = errors.New("unknown agent")
	ErrDraftFolder = errors.New("unusable folder")
)

// Draft is what d could start on, and what it would. It only reads: nothing is
// opened, woken, made, remembered or told. An agent that can't say isn't asked as
// Models asks it, which opens a session.
func (s *Service) Draft(d model.ChatDraft) (model.DraftChoices, error) {
	k, err := s.kindOf(d.Agent)
	if err != nil {
		return model.DraftChoices{}, fmt.Errorf("%w: %w", ErrDraftAgent, err)
	}
	if d.Folder != "" {
		if err := checkFolder(d.Folder); err != nil {
			return model.DraftChoices{}, fmt.Errorf("%w: %w", ErrDraftFolder, err)
		}
	}
	offered, option, err := s.draftStrategy(k).models(d.Folder)
	if err != nil || offered.State == model.SavedUnsupported {
		return model.DraftChoices{}, err
	}
	picks, err := s.remembered.ReadPicks(k.Name)
	if err != nil {
		return model.DraftChoices{}, err
	}
	out := model.DraftChoices{SavedModels: offered}
	out.Model = draftModel(offered, d.Model, picks[option])
	if i := slices.IndexFunc(offered.Models, func(m model.SavedModel) bool { return m.Value == out.Model.Value }); i >= 0 {
		out.Effort = draftEffort(offered.Models[i].Effort, picks)
	}
	return out, nil
}

// draftModel is the model a draft is on: the one asked for and no other, else the
// one remembered, else the only one there is. Of several the user picks.
func draftModel(saved model.SavedModels, asked, remembered string) model.DraftPick {
	offered := func(value string) bool {
		return slices.ContainsFunc(saved.Models, func(m model.SavedModel) bool { return m.Value == value })
	}
	switch {
	case asked != "" && offered(asked):
		return model.DraftPick{Value: asked, From: model.DraftAsked}
	case asked != "":
		return model.DraftPick{Missing: asked}
	case remembered != "" && offered(remembered):
		return model.DraftPick{Value: remembered, From: model.DraftRemembered}
	}
	pick := model.DraftPick{Missing: remembered}
	if len(saved.Models) == 1 && !saved.Partial { // else there may be others
		pick.Value, pick.From = saved.Models[0].Value, model.DraftDefault
	}
	return pick
}

// draftEffort is the effort on a model with this option: the remembered one if
// the model takes it, as applyPicks has it, else the default, if that is known.
func draftEffort(o model.ConfigOption, picks map[string]string) model.DraftPick {
	if o.ID == "" {
		return model.DraftPick{}
	}
	remembered := picks[o.ID]
	if remembered != "" && slices.ContainsFunc(o.Values, func(v model.ConfigValue) bool { return v.Value == remembered }) {
		return model.DraftPick{Value: remembered, From: model.DraftRemembered}
	}
	pick := model.DraftPick{Missing: remembered}
	if o.Current != "" {
		pick.Value, pick.From = o.Current, model.DraftDefault
	}
	return pick
}
