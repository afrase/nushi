package chats

import (
	"errors"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// savedLoaves are an agent's saved models.
type savedLoaves struct {
	have model.SavedModels
	err  error
}

func (s savedLoaves) SavedModels() (model.SavedModels, error) { return s.have, s.err }

func loaf(provider, id string, efforts ...string) model.SavedModel {
	m := model.SavedModel{Value: provider + "/" + id, Provider: provider, ID: id, Name: id}
	if len(efforts) > 0 {
		m.Efforts = model.EffortsConfirmed
		m.Effort = model.ConfigOption{ID: "heat", Category: effortCategory, Current: "default", Values: []model.ConfigValue{{Value: "default"}}}
		for _, e := range efforts {
			m.Effort.Values = append(m.Effort.Values, model.ConfigValue{Value: e})
		}
	}
	return m
}

// noWorktrees panics when it is asked for anything.
type noWorktrees struct{ Worktrees }

// draft asks a service for d, whose agents "oven", with saved, and "kiln", which
// has none, must not start, and checks that it left nothing.
func draft(t *testing.T, saved SavedModelReader, modes memModes, d model.ChatDraft) (model.DraftChoices, error) {
	t.Helper()
	launch := func(acp.Client, *slog.Logger) (Agent, error) {
		t.Error("an agent was started")
		return nil, errors.New("not here")
	}
	sessions, scratch, was := &memSessions{}, filepath.Join(t.TempDir(), "scratch"), maps.Clone(modes)
	svc := newService(t, []Kind{{Harness: model.HarnessInfo{Name: "oven"}, Launch: launch, Saved: saved}, {Harness: model.HarnessInfo{Name: "kiln"}, Launch: launch}},
		Options{Remembered: &modes, Sessions: sessions, Worktrees: noWorktrees{}, Scratch: scratch, Publish: func(e model.Event) { t.Errorf("told of %+v", e) }})
	out, err := svc.Draft(d)
	if n := len(svc.openChats()); n != 0 || len(sessions.saved) != 0 || !maps.Equal(modes, was) {
		t.Errorf("%d chats open, stored %v, remembered %v", n, sessions.saved, modes)
	}
	if _, err := os.Stat(scratch); !os.IsNotExist(err) {
		t.Errorf("there is a scratch folder: %v", err)
	}
	return out, err
}

// A draft is on the model it names, else on the remembered one, else on the only
// one, and its effort is the remembered one if that model takes it. One that isn't
// offered is said to be missing and never swapped for one like it.
func TestWhatADraftIsOn(t *testing.T) {
	two := []model.SavedModel{loaf("north", "mill/spelt", "low", "high"), loaf("south", "mill/spelt", "low"), loaf("south", "plain")}
	type pick = model.DraftPick
	for name, tc := range map[string]struct {
		models        []model.SavedModel
		partial       bool
		asked         string
		modes         memModes
		model, effort pick
	}{
		"nothing picked":  {models: two},
		"remembered":      {models: two, modes: memModes{"oven/model": "north/mill/spelt", "oven/heat": "high"}, model: pick{Value: "north/mill/spelt", From: model.DraftRemembered}, effort: pick{Value: "high", From: model.DraftRemembered}},
		"never an effort": {models: two, modes: memModes{"oven/model": "north/mill/spelt"}, model: pick{Value: "north/mill/spelt", From: model.DraftRemembered}, effort: pick{Value: "default", From: model.DraftDefault}},
		"the default effort is remembered": {models: two, modes: memModes{"oven/model": "north/mill/spelt", "oven/heat": "default"},
			model: pick{Value: "north/mill/spelt", From: model.DraftRemembered}, effort: pick{Value: "default", From: model.DraftRemembered}},
		"asked for, of the same id elsewhere": {models: two, asked: "south/mill/spelt", modes: memModes{"oven/model": "north/mill/spelt", "oven/heat": "high"},
			model: pick{Value: "south/mill/spelt", From: model.DraftAsked}, effort: pick{Value: "default", From: model.DraftDefault, Missing: "high"}},
		"asked for, with no efforts":     {models: two, asked: "south/plain", modes: memModes{"oven/heat": "high"}, model: pick{Value: "south/plain", From: model.DraftAsked}},
		"asked for and gone":             {models: two[:1], asked: "north/rye", modes: memModes{"oven/model": "north/mill/spelt"}, model: pick{Missing: "north/rye"}},
		"asked for by another case":      {models: two, asked: "South/Plain", model: pick{Missing: "South/Plain"}},
		"asked for without its provider": {models: two, asked: "plain", model: pick{Missing: "plain"}},
		"remembered and gone":            {models: two, modes: memModes{"oven/model": "north/rye"}, model: pick{Missing: "north/rye"}},
		"another agent's":                {models: two, modes: memModes{"kiln/model": "south/plain"}},
		"the only one":                   {models: two[:1], model: pick{Value: "north/mill/spelt", From: model.DraftDefault}, effort: pick{Value: "default", From: model.DraftDefault}},
		"the only one, another gone": {models: two[2:], modes: memModes{"oven/model": "north/rye"},
			model: pick{Value: "south/plain", From: model.DraftDefault, Missing: "north/rye"}},
		"the only one that could be read": {models: two[:1], partial: true, modes: memModes{"oven/model": "north/rye"}, model: pick{Missing: "north/rye"}},
	} {
		t.Run(name, func(t *testing.T) {
			saved := model.SavedModels{State: model.SavedKnown, Providers: []string{"north", "south"}, Models: tc.models, Partial: tc.partial}
			got, err := draft(t, savedLoaves{have: saved}, tc.modes, model.ChatDraft{Agent: "oven", Folder: t.TempDir(), Model: tc.asked})
			testcheck.NoErr(t, err)
			if got.Model != tc.model || got.Effort != tc.effort {
				t.Errorf("on %+v at %+v, want %+v at %+v", got.Model, got.Effort, tc.model, tc.effort)
			}
			if !reflect.DeepEqual(got.SavedModels, saved) {
				t.Errorf("the choices are %+v", got.SavedModels)
			}
		})
	}
}

// With no model saved a remembered one is missing. An agent that can't say is
// unsupported, with nothing of what is remembered.
func TestADraftWithNoChoices(t *testing.T) {
	modes := memModes{"oven/model": "north/rye", "kiln/model": "clay"}
	setup := model.SavedModels{State: model.SavedNeedsSetup, Providers: []string{"north"}}
	for name, tc := range map[string]struct {
		saved model.SavedModels
		agent string
		want  model.DraftChoices
	}{
		"to set up":          {setup, "oven", model.DraftChoices{SavedModels: setup, Model: model.DraftPick{Missing: "north/rye"}}},
		"the default agent":  {setup, "", model.DraftChoices{SavedModels: setup, Model: model.DraftPick{Missing: "north/rye"}}},
		"not on this system": {model.SavedModels{}, "oven", model.DraftChoices{}},
		"another agent":      {setup, "kiln", model.DraftChoices{}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := draft(t, savedLoaves{have: tc.saved}, modes, model.ChatDraft{Agent: tc.agent})
			testcheck.NoErr(t, err)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("%+v, want %+v", got, tc.want)
			}
		})
	}
}

// An unknown agent, a folder that a start would refuse and models that can't be
// read are errors, not a lack of choices.
func TestADraftThatCannotBeRead(t *testing.T) {
	broken := errors.New("broken")
	for name, tc := range map[string]struct {
		saved savedLoaves
		draft model.ChatDraft
	}{
		"agent":  {draft: model.ChatDraft{Agent: "grill"}},
		"folder": {draft: model.ChatDraft{Agent: "oven", Folder: filepath.Join(t.TempDir(), "gone")}},
		"models": {savedLoaves{err: broken}, model.ChatDraft{Agent: "oven"}},
	} {
		if got, err := draft(t, tc.saved, nil, tc.draft); err == nil || !reflect.DeepEqual(got, model.DraftChoices{}) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}
