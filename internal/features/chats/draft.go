package chats

import (
	"slices"

	"github.com/afrase/nushi/internal/model"
)

// SavedModelReader reads the models an agent has saved, with no session, process
// or request (Kind.Saved).
type SavedModelReader interface {
	SavedModels() (model.SavedModels, error)
}

// Draft is what d could start on, and what it would. It only reads: nothing is
// opened, made, remembered or told. An agent with no SavedModelReader can't say,
// and isn't asked as Models asks it, which opens a session.
func (s *Service) Draft(d model.ChatDraft) (model.DraftChoices, error) {
	k, err := s.kindOf(d.Agent)
	if err != nil {
		return model.DraftChoices{}, err
	}
	if d.Folder != "" {
		if err := checkFolder(d.Folder); err != nil {
			return model.DraftChoices{}, err
		}
	}
	if k.Saved == nil {
		return model.DraftChoices{}, nil
	}
	saved, err := k.Saved.SavedModels()
	if err != nil || saved.State == model.SavedUnsupported {
		return model.DraftChoices{}, err
	}
	out := model.DraftChoices{SavedModels: saved}
	picks := s.remembered.Picks(k.Name)
	out.Model = draftModel(saved, d.Model, picks[modelPick])
	if i := slices.IndexFunc(saved.Models, func(m model.SavedModel) bool { return m.Value == out.Model.Value }); i >= 0 {
		out.Effort = draftEffort(saved.Models[i].Effort, picks)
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
// the model takes it, as applyPicks has it, else the default.
func draftEffort(o model.ConfigOption, picks map[string]string) model.DraftPick {
	if o.ID == "" {
		return model.DraftPick{}
	}
	remembered := picks[o.ID]
	if slices.ContainsFunc(o.Values, func(v model.ConfigValue) bool { return v.Value == remembered }) {
		return model.DraftPick{Value: remembered, From: model.DraftRemembered}
	}
	return model.DraftPick{Value: o.Current, From: model.DraftDefault, Missing: remembered}
}
