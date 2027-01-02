package chats

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// draftOf is a draft's start on these picks, in a folder that was let through.
func draftOf(on, effort string) StartOptions {
	return StartOptions{Draft: true, Model: on, Effort: effort, Check: func(string) error { return nil }}
}

func (o *oven) startDraft(ctx context.Context, t *testing.T, on, effort string) (string, error) {
	t.Helper()
	return o.svc.StartOn(ctx, "oven", t.TempDir(), draftOf(on, effort))
}

// refusedPick is err's PickError, with the values it offers.
func refusedPick(t *testing.T, name string, err error) (pick model.PickError, offered []string) {
	t.Helper()
	got, ok := errors.AsType[*model.PickError](err)
	if !ok || !errors.Is(err, ErrStart) {
		t.Fatalf("%s: %v", name, err)
	}
	for _, v := range got.Offered {
		offered = append(offered, v.Value)
	}
	return *got, offered
}

var ovenValues = []string{"plain", "wheat", "rye", "north\x1fspelt", "south\x1fspelt"}

// A draft starts a user's chat on the values it names, the model first, and
// what is remembered where it names none. Nobody hears of the chat before it
// is on them, and it gets no message.
func TestADraftStartsOnItsExactPicks(t *testing.T) {
	for _, tc := range []struct{ name, model, effort, on, heat string }{
		{"both", "wheat", "high", "wheat", "high"},
		{"two parts", "south\x1fspelt", "", "south\x1fspelt", ""},
		{"an effort of the remembered model", "", "max", "rye", "max"},
		{"neither", "", "", "rye", "low"},
	} {
		modes := &memModes{"oven": "auto", "oven/model": "rye"}
		was := maps.Clone(*modes)
		o := newOven(t, modes, model.HarnessInfo{}, Timing{})
		id, err := o.startDraft(t.Context(), t, tc.model, tc.effort)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		c := o.svc.opened(id)
		c.mu.Lock()
		on, heat, rec := c.currentLocked("model"), c.currentLocked("heat"), c.record.Clone()
		c.mu.Unlock()
		if on != tc.on || heat != tc.heat || rec.Picks["model"] != tc.on || rec.Mode != "auto" || !rec.UserStarted {
			t.Errorf("%s: on %q at %q, its record %+v", tc.name, on, heat, rec)
		}
		o.mu.Lock()
		if first := o.events[0].Record; first == nil || first.Picks["model"] != tc.on || first.Picks["heat"] != tc.effort {
			t.Errorf("%s: first told of %+v", tc.name, o.events[0])
		}
		o.mu.Unlock()
		if wire := o.wired(); len(wire) != 0 || !maps.Equal(*modes, was) {
			t.Errorf("%s: sent %v, remembered %v", tc.name, wire, *modes)
		}
	}
}

// What only looks like a value isn't it: a draft is refused with the values as
// the agent has them, the model before the effort, and leaves no chat.
func TestADraftTakesNoNameForAValue(t *testing.T) {
	for _, tc := range []struct {
		name, model, effort string
		why                 model.PickWhy
		on                  string // the model the refused effort was asked of
		offered             []string
	}{
		{"another case", "WHEAT", "", model.PickNotOffered, "", ovenValues},
		{"a name", "Wheat 2", "", model.PickNotOffered, "", ovenValues},
		{"two parts as shown", "south/spelt", "", model.PickNotOffered, "", ovenValues},
		{"a name two share", "Spelt", "", model.PickNotOffered, "", ovenValues},
		{"both", "WHEAT", "HIGH", model.PickNotOffered, "", ovenValues},
		{"an effort in another case", "wheat", "HIGH", model.PickNotOffered, "wheat", []string{"low", "high"}},
		{"an effort's name", "rye", "Full heat", model.PickNotOffered, "rye", []string{"low", "max"}},
		{"another model's effort", "wheat", "max", model.PickNotOffered, "wheat", []string{"low", "high"}},
		{"a model with no efforts", "south\x1fspelt", "low", model.PickNoOption, "south\x1fspelt", nil},
	} {
		o := newOven(t, &memModes{}, model.HarnessInfo{}, Timing{})
		_, err := o.startDraft(t.Context(), t, tc.model, tc.effort)
		got, offered := refusedPick(t, tc.name, err)
		if got.Why != tc.why || got.Effort != (tc.on != "") || got.Effort && got.Model != tc.on || !slices.Equal(offered, tc.offered) {
			t.Errorf("%s: %+v", tc.name, got)
		}
		o.leftNothing(t, tc.name)
	}
}

