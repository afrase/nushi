package chats

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// mill is an agent that has a default among its models.
type mill struct{ model.HarnessInfo }

func (mill) Default(_ model.ConfigOption, v model.ConfigValue) bool { return v.Value == "auto" }

// millOptions are a mill's options on a model at an effort. Its models are in
// groups, one of them in two, and its option of them isn't called "model". Two
// take efforts, each its own.
func millOptions(on, effort string) []acp.SessionConfigOption {
	shared := acp.SessionConfigSelectOption{Value: "a/b/c", Description: "Coarse"}
	grain := ovenOption("grain", modelCategory, on, []acp.SessionConfigSelectOption{{Value: "auto", Name: "Auto"}})
	grain.Select.Options.Grouped = []acp.SessionConfigSelectGroup{
		{Name: "North", Options: []acp.SessionConfigSelectOption{{Value: "north\x1fspelt", Name: "Spelt"}, shared}},
		{Name: "South", Options: []acp.SessionConfigSelectOption{{Value: "south\x1fspelt", Name: "Spelt"}, shared}},
	}
	out := []acp.SessionConfigOption{grain}
	switch on {
	case "north\x1fspelt":
		out = append(out, ovenOption("heat", effortCategory, effort, []acp.SessionConfigSelectOption{{Value: "low", Name: "Low"}, {Value: "high", Name: "High"}}))
	case "south\x1fspelt":
		out = append(out, ovenOption("heat", effortCategory, effort, []acp.SessionConfigSelectOption{{Value: "max", Name: "Full heat"}}))
	}
	return out
}

// milled are the models of millOptions, with the efforts of the one on.
func milled(on string, efforts ...model.ConfigValue) model.SavedModels {
	out := model.SavedModels{State: model.SavedKnown, Models: []model.SavedModel{{Value: "auto", Name: "Auto", Default: true}, {Value: "north\x1fspelt", Name: "Spelt", Group: "North"},
		{Value: "a/b/c", Name: "a/b/c"}, {Value: "south\x1fspelt", Name: "Spelt", Group: "South"}}}
	for i, m := range out.Models {
		if m.Value == on {
			out.Models[i].Efforts = model.EffortsUnconfirmed
			out.Models[i].Effort = model.ConfigOption{ID: "heat", Name: "heat", Category: effortCategory, Type: "select", Values: efforts}
		}
	}
	return out
}

// mills are the agents "oven" and "kiln", both mills that open a session with
// the same options, and what is remembered of them.
type mills struct {
	svc   *Service
	agent *fakeAgent
	modes *memModes
}

func newMills(t *testing.T, late bool, saved SavedModelReader, options []acp.SessionConfigOption) *mills {
	t.Helper()
	m := &mills{agent: &fakeAgent{numberSessions: true}, modes: &memModes{}}
	m.agent.session.ConfigOptions = options
	kind := func(name string) Kind {
		return Kind{Harness: mill{model.HarnessInfo{Name: name, LateModels: late}}, Launch: m.agent.launch, Saved: saved}
	}
	m.svc = newService(t, []Kind{kind("oven"), kind("kiln")}, Options{Remembered: m.modes})
	t.Cleanup(m.svc.Close)
	return m
}

// reached is all that reached the agents, and how many chats there are.
func (m *mills) reached() string {
	m.agent.mu.Lock()
	defer m.agent.mu.Unlock()
	a := m.agent
	return fmt.Sprint(a.launches, a.newSessions, a.forks, a.loads, a.resumes, a.steps, a.set, a.wire, a.called, len(m.svc.openChats()))
}

// draft asks for a draft, of the oven unless it names another, and checks that
// nothing reached an agent for it.
func (m *mills) draft(t *testing.T, d model.ChatDraft) model.DraftChoices {
	t.Helper()
	d.Agent = cmp.Or(d.Agent, "oven")
	was := m.reached()
	out, err := m.svc.Draft(d)
	testcheck.NoErr(t, err)
	if now := m.reached(); now != was {
		t.Errorf("a draft reached an agent: %s, was %s", now, was)
	}
	return out
}

