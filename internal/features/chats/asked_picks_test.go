package chats

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// oven is an agent whose effort levels depend on its model, as most
// agents' do: wheat takes low and high, rye low and max, and plain none.
// Two providers offer a "Spelt", their values joined as Ante's are.
type oven struct {
	*fakeAgent
	svc      *Service
	modes    *memModes
	sessions *memSessions
	mu       sync.Mutex
	events   []model.Event
}

var ovenModels = []acp.SessionConfigSelectOption{{Value: "plain", Name: "Plain loaf"}, {Value: "wheat", Name: "Wheat 2"}, {Value: "rye", Name: "Rye 3"},
	{Value: "north\x1fspelt", Name: "Spelt"}, {Value: "south\x1fspelt", Name: "Spelt"}}

func ovenOption(id, category, current string, values []acp.SessionConfigSelectOption) acp.SessionConfigOption {
	return acp.SessionConfigOption{ID: acp.SessionConfigID(id), Name: id, Category: acp.SessionConfigOptionCategory(category), Type: "select",
		Select: &acp.SessionConfigSelect{CurrentValue: acp.SessionConfigValueID(current), Options: acp.SessionConfigSelectOptions{Ungrouped: values}}}
}

// ovenOptions are the options on a model at an effort.
func ovenOptions(on, effort string) []acp.SessionConfigOption {
	return ovenModeOptions(on, effort, "ask")
}

func ovenModeOptions(on, effort, mode string) []acp.SessionConfigOption {
	out := []acp.SessionConfigOption{ovenOption("model", "model", on, ovenModels),
		ovenOption("mode", "mode", mode, []acp.SessionConfigSelectOption{{Value: "ask", Name: "Ask"}, {Value: "auto", Name: "Auto"}})}
	levels := map[string][]acp.SessionConfigSelectOption{
		"wheat": {{Value: "low", Name: "Low"}, {Value: "high", Name: "High"}},
		"rye":   {{Value: "low", Name: "Low"}, {Value: "max", Name: "Full heat"}},
	}[on]
	if len(levels) > 0 {
		out = append(out, ovenOption("heat", "thought_level", effort, levels))
	}
	return out
}

// newOven is a service with the oven agent, on "plain" by default, and
// what modes remembers for it.
func newOven(t *testing.T, modes *memModes, info model.HarnessInfo, timing Timing) *oven {
	t.Helper()
	o := &oven{fakeAgent: &fakeAgent{deletes: true}, modes: modes, sessions: &memSessions{}}
	on, effort, mode := "plain", "", "ask"
	o.session.ConfigOptions = ovenOptions(on, effort)
	o.options = func(id, value string) []acp.SessionConfigOption {
		switch id {
		case "model":
			on, effort = value, "low"
		case "heat":
			effort = value
		case "mode":
			mode = value
		}
		return ovenModeOptions(on, effort, mode)
	}
	info.Name, info.Title = "oven", "Oven"
	o.svc = newService(t, []Kind{{Harness: info, Launch: o.launch}}, Options{Remembered: modes, Sessions: o.sessions, Timing: timing,
		Publish: func(e model.Event) {
			o.mu.Lock()
			defer o.mu.Unlock()
			o.events = append(o.events, e)
		}})
	t.Cleanup(o.svc.Close)
	return o
}

func (o *oven) start(t *testing.T, n model.ChatStart) (model.ChatStarted, error) {
	t.Helper()
	n.Agent = "oven"
	if n.Folder == "" {
		n.Folder = t.TempDir()
	}
	return o.svc.StartFrom(t.Context(), n)
}

// leftNothing says a refused start left no chat: none open, stored or told
// of, its agent stopped (or gone) and its session deleted.
func (o *oven) leftNothing(t *testing.T, name string) {
	t.Helper()
	testcheck.Wait(t, name+": its session deleted", func() bool {
		o.fakeAgent.mu.Lock()
		defer o.fakeAgent.mu.Unlock()
		return slices.Equal(o.deleted, []acp.SessionID{"s1"})
	})
	if open := o.svc.openChats(); len(open) != 0 {
		t.Errorf("%s: %d chats open", name, len(open))
	}
	o.sessions.mu.Lock()
	defer o.sessions.mu.Unlock()
	if len(o.sessions.saved) != 0 {
		t.Errorf("%s: stored %+v", name, o.sessions.saved)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.events) != 0 {
		t.Errorf("%s: told of %+v", name, o.events)
	}
	o.fakeAgent.mu.Lock()
	defer o.fakeAgent.mu.Unlock()
	if o.why == "" && !slices.Contains(o.wire, "stop") { // with a why, it quit on its own
		t.Errorf("%s: its agent wasn't stopped: %v", name, o.wire)
	}
}