// A model that is gone isn't the one that now has its value as a name, nor one
// that differs in case; of two that differ so, each is itself.
func TestADraftsModelIsNoOthersName(t *testing.T) {
	values := []acp.SessionConfigSelectOption{{Value: "wheat-9", Name: "wheat"}, {Value: "Rye", Name: "Rye"}, {Value: "rye", Name: "Dark"}}
	start := func(on string) (*oven, string, error) {
		o := newOven(t, &memModes{}, model.HarnessInfo{}, Timing{})
		o.session.ConfigOptions = []acp.SessionConfigOption{ovenOption("model", "model", "Rye", values)}
		o.options = func(_, value string) []acp.SessionConfigOption {
			return []acp.SessionConfigOption{ovenOption("model", "model", value, values)}
		}
		id, err := o.startDraft(t.Context(), t, on, "")
		return o, id, err
	}
	o, _, err := start("wheat")
	if got, offered := refusedPick(t, "gone", err); got.Why != model.PickNotOffered || !slices.Equal(offered, []string{"wheat-9", "Rye", "rye"}) {
		t.Errorf("gone: %+v", got)
	}
	o.leftNothing(t, "gone")
	for _, on := range []string{"rye", "Rye"} {
		o, id, err := start(on)
		testcheck.NoErr(t, err)
		if got := picksOf(o.svc.opened(id))["model"]; got != on {
			t.Errorf("asked for %q, on %q", on, got)
		}
	}
}

// The mode and the other remembered picks go on after the model and the
// effort. One that moves either refuses the draft, the model first.
func TestADraftMovedByWhatIsRemembered(t *testing.T) {
	for _, tc := range []struct {
		name, on, heat string // what the mode leaves it on
		effort         bool
		offered        []string
	}{
		{"the model", "rye", "high", false, ovenValues},
		{"the effort", "wheat", "low", true, []string{"low", "high"}},
		{"both", "rye", "low", false, ovenValues},
		{"the effort's option", "plain", "", false, ovenValues},
	} {
		o := newOven(t, &memModes{"oven": "auto"}, model.HarnessInfo{}, Timing{})
		options := o.options
		o.options = func(id, value string) []acp.SessionConfigOption {
			if id == "mode" {
				return ovenModeOptions(tc.on, tc.heat, value)
			}
			return options(id, value)
		}
		_, err := o.startDraft(t.Context(), t, "wheat", "high")
		got, offered := refusedPick(t, tc.name, err)
		if got.Why != model.PickRefused || got.Effort != tc.effort || got.Model != tc.on || !slices.Equal(offered, tc.offered) {
			t.Errorf("%s: %+v", tc.name, got)
		}
		if !slices.Equal(o.set, []string{`model="wheat"`, `heat="high"`, `mode="auto"`}) {
			t.Errorf("%s: set %v", tc.name, o.set)
		}
		o.leftNothing(t, tc.name)
	}
}

// A refusal offers what the agent has by then, not what it had when asked.
func TestADraftIsOfferedWhatIsThereNow(t *testing.T) {
	o := newOven(t, &memModes{}, model.HarnessInfo{}, Timing{})
	o.setErr = errors.New("no flour")
	o.setHook = func(acp.SessionID) { o.tellOptions(loneOption()) }
	_, err := o.startDraft(t.Context(), t, "wheat", "")
	if got, offered := refusedPick(t, "refused", err); got.Why != model.PickRefused || !errors.Is(got.Err, o.setErr) || !slices.Equal(offered, []string{"plain"}) {
		t.Errorf("%+v", got)
	}
	o.leftNothing(t, "refused")
}