// relist has c's agent tell it these options.
func relist(c *chat, options []acp.SessionConfigOption) {
	c.mu.Lock()
	sid := acp.SessionID(c.sid)
	c.mu.Unlock()
	_ = c.SessionUpdate(c.svc.ctx, &acp.SessionNotification{SessionID: sid, Update: acp.SessionUpdate{SessionUpdate: "config_option_update",
		ConfigOptionUpdate: &acp.ConfigOptionUpdate{ConfigOptions: options}}})
}

// With an awake chat of its agent in its folder a draft has that chat's models as
// the agent lists them, and only the efforts of the one the chat is on. What it
// would start on is never what that chat is on.
func TestADraftGoesByAnAwakeChat(t *testing.T) {
	m, folder := newMills(t, false, nil, millOptions("north\x1fspelt", "high")), t.TempDir()
	startChat(t, m.svc, folder)
	want := milled("north\x1fspelt", model.ConfigValue{Value: "low", Name: "Low"}, model.ConfigValue{Value: "high", Name: "High"})
	type pick = model.DraftPick
	for name, tc := range map[string]struct {
		asked         string
		modes         memModes
		model, effort pick
	}{
		"nothing picked": {},
		"remembered": {modes: memModes{"oven/grain": "north\x1fspelt", "oven/heat": "low"},
			model: pick{Value: "north\x1fspelt", From: model.DraftRemembered}, effort: pick{Value: "low", From: model.DraftRemembered}},
		"never an effort":              {modes: memModes{"oven/grain": "north\x1fspelt"}, model: pick{Value: "north\x1fspelt", From: model.DraftRemembered}},
		"an effort it doesn't take":    {modes: memModes{"oven/grain": "north\x1fspelt", "oven/heat": "max"}, model: pick{Value: "north\x1fspelt", From: model.DraftRemembered}, effort: pick{Missing: "max"}},
		"one whose efforts are others": {asked: "south\x1fspelt", modes: memModes{"oven/heat": "low"}, model: pick{Value: "south\x1fspelt", From: model.DraftAsked}},
		"one in two groups":            {asked: "a/b/c", model: pick{Value: "a/b/c", From: model.DraftAsked}},
		"asked for as it is shown":     {asked: "north/spelt", model: pick{Missing: "north/spelt"}},
		"asked for by name":            {asked: "Spelt", model: pick{Missing: "Spelt"}},
		"remembered and gone":          {modes: memModes{"oven/grain": "rye"}, model: pick{Missing: "rye"}},
		"of no option it has":          {modes: memModes{"oven/model": "auto"}},
		"another agent's":              {modes: memModes{"kiln/grain": "auto"}},
	} {
		t.Run(name, func(t *testing.T) {
			*m.modes = tc.modes
			got := m.draft(t, model.ChatDraft{Folder: folder, Model: tc.asked})
			if got.Model != tc.model || got.Effort != tc.effort {
				t.Errorf("on %+v at %+v, want %+v at %+v", got.Model, got.Effort, tc.model, tc.effort)
			}
			if !reflect.DeepEqual(got.SavedModels, want) {
				t.Errorf("the choices are %+v, want %+v", got.SavedModels, want)
			}
		})
	}
}

