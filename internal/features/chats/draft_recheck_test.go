package chats

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// heats are the oven's options on a model, offering only these models and
// efforts, whatever it is on.
func heats(on string, models []acp.SessionConfigSelectOption, effort string, levels ...acp.SessionConfigSelectOption) []acp.SessionConfigOption {
	return []acp.SessionConfigOption{ovenOption("model", "model", on, models),
		ovenOption("mode", "mode", "auto", []acp.SessionConfigSelectOption{{Value: "ask", Name: "Ask"}, {Value: "auto", Name: "Auto"}}),
		ovenOption("heat", "thought_level", effort, levels)}
}

// cutDraft says err is why a draft was cut short, not a refused pick, and that
// it left no chat.
func cutDraft(t *testing.T, name string, o *oven, err, want error) {
	t.Helper()
	if _, refused := errors.AsType[*model.PickError](err); refused || !errors.Is(err, ErrStart) || !errors.Is(err, want) {
		t.Errorf("%s: %v", name, err)
	}
	o.leftNothing(t, name)
}

// An agent can stay on a value it no longer offers once the mode is on. The
// draft is refused then, the model first, though nothing it is on changed.
func TestADraftOnAValueNoLongerOffered(t *testing.T) {
	low, high := acp.SessionConfigSelectOption{Value: "low", Name: "Low"}, acp.SessionConfigSelectOption{Value: "high", Name: "High"}
	gone := []acp.SessionConfigSelectOption{{Value: "plain", Name: "wheat"}}
	for _, tc := range []struct {
		name    string
		after   []acp.SessionConfigOption // the mode
		why     model.PickWhy
		effort  bool
		offered []string
	}{
		{"the effort", heats("wheat", ovenModels, "high", low), model.PickNotOffered, true, []string{"low"}},
		{"the effort, now a name", heats("wheat", ovenModels, "high", acp.SessionConfigSelectOption{Value: "hot", Name: "high"}), model.PickNotOffered, true, []string{"hot"}},
		{"every effort", heats("wheat", ovenModels, "high"), model.PickNoOption, true, nil},
		{"the model, now a name", heats("wheat", gone, "high", low, high), model.PickNotOffered, false, []string{"plain"}},
		{"both", heats("wheat", gone, "high", low), model.PickNotOffered, false, []string{"plain"}},
	} {
		o := newOven(t, &memModes{"oven": "auto"}, model.HarnessInfo{}, Timing{})
		options := o.options
		o.options = func(id, value string) []acp.SessionConfigOption {
			if id == "mode" {
				return tc.after
			}
			return options(id, value)
		}
		_, err := o.startDraft(t.Context(), t, "wheat", "high")
		got, offered := refusedPick(t, tc.name, err)
		if got.Why != tc.why || got.Effort != tc.effort || got.Model != "wheat" || !slices.Equal(offered, tc.offered) {
			t.Errorf("%s: %+v", tc.name, got)
		}
		o.leftNothing(t, tc.name)
	}
}

// An effort that wasn't offered for a while, as the picks went on, is still
// the chat's pick once the draft ends on it.
func TestADraftKeepsAPickThatCameBack(t *testing.T) {
	o := newOven(t, &memModes{"oven": "auto"}, model.HarnessInfo{}, Timing{})
	o.options = func(id, _ string) []acp.SessionConfigOption {
		switch id {
		case "heat":
			out := ovenModeOptions("wheat", "high", "ask")
			out[2].Select.Options.Ungrouped = out[2].Select.Options.Ungrouped[:1] // low alone
			return out
		case "mode":
			return ovenModeOptions("wheat", "high", "auto")
		}
		return ovenModeOptions("wheat", "low", "ask")
	}
	id, err := o.startDraft(t.Context(), t, "wheat", "high")
	testcheck.NoErr(t, err)
	if picks := picksOf(o.svc.opened(id)); picks["model"] != "wheat" || picks["heat"] != "high" {
		t.Errorf("it keeps %v", picks)
	}
}