// tellOptions has the agent list its options anew on its own.
func (o *oven) tellOptions(options []acp.SessionConfigOption) {
	_ = o.h.SessionUpdate(context.Background(), &acp.SessionNotification{SessionID: "s1",
		Update: acp.SessionUpdate{SessionUpdate: "config_option_update", ConfigOptionUpdate: &acp.ConfigOptionUpdate{ConfigOptions: options}}})
}

// lateOven is an oven whose list is late and has only another model named
// "wheat" so far.
func lateOven(t *testing.T) *oven {
	t.Helper()
	o := newOven(t, &memModes{}, model.HarnessInfo{LateModels: true}, Timing{LateModels: time.Minute})
	o.session.ConfigOptions = []acp.SessionConfigOption{ovenOption("model", "model", "old", []acp.SessionConfigSelectOption{{Value: "old", Name: "wheat"}})}
	return o
}

// startLate starts a draft on "wheat", and returns once it waits for the list.
func (o *oven) startLate(ctx context.Context, t *testing.T) <-chan startAnswer {
	t.Helper()
	folder, done := t.TempDir(), make(chan startAnswer, 1)
	go func() {
		id, err := o.svc.StartOn(ctx, "oven", folder, draftOf("wheat", "high"))
		done <- startAnswer{model.ChatStarted{ID: id}, err}
	}()
	o.waiting(t, done)
	return done
}

// A draft waits for its model's value in a late list, past one of that name.
func TestADraftWaitsForItsModelInALateList(t *testing.T) {
	o := lateOven(t)
	done := o.startLate(t.Context(), t)
	o.tellOptions(ovenOptions("plain", ""))
	a := <-done
	testcheck.NoErr(t, a.err)
	if picks := picksOf(o.svc.opened(a.made.ID)); picks["model"] != "wheat" || picks["heat"] != "high" {
		t.Errorf("on %v", picks)
	}

	o = newOven(t, &memModes{}, model.HarnessInfo{LateModels: true}, Timing{LateModels: time.Millisecond})
	o.session.ConfigOptions = loneOption()
	_, err := o.startDraft(t.Context(), t, "wheat", "")
	if got, offered := refusedPick(t, "never listed", err); got.Why != model.PickNotOffered || !slices.Equal(offered, []string{"plain"}) {
		t.Errorf("never listed: %+v", got)
	}
	o.leftNothing(t, "never listed")
}

// A start called off, or whose agent quits, is no refused pick, also when its
// picks were on by then and only the mode was left; and it leaves no chat.
func TestADraftCutShort(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	o := lateOven(t)
	done := o.startLate(ctx, t)
	cancel()
	cutDraft(t, "called off as it waits", o, (<-done).err, context.Canceled)

	last := func(o *oven, then func()) {
		o.setHook = func(acp.SessionID) {
			if len(o.set) == 2 { // the model and the effort are on
				then()
			}
		}
	}
	o = newOven(t, &memModes{"oven": "auto"}, model.HarnessInfo{}, Timing{})
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	last(o, cancel)
	_, err := o.startDraft(ctx, t, "wheat", "high")
	cutDraft(t, "called off at the mode", o, err, context.Canceled)

	o = newOven(t, &memModes{"oven": "auto"}, model.HarnessInfo{}, Timing{})
	o.why = "exit 1: the oven is cold"
	last(o, o.quit)
	_, err = o.startDraft(t.Context(), t, "wheat", "high")
	cutDraft(t, "its agent quit at the mode", o, err, acp.ErrClosed)
}