// The only model is the default, but not when it may be listed just because the
// chat is on it, or beside one that can't be named.
func TestTheOnlyModelOfAnAwakeChat(t *testing.T) {
	plain := ovenModels[:1]
	for name, tc := range map[string]struct {
		on     string
		models []acp.SessionConfigSelectOption
		want   model.DraftPick
	}{
		"the only one":         {"", plain, model.DraftPick{Value: "plain", From: model.DraftDefault}},
		"the one it is on":     {"plain", plain, model.DraftPick{}},
		"another has no value": {"", []acp.SessionConfigSelectOption{{Name: "Any"}, plain[0]}, model.DraftPick{}},
	} {
		m, folder := newMills(t, false, nil, []acp.SessionConfigOption{ovenOption("grain", modelCategory, tc.on, tc.models)}), t.TempDir()
		startChat(t, m.svc, folder)
		if got := m.draft(t, model.ChatDraft{Folder: folder}); got.State != model.SavedKnown || len(got.Models) != 1 || got.Model != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

// With no chat to go by, or one whose list isn't there yet, a draft knows
// nothing, and says nothing of what is remembered.
func TestADraftWithNoAwakeChat(t *testing.T) {
	all := millOptions("north\x1fspelt", "high")
	twice := loneOption()
	twice[0].Select.Options.Ungrouped = append(slices.Clone(ovenModels[:1]), ovenModels[0])
	marked := func(mark func(*chat)) func(*testing.T, *mills, *chat) {
		return func(_ *testing.T, _ *mills, c *chat) {
			c.mu.Lock()
			defer c.mu.Unlock()
			mark(c)
		}
	}
	for name, tc := range map[string]struct {
		options []acp.SessionConfigOption
		late    bool
		draft   model.ChatDraft // in the chat's folder unless it names one
		scratch bool
		then    func(*testing.T, *mills, *chat)
	}{
		"in another folder": {options: all, draft: model.ChatDraft{Folder: t.TempDir()}},
		"in a new folder":   {options: all, scratch: true},
		"of another agent":  {options: all, draft: model.ChatDraft{Agent: "kiln"}},
		"asleep": {options: all, then: func(t *testing.T, m *mills, c *chat) {
			t.Helper()
			testcheck.NoErr(t, m.svc.Sleep(c.id))
		}},
		"its agent quit": {options: all, then: func(t *testing.T, m *mills, c *chat) {
			t.Helper()
			m.agent.quit()
			testcheck.Wait(t, "the chat to let go of its agent", func() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.agent == nil })
		}},
		"its agent quit just now": {options: all, then: func(_ *testing.T, m *mills, c *chat) {
			gone := &proc{m.agent, make(chan struct{})}
			gone.end()
			c.mu.Lock()
			defer c.mu.Unlock()
			c.agent = gone
		}},
		"opening":                {options: all, then: marked(func(c *chat) { c.opening = true })},
		"not on its picks yet":   {options: all, then: marked(func(c *chat) { c.reapplying = true })},
		"stopping":               {options: all, then: marked(func(c *chat) { c.stopping = true })},
		"being deleted":          {options: all, then: marked(func(c *chat) { c.halting = true })},
		"its list is late":       {options: loneOption(), late: true},
		"one twice, and late":    {options: twice, late: true},
		"with no choice of them": {options: all[1:]},
		"its option has no id":   {options: []acp.SessionConfigOption{ovenOption("", modelCategory, "plain", ovenModels)}},
		"with an empty list":     {options: []acp.SessionConfigOption{ovenOption("grain", modelCategory, "auto", nil)}},
	} {
		t.Run(name, func(t *testing.T) {
			m, folder := newMills(t, tc.late, nil, tc.options), t.TempDir()
			c := startChat(t, m.svc, folder)
			if tc.then != nil {
				tc.then(t, m, c)
			}
			*m.modes = memModes{"oven/grain": "auto", "kiln/grain": "auto"}
			if !tc.scratch {
				tc.draft.Folder = cmp.Or(tc.draft.Folder, folder)
			}
			if got := m.draft(t, tc.draft); !reflect.DeepEqual(got, model.DraftChoices{}) {
				t.Errorf("%+v", got)
			}
		})
	}
}

// Of several chats the one whose agent started last is gone by, then the first by
// id. One that can't say, or whose list isn't whole, is passed over.
func TestWhichAwakeChatADraftGoesBy(t *testing.T) {
	m, folder := newMills(t, true, nil, loneOption()), t.TempDir()
	var made []*chat
	for range 4 {
		made = append(made, startChat(t, m.svc, folder))
	}
	slices.SortFunc(made, func(a, b *chat) int { return cmp.Compare(a.id, b.id) })
	began := func(c *chat, hour int) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.agentBegan = firstBaker.Add(time.Duration(hour) * time.Hour)
	}
	goesBy := func(why, on string) {
		t.Helper()
		for range 10 { // the chats come in any order
			got := m.draft(t, model.ChatDraft{Folder: folder})
			if i := slices.IndexFunc(got.Models, func(m model.SavedModel) bool { return m.Effort.ID != "" }); i < 0 || got.Models[i].Value != on {
				t.Fatalf("%s: %+v, want the one on %q", why, got.SavedModels, on)
			}
		}
	}
	for i, c := range made {
		began(c, i) // the last has the lone model only
	}
	relist(made[0], millOptions("south\x1fspelt", "max"))
	goesBy("the only whole list", "south\x1fspelt")
	relist(made[2], millOptions("north\x1fspelt", "low"))
	goesBy("the last of two", "north\x1fspelt")
	began(made[0], 2)
	goesBy("two at once", "south\x1fspelt")
	began(made[2], 5)
	made[2].mu.Lock()
	made[2].opening = true
	made[2].mu.Unlock()
	goesBy("the last one opening", "south\x1fspelt")
}