// A start on a model and effort asked for is on them, by value or by name
// in any case, over the remembered ones; the mode and the other picks
// stay the remembered ones, and what is remembered doesn't change.
func TestAStartOnAnAskedModelAndEffort(t *testing.T) {
	for _, tc := range []struct {
		name, model, effort string
		on, heat, says      string
	}{
		{"by value", "wheat", "high", "wheat", "high", "wheat"},
		{"by value, another case", "WHEAT", "HIGH", "wheat", "high", "wheat"},
		{"by name", "rye 3", "full HEAT", "rye", "max", "rye"},
		{"by the shown value", "South/spelt", "", "south\x1fspelt", "", "south/spelt"},
		{"the remembered effort, which it offers", "wheat", "", "wheat", "high", "wheat"},
		{"the remembered effort, which it doesn't", "rye", "", "rye", "low", "rye"},
		{"an effort of the remembered model", "", "max", "rye", "max", "rye"},
		{"the default", "plain", "", "plain", "", "plain"},
	} {
		modes := &memModes{"oven": "auto", "oven/model": "rye", "oven/heat": "high"}
		was := maps.Clone(*modes)
		o := newOven(t, modes, model.HarnessInfo{}, Timing{})
		made, err := o.start(t, model.ChatStart{Model: tc.model, Effort: tc.effort})
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		c := o.svc.opened(made.ID)
		c.mu.Lock()
		on, heat, picked, mode, rec := c.currentLocked("model"), c.currentLocked("heat"), c.record.Picks["model"], c.record.Mode, c.record.Clone()
		c.mu.Unlock()
		if listed := o.svc.Model(rec); listed != tc.says {
			t.Errorf("%s: chats_list has it on %q", tc.name, listed)
		}
		if on != tc.on || heat != tc.heat || made.Model != tc.says || made.Effort != tc.heat || picked != tc.on || mode != "auto" {
			t.Errorf("%s: on %q at %q, said %+v, picked %q, mode %q", tc.name, on, heat, made, picked, mode)
		}
		if !maps.Equal(*modes, was) {
			t.Errorf("%s: remembered %v, was %v", tc.name, *modes, was)
		}
	}
}

// Every refusal says why and what is offered, and leaves no chat; it never
// goes on another model instead.
func TestAStartRefusedLeavesNoChat(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ask   model.ChatStart
		set   func(*oven)
		want  model.PickError
		offer string // its first and how many
	}{
		{"a model not offered", model.ChatStart{Model: "barley"}, nil, model.PickError{Why: model.PickNotOffered}, "plain 5"},
		{"part of a name", model.ChatStart{Model: "Wheat"[:3]}, nil, model.PickError{Why: model.PickNotOffered}, "plain 5"},
		{"a name two values share", model.ChatStart{Model: "spelt"}, nil, model.PickError{Why: model.PickAmbiguous}, "north/spelt 2"},
		{"no model option", model.ChatStart{Model: "wheat"}, func(o *oven) { o.session.ConfigOptions = nil }, model.PickError{Why: model.PickNoOption}, ""},
		{"an agent that refuses", model.ChatStart{Model: "wheat"}, func(o *oven) { o.setErr = errors.New("no flour") }, model.PickError{Why: model.PickRefused}, "plain 5"},
		{"an agent that stays where it is", model.ChatStart{Model: "wheat"},
			func(o *oven) {
				o.options = func(string, string) []acp.SessionConfigOption { return ovenOptions("plain", "") }
			}, model.PickError{Why: model.PickRefused}, "plain 5"},
		{"an effort the model doesn't offer", model.ChatStart{Model: "wheat", Effort: "max"}, nil, model.PickError{Effort: true, Why: model.PickNotOffered, Model: "wheat"}, "low 2"},
		{"a model with no levels", model.ChatStart{Model: "plain", Effort: "low"}, nil, model.PickError{Effort: true, Why: model.PickNoOption, Model: "plain"}, ""},
		{"an effort alone, not the remembered model's", model.ChatStart{Effort: "high"}, nil, model.PickError{Effort: true, Why: model.PickNotOffered, Model: "rye"}, "low 2"},
	} {
		modes := &memModes{"oven/model": "rye"}
		o := newOven(t, modes, model.HarnessInfo{}, Timing{})
		if tc.set != nil {
			tc.set(o)
		}
		o.early = []acp.SessionUpdate{{SessionUpdate: "session_info_update", // a title as the session opens would store and tell of the chat
			SessionInfoUpdate: &acp.SessionInfoUpdate{Title: acp.Nullable[string]{Value: new("Untitled loaf"), Present: true}}}}
		_, err := o.start(t, tc.ask)
		got, ok := errors.AsType[*model.PickError](err)
		if !ok {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got.Effort != tc.want.Effort || got.Why != tc.want.Why || tc.want.Effort && got.Model != tc.want.Model {
			t.Errorf("%s: %+v", tc.name, got)
		}
		first, n, _ := strings.Cut(tc.offer, " ")
		if tc.offer == "" && len(got.Offered) != 0 || tc.offer != "" && (len(got.Offered) == 0 || got.Offered[0].Value != first || strconv.Itoa(len(got.Offered)) != n) {
			t.Errorf("%s: offered %+v", tc.name, got.Offered)
		}
		if !maps.Equal(*modes, memModes{"oven/model": "rye"}) {
			t.Errorf("%s: remembered %v", tc.name, *modes)
		}
		o.leftNothing(t, tc.name)
	}
}