// A draft starts only in a folder that is there and was let through, before
// any agent runs, and never makes one.
func TestADraftsFolder(t *testing.T) {
	untrusted := errors.New("untrusted")
	o := newOven(t, &memModes{}, model.HarnessInfo{}, Timing{})
	there := t.TempDir()
	var looked []string
	look := func(folder string) error {
		looked = append(looked, folder)
		return untrusted
	}
	for _, tc := range []struct {
		name, folder string
		opts         StartOptions
		want         error
	}{
		{"not let through", there, StartOptions{Check: look}, untrusted},
		{"never looked at", there, StartOptions{}, errDraftStart},
		{"none", "", StartOptions{Check: look}, ErrDraftFolder},
		{"gone", filepath.Join(there, "gone"), StartOptions{Check: look}, ErrDraftFolder},
		{"a new worktree", there, StartOptions{Check: look, Worktree: true}, errDraftStart},
		{"the assistant's", there, StartOptions{Check: look, Assistant: true}, errDraftStart},
		{"an agent's", there, StartOptions{Check: look, StartedBy: "c1"}, errDraftStart},
	} {
		tc.opts.Draft = true
		if _, err := o.svc.StartOn(t.Context(), "oven", tc.folder, tc.opts); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if o.launches != 0 || !slices.Equal(looked, []string{there}) {
		t.Errorf("%d agents started; looked at %v", o.launches, looked)
	}
}

// pickyOven is an agent in the daemon's process that has no model of its own
// and is given one before its session is made, as Deshi is.
type pickyOven struct {
	*proc

	offers []model.ConfigValue
	chosen *[]string // what each session was made on
}

func (p *pickyOven) NewSessionWithModel(ctx context.Context, req *acp.NewSessionRequest, choose func([]model.ConfigValue) string) (*acp.NewSessionResponse, error) {
	on := choose(p.offers)
	*p.chosen = append(*p.chosen, on)
	p.session.ConfigOptions = ovenOptions(on, "")
	return p.NewSession(ctx, req)
}

// An agent that needs a model is given the draft's value as its session is
// made, or the remembered one. With neither the draft is refused with what
// there is to pick from, though it named nothing, and leaves no chat.
func TestADraftOnAnAgentThatNeedsAModel(t *testing.T) {
	for _, tc := range []struct {
		name, model, remembered, chosen string
		why                             model.PickWhy
	}{
		{name: "by value", model: "wheat", remembered: "rye", chosen: "wheat"},
		{name: "the remembered one", remembered: "rye", chosen: "rye"},
		{name: "a name", model: "Wheat 2", remembered: "rye", why: model.PickNotOffered},
		{name: "none", why: model.PickNeeded},
		{name: "the remembered one, gone", remembered: "barley", why: model.PickNeeded},
	} {
		o := newOven(t, &memModes{}, model.HarnessInfo{}, Timing{})
		var offers []model.ConfigValue
		var chosen []string
		for _, v := range ovenModels {
			offers = append(offers, model.ConfigValue{Value: string(v.Value), Name: v.Name})
		}
		open := func(func(string, model.AgentEvent), Ask, *slog.Logger) (Agent, error) {
			return &pickyOven{proc: &proc{o.fakeAgent, make(chan struct{})}, offers: offers, chosen: &chosen}, nil
		}
		o.svc = newService(t, []Kind{{Harness: insideHarness{}, Open: open}}, Options{Remembered: &memModes{"inside/model": tc.remembered}, Sessions: o.sessions,
			Publish: func(e model.Event) {
				o.mu.Lock()
				defer o.mu.Unlock()
				o.events = append(o.events, e)
			}})
		t.Cleanup(o.svc.Close)
		id, err := o.svc.StartOn(t.Context(), "inside", t.TempDir(), draftOf(tc.model, ""))
		if !slices.Equal(chosen, []string{tc.chosen}) {
			t.Errorf("%s: its session was made on %q", tc.name, chosen)
		}
		if tc.chosen != "" {
			testcheck.NoErr(t, err)
			if got := picksOf(o.svc.opened(id))["model"]; got != tc.chosen || len(o.set) != 0 {
				t.Errorf("%s: on %q, set %v", tc.name, got, o.set)
			}
			continue
		}
		if got, offered := refusedPick(t, tc.name, err); got.Why != tc.why || got.Effort || !slices.Equal(offered, ovenValues) {
			t.Errorf("%s: %+v", tc.name, got)
		}
		o.leftNothing(t, tc.name)
	}
}