// A draft's choices are its own, also while the chat's change, and its efforts are
// always those of the model they came with.
func TestADraftWhileAChatsModelChanges(t *testing.T) {
	m, folder := newMills(t, false, nil, millOptions("north\x1fspelt", "low")), t.TempDir()
	c := startChat(t, m.svc, folder)
	north := milled("north\x1fspelt", model.ConfigValue{Value: "low", Name: "Low"}, model.ConfigValue{Value: "high", Name: "High"})
	south := milled("south\x1fspelt", model.ConfigValue{Value: "max", Name: "Full heat"})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 100 {
			relist(c, millOptions("south\x1fspelt", "max"))
			relist(c, millOptions("north\x1fspelt", "high"))
		}
	}()
	for range 200 {
		got := m.draft(t, model.ChatDraft{Folder: folder}).SavedModels
		if !reflect.DeepEqual(got, north) && !reflect.DeepEqual(got, south) {
			t.Fatalf("%+v", got)
		}
		for i := range got.Models {
			got.Models[i].Name = "changed"
			for j := range got.Models[i].Effort.Values {
				got.Models[i].Effort.Values[j].Name = "changed"
			}
		}
	}
	<-done
}

// After a change of the chat's model the efforts are the new one's. They are not
// known while the agent hasn't listed them, and a change that waits isn't told.
func TestADraftAfterAChatsModelChanged(t *testing.T) {
	m, folder := newMills(t, false, nil, millOptions("north\x1fspelt", "high")), t.TempDir()
	c := startChat(t, m.svc, folder)
	pick := func(value string) {
		t.Helper()
		testcheck.NoErr(t, m.svc.SetConfig(t.Context(), c.id, "grain", value))
	}
	is := func(why string, want model.SavedModels, effort model.DraftPick) {
		t.Helper()
		if got := m.draft(t, model.ChatDraft{Folder: folder}); !reflect.DeepEqual(got.SavedModels, want) || got.Effort != effort {
			t.Errorf("%s: %+v at %+v, want %+v at %+v", why, got.SavedModels, got.Effort, want, effort)
		}
	}
	north := milled("north\x1fspelt", model.ConfigValue{Value: "low", Name: "Low"}, model.ConfigValue{Value: "high", Name: "High"})
	south := milled("south\x1fspelt", model.ConfigValue{Value: "max", Name: "Full heat"})
	*m.modes = memModes{"oven/heat": "high"}
	pick("south\x1fspelt") // answered with no options
	is("not listed yet", milled(""), model.DraftPick{})
	relist(c, millOptions("south\x1fspelt", "max"))
	is("listed", south, model.DraftPick{Missing: "high"})
	m.agent.options = func(_, value string) []acp.SessionConfigOption { return millOptions(value, "low") }
	pick("north\x1fspelt")
	is("listed at once", north, model.DraftPick{Value: "high", From: model.DraftRemembered})
	pick("auto")
	is("one with no efforts", milled(""), model.DraftPick{})
	pick("north\x1fspelt")
	c.mu.Lock()
	c.pending = map[string]pendingChange{"grain": {value: "south\x1fspelt"}, "heat": {value: "low"}}
	c.mu.Unlock()
	is("with changes that wait", north, model.DraftPick{Value: "high", From: model.DraftRemembered})
}