// A draft cut short as a remembered pick goes on is no refusal of the pick
// that comes next, also while the agent's Done is still to close.
func TestADraftCutShortAtARememberedPick(t *testing.T) {
	for _, tc := range []struct {
		name, model, effort string
		cut                 func(o *oven, cancel func())
		want                error
	}{
		{"called off at the model", "", "high", func(_ *oven, cancel func()) { cancel() }, context.Canceled},
		{"its agent quit at the model", "", "high", func(o *oven, _ func()) {
			o.why = "exit 1: the oven is cold"
			o.quit()
		}, acp.ErrClosed},
		{"its agent closed at the model", "", "high", func(o *oven, _ func()) { o.setErr = acp.ErrClosed }, acp.ErrClosed},
		{"its agent closed at the effort", "rye", "", func(o *oven, _ func()) {
			if len(o.set) == 1 { // the model is on
				o.setErr = acp.ErrClosed
			}
		}, acp.ErrClosed},
		{"its agent closed at the mode", "plain", "", func(o *oven, _ func()) { o.setErr = acp.ErrClosed }, acp.ErrClosed},
	} {
		o := newOven(t, &memModes{"oven": "auto", "oven/model": "rye", "oven/heat": "max"}, model.HarnessInfo{}, Timing{})
		ctx, cancel := context.WithCancel(t.Context())
		o.setHook = func(acp.SessionID) { tc.cut(o, cancel) }
		_, err := o.startDraft(ctx, t, tc.model, tc.effort)
		cancel()
		cutDraft(t, tc.name, o, err, tc.want)
	}
}

// An agent whose list is late can have no model option at all at first. A
// draft that names no model waits for the remembered one all the same, and one
// with an effort and nothing remembered for the effort.
func TestADraftWaitsForARememberedModel(t *testing.T) {
	for _, tc := range []struct {
		name, remembered, effort string
		told                     []acp.SessionConfigOption
		on, heat                 string
	}{
		{"nothing named", "rye", "", ovenOptions("plain", ""), "rye", "low"},
		{"an effort", "rye", "max", ovenOptions("plain", ""), "rye", "max"},
		{"an effort, no model remembered", "", "high", ovenOptions("wheat", "low"), "wheat", "high"},
	} {
		modes := &memModes{}
		if tc.remembered != "" {
			(*modes)["oven/model"] = tc.remembered
		}
		o := newOven(t, modes, model.HarnessInfo{LateModels: true}, Timing{LateModels: time.Minute})
		if tc.remembered == "" {
			_ = o.options("model", tc.on) // what the agent is on by itself
		}
		o.session.ConfigOptions = nil
		folder, done := t.TempDir(), make(chan startAnswer, 1)
		go func() {
			id, err := o.svc.StartOn(t.Context(), "oven", folder, draftOf("", tc.effort))
			done <- startAnswer{model.ChatStarted{ID: id}, err}
		}()
		o.waiting(t, done)
		o.tellOptions(tc.told)
		a := <-done
		if a.err != nil {
			t.Errorf("%s: %v", tc.name, a.err)
			continue
		}
		c := o.svc.opened(a.made.ID)
		c.mu.Lock()
		on, heat, kept := c.currentLocked("model"), c.currentLocked("heat"), c.record.Picks["model"]
		c.mu.Unlock()
		if on != tc.on || heat != tc.heat || kept != tc.remembered {
			t.Errorf("%s: on %q at %q, keeps %q", tc.name, on, heat, kept)
		}
	}
}

// With nothing to wait for, a late list holds no draft up.
func TestADraftWithNothingToWaitFor(t *testing.T) {
	o := newOven(t, &memModes{}, model.HarnessInfo{LateModels: true}, Timing{LateModels: time.Hour})
	o.session.ConfigOptions = nil
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := o.startDraft(ctx, t, "", "")
	testcheck.NoErr(t, err)
}