// The model and effort asked for are the chat's own picks: they come back
// after a sleep, and after a daemon restart, whatever is remembered.
func TestAnAskedModelSurvivesAReopen(t *testing.T) {
	modes := &memModes{"oven/model": "rye", "oven/heat": "max"}
	o := newOven(t, modes, model.HarnessInfo{}, Timing{})
	made, err := o.start(t, model.ChatStart{Model: "wheat", Effort: "high"})
	testcheck.NoErr(t, err)
	c := o.svc.opened(made.ID)
	turn(t, o.svc, c, "Bake.")
	testcheck.NoErr(t, o.svc.Sleep(c.id))
	o.set = nil
	turn(t, o.svc, c, "Again.")
	want := []string{`model="wheat"`, `heat="high"`}
	if !slices.Equal(o.set, want) {
		t.Errorf("woken: set %v", o.set)
	}
	c.mu.Lock()
	stored := c.record.Clone()
	c.mu.Unlock()
	o.set = nil
	svc := newService(t, []Kind{{Harness: model.HarnessInfo{Name: "oven"}, Launch: o.launch}},
		Options{Remembered: modes, Sessions: &memSessions{stored: []model.ChatRecord{stored}}, Scratch: t.TempDir()})
	c = reopened(t, svc, made.ID)
	if !slices.Equal(o.set, want) || picksOf(c)["model"] != "wheat" || picksOf(c)["heat"] != "high" {
		t.Errorf("restarted: set %v, picks %v", o.set, picksOf(c))
	}
}

// A title is the chat's name from its first record on, which its first
// message doesn't change.
func TestAStartWithATitle(t *testing.T) {
	for _, on := range []string{"", "wheat"} {
		o := newOven(t, &memModes{}, model.HarnessInfo{}, Timing{})
		made, err := o.start(t, model.ChatStart{Title: "Rye labels", Model: on})
		testcheck.NoErr(t, err)
		c := o.svc.opened(made.ID)
		turn(t, o.svc, c, "Make the labels for the loaves.")
		o.mu.Lock()
		records := 0
		for _, e := range o.events {
			if e.Record != nil {
				records++
				if e.Record.Name != "Rye labels" {
					t.Errorf("model %q: told of a chat named %q", on, e.Record.Name)
				}
			}
		}
		o.mu.Unlock()
		if records == 0 {
			t.Errorf("model %q: never told of", on)
		}
	}
}

// loneOption is the oven's options before its list has come: the model it
// is on alone.
func loneOption() []acp.SessionConfigOption {
	return []acp.SessionConfigOption{ovenOption("model", "model", "plain", ovenModels[:1])}
}

type startAnswer struct {
	made model.ChatStarted
	err  error
}