// A whole list goes before a newer one of only the model its chat is on, which
// stands for itself when there is no other.
func TestAWholeListGoesBeforeAPartOfOne(t *testing.T) {
	lone := []acp.SessionConfigOption{ovenOption("grain", modelCategory, "wheat", ovenModels[1:2]), millOptions("north\x1fspelt", "high")[1]}
	m, folder := newMills(t, false, nil, lone), t.TempDir()
	older, newer := startChat(t, m.svc, folder), startChat(t, m.svc, folder)
	newer.mu.Lock()
	newer.agentBegan = newer.agentBegan.Add(time.Hour)
	newer.mu.Unlock()
	*m.modes = memModes{"oven/grain": "rye"}
	got := m.draft(t, model.ChatDraft{Folder: folder})
	if !got.Partial || len(got.Models) != 1 || got.Models[0].Efforts != model.EffortsUnconfirmed || got.Model != (model.DraftPick{Missing: "rye"}) {
		t.Errorf("by parts alone: %+v", got)
	}
	relist(older, millOptions("auto", ""))
	if got := m.draft(t, model.ChatDraft{Folder: folder}); !reflect.DeepEqual(got.SavedModels, milled("")) {
		t.Errorf("by the older, whole one: %+v", got.SavedModels)
	}
	relist(newer, millOptions("north\x1fspelt", "low"))
	if got := m.draft(t, model.ChatDraft{Folder: folder}); got.Models[1].Efforts != model.EffortsUnconfirmed {
		t.Errorf("by the newer, once it is whole: %+v", got.SavedModels)
	}
}

// A model is known by its value alone when it is listed in two ways, and its
// efforts only when they can be picked. They are never confirmed: of two models
// Ante lists its whole ladder for one that names no efforts.
func TestWhatAListTells(t *testing.T) {
	rye, south, other := model.ConfigValue{Value: "rye", Name: "Rye", Group: "North"}, model.ConfigValue{Value: "rye", Name: "Rye", Group: "South"}, model.ConfigValue{Value: "oat"}
	labeled, bare := model.SavedModel{Value: "rye", Name: "Rye", Group: "North"}, model.SavedModel{Value: "rye", Name: "rye"}
	levels := []model.ConfigValue{{Value: "min"}, {Value: "low"}, {Value: "medium"}, {Value: "high"}, {Value: "xhigh"}, {Value: "max"}}
	heated := labeled
	heated.Efforts, heated.Effort = model.EffortsUnconfirmed, model.ConfigOption{ID: "heat", Values: levels}
	for name, tc := range map[string]struct {
		models []model.ConfigValue
		effort model.ConfigOption
		want   model.SavedModel
	}{
		"maybe a guess":           {[]model.ConfigValue{rye, other}, model.ConfigOption{ID: "heat", Current: "medium", Values: levels}, heated},
		"some with no value":      {[]model.ConfigValue{rye, other}, model.ConfigOption{ID: "heat", Values: append([]model.ConfigValue{{Name: "Any"}}, levels...)}, heated},
		"none with a value":       {[]model.ConfigValue{rye, other}, model.ConfigOption{ID: "heat", Values: []model.ConfigValue{{Name: "Any"}}}, labeled},
		"of an option with no id": {[]model.ConfigValue{rye, other}, model.ConfigOption{Values: levels}, labeled},
		"listed twice alike":      {[]model.ConfigValue{rye, rye, other}, model.ConfigOption{ID: "heat", Values: levels}, heated},
		"in two groups":           {[]model.ConfigValue{rye, other, south}, model.ConfigOption{ID: "heat", Values: levels}, bare},
		"first in none":           {[]model.ConfigValue{{Value: "rye"}, south, other}, model.ConfigOption{ID: "heat", Values: levels}, bare},
		"and in one again":        {[]model.ConfigValue{rye, south, rye, other}, model.ConfigOption{ID: "heat", Values: levels}, bare},
	} {
		tc.effort.Values = slices.Clone(tc.effort.Values)
		got := offeredOn(model.ConfigOption{ID: "grain", Current: "rye", Values: tc.models}, tc.effort)
		if len(got.Models) != 2 || got.Partial || !reflect.DeepEqual(got.Models[0], tc.want) {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

// An agent that saves its models is never helped out by an awake chat.
func TestSavedModelsGoBeforeAnAwakeChat(t *testing.T) {
	known := model.SavedModels{State: model.SavedKnown, Models: []model.SavedModel{loaf("north", "rye")}}
	for name, have := range map[string]model.SavedModels{"not on this system": {}, "to set up": {State: model.SavedNeedsSetup}, "known": known} {
		m, folder := newMills(t, false, savedLoaves{have: have}, millOptions("auto", "")), t.TempDir()
		startChat(t, m.svc, folder)
		if got := m.draft(t, model.ChatDraft{Folder: folder}); !reflect.DeepEqual(got.SavedModels, have) {
			t.Errorf("%s: %+v, want %+v", name, got.SavedModels, have)
		}
	}
}
