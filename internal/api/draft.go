package api

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/features/chats"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// GetDraftOptions is this computer's only (macOnly).
func (s *server) GetDraftOptions(_ context.Context, req *connect.Request[nushiv1.GetDraftOptionsRequest]) (*connect.Response[nushiv1.GetDraftOptionsResponse], error) {
	got, err := s.Chats.Draft(model.ChatDraft{Agent: req.Msg.Agent, Folder: req.Msg.Folder, Model: req.Msg.Model})
	if err != nil {
		return nil, draftErr(err)
	}
	return connect.NewResponse(draftProto(got)), nil
}

// draftErr is the answer to a draft that failed. It is logged as it is sent
// (logCalls), so err, which can name a path or quote a file, goes in neither.
func draftErr(err error) error {
	switch {
	case errors.Is(err, chats.ErrDraftAgent):
		return invalid(errors.New(draftAgentInvalid))
	case errors.Is(err, chats.ErrDraftFolder):
		return invalid(errors.New(draftFolderInvalid))
	}
	return connect.NewError(connect.CodeInternal, errors.New(draftReadFailed))
}

// The model's zero values mean something, so they go out as values of their
// own: unspecified is left for one this daemon has no name for.
var (
	draftStates = map[model.SavedState]nushiv1.DraftOptionsState{
		model.SavedUnsupported: nushiv1.DraftOptionsState_DRAFT_OPTIONS_STATE_UNSUPPORTED,
		model.SavedNeedsSetup:  nushiv1.DraftOptionsState_DRAFT_OPTIONS_STATE_NEEDS_SETUP,
		model.SavedKnown:       nushiv1.DraftOptionsState_DRAFT_OPTIONS_STATE_KNOWN,
	}
	draftConfidences = map[model.EffortsKnown]nushiv1.DraftEffortConfidence{
		model.EffortsUnknown:     nushiv1.DraftEffortConfidence_DRAFT_EFFORT_CONFIDENCE_UNKNOWN,
		model.EffortsNone:        nushiv1.DraftEffortConfidence_DRAFT_EFFORT_CONFIDENCE_NONE,
		model.EffortsUnconfirmed: nushiv1.DraftEffortConfidence_DRAFT_EFFORT_CONFIDENCE_UNCONFIRMED,
		model.EffortsConfirmed:   nushiv1.DraftEffortConfidence_DRAFT_EFFORT_CONFIDENCE_CONFIRMED,
	}
	draftSources = map[model.DraftSource]nushiv1.DraftPickSource{
		model.DraftByNobody:   nushiv1.DraftPickSource_DRAFT_PICK_SOURCE_NONE,
		model.DraftAsked:      nushiv1.DraftPickSource_DRAFT_PICK_SOURCE_REQUESTED,
		model.DraftRemembered: nushiv1.DraftPickSource_DRAFT_PICK_SOURCE_REMEMBERED,
		model.DraftDefault:    nushiv1.DraftPickSource_DRAFT_PICK_SOURCE_DEFAULT,
	}
)

func draftProto(d model.DraftChoices) *nushiv1.GetDraftOptionsResponse {
	out := &nushiv1.GetDraftOptionsResponse{State: draftStates[d.State], Providers: d.Providers, Partial: d.Partial,
		Model: draftPickProto(d.Model), Effort: draftPickProto(d.Effort)}
	for _, m := range d.Models {
		p := &nushiv1.DraftModel{Value: m.Value, Provider: m.Provider, Id: m.ID, Name: m.Name, Description: m.Description, Group: m.Group,
			IsDefault: m.Default, EffortConfidence: draftConfidences[m.Efforts]}
		if m.Effort.ID != "" { // else there is none to pick
			p.Effort = configProto([]model.ConfigOption{m.Effort})[0]
		}
		out.Models = append(out.Models, p)
	}
	return out
}

func draftPickProto(p model.DraftPick) *nushiv1.DraftPick {
	return &nushiv1.DraftPick{Value: p.Value, Source: draftSources[p.From], Missing: p.Missing}
}