// lateStart starts ask on an oven whose list is late, rye its remembered
// model, and returns once the start waits for the list.
func lateStart(t *testing.T, ctx context.Context, ask model.ChatStart) (*oven, *chat, <-chan startAnswer) { //nolint:revive // t first, as every helper here
	t.Helper()
	o := newOven(t, &memModes{"oven/model": "rye"}, model.HarnessInfo{LateModels: true}, Timing{LateModels: time.Minute}) //nolint:contextcheck // the service is the test's; only the start runs on ctx
	o.session.ConfigOptions = loneOption()
	ask.Agent, ask.Folder = "oven", t.TempDir()
	done := make(chan startAnswer, 1)
	go func() {
		made, err := o.svc.StartFrom(ctx, ask)
		done <- startAnswer{made, err}
	}()
	c := o.waiting(t, done)
	return o, c, done
}

// waiting returns the chat once startup pauses for the agent's model list.
func (o *oven) waiting(t *testing.T, done <-chan startAnswer) *chat {
	t.Helper()
	var c *chat
	testcheck.Wait(t, "the start to wait for the list", func() bool {
		select {
		case a := <-done:
			t.Fatalf("answered before its list came: %+v, %v", a.made, a.err)
		default:
		}
		o.fakeAgent.mu.Lock()
		c, _ = o.h.(*chat)
		o.fakeAgent.mu.Unlock()
		if c == nil {
			return false
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.optionsTold != nil
	})
	return c
}

// An agent that quits before it could list or take a model, and a start
// that runs out of time, didn't say it lacks the model: the start failed,
// with why, and leaves no chat.
func TestAStartCutShortIsNoRefusedModel(t *testing.T) {
	failed := func(name string, o *oven, err, want error) {
		t.Helper()
		if _, refused := errors.AsType[*model.PickError](err); refused || !errors.Is(err, ErrStart) || !errors.Is(err, want) {
			t.Errorf("%s: %v", name, err)
		}
		o.leftNothing(t, name)
	}
	o, _, done := lateStart(t, t.Context(), model.ChatStart{Model: "wheat"})
	o.fakeAgent.mu.Lock()
	o.why = "exit 1: the oven is cold"
	o.fakeAgent.mu.Unlock()
	o.quit()
	err := (<-done).err
	failed("it quit before its list came", o, err, acp.ErrClosed)
	if quit, ok := errors.AsType[*QuitError](err); !ok || quit.Why != "exit 1: the oven is cold" {
		t.Errorf("it quit: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	o, _, done = lateStart(t, ctx, model.ChatStart{Model: "wheat"})
	cancel()
	failed("out of time", o, (<-done).err, context.Canceled)

	o = newOven(t, &memModes{}, model.HarnessInfo{}, Timing{})
	o.setErr = acp.ErrClosed
	_, err = o.start(t, model.ChatStart{Model: "wheat"})
	failed("it quit as the model was set", o, err, acp.ErrClosed)
}

// An agent whose models may come after its session opens (Freehand,
// OpenCode) is given a short while to list the one asked for, or the
// remembered one an effort is asked of; one whose list comes with
// the session is refused at once, and so is a late list without it.
func TestAStartWaitsForALateModelList(t *testing.T) {
	for _, tc := range []struct {
		name       string
		ask        model.ChatStart
		on, effort string
	}{
		{"a model", model.ChatStart{Model: "wheat"}, "wheat", "low"},
		{"an effort of the remembered model", model.ChatStart{Effort: "max"}, "rye", "max"},
	} {
		o, c, done := lateStart(t, t.Context(), tc.ask)
		send(c, acp.SessionUpdate{SessionUpdate: "config_option_update", ConfigOptionUpdate: &acp.ConfigOptionUpdate{ConfigOptions: ovenOptions("plain", "")}})
		if a := <-done; a.err != nil || a.made.Model != tc.on || a.made.Effort != tc.effort {
			t.Errorf("%s, once the list came: %+v, %v (set %v)", tc.name, a.made, a.err, o.set)
		}
	}

	o := newOven(t, &memModes{}, model.HarnessInfo{LateModels: true}, Timing{LateModels: time.Millisecond})
	o.session.ConfigOptions = loneOption()
	if _, err := o.start(t, model.ChatStart{Model: "wheat"}); err == nil {
		t.Error("a list that never came: not refused")
	}
	o.leftNothing(t, "a list that never came")
	o = newOven(t, &memModes{}, model.HarnessInfo{}, Timing{LateModels: time.Hour})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, err := o.svc.StartFrom(ctx, model.ChatStart{Agent: "oven", Folder: t.TempDir(), Model: "barley"}); err == nil || ctx.Err() != nil {
		t.Errorf("an agent whose list comes with its session: %v, waited %v", err, ctx.Err())
	}
}
