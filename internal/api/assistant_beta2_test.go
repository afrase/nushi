package api

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// fakeSettings are AssistantSettings that record what they are asked.
type fakeSettings struct {
	state model.Assistant
	calls []string // "agent codex", "offers on"
	err   error
}

func (f *fakeSettings) SetAgent(_ context.Context, agent string) (model.Assistant, error) {
	f.calls = append(f.calls, "agent "+agent)
	f.state.Agent = agent
	return f.state, f.err
}

func (f *fakeSettings) SetOffers(_ context.Context, on bool) (model.Assistant, error) {
	f.calls = append(f.calls, "offers "+onWord(on))
	f.state.OffersOff = !on
	return f.state, f.err
}

func (f *fakeSettings) DreamSteps() string { return "Consolidation of your memory." }

// fakeDreams are Dreams that record what they are asked.
type fakeDreams struct {
	dreams model.Dreams
	calls  []string // "undo run", "restore what run"
	err    error
}

func (f *fakeDreams) Dreams(context.Context) (model.Dreams, error) { return f.dreams, f.err }

func (f *fakeDreams) Undo(_ context.Context, run string) (model.Dream, error) {
	f.calls = append(f.calls, "undo "+run)
	return model.Dream{Run: run, Undone: time.UnixMilli(1_765_000_000_000)}, f.err
}

func (f *fakeDreams) Restore(_ context.Context, what model.RestoreWhat, run string) error {
	f.calls = append(f.calls, "restore "+string(what)+" "+run)
	return f.err
}

// fakeSheet is a ScheduleSheet that records what it is asked.
type fakeSheet struct {
	saved []model.ScheduleEdit
	check []bool
	calls []string // "delete file", "stop file"
	err   error
}

func (f *fakeSheet) Save(_ context.Context, e model.ScheduleEdit, checkOnly bool) (model.Schedule, error) {
	f.saved, f.check = append(f.saved, e), append(f.check, checkOnly)
	return model.Schedule{File: e.File, Name: e.Name, When: e.When, Words: "Weekdays at 08:00", On: e.On, Late: e.Late}, f.err
}

func (f *fakeSheet) Delete(_ context.Context, file string) error {
	f.calls = append(f.calls, "delete "+file)
	return f.err
}

func (f *fakeSheet) Stop(_ context.Context, file string) error {
	f.calls = append(f.calls, "stop "+file)
	return f.err
}

// Each of the assistant's beta 2 calls reaches its service with what the
// client sent, and answers what the service says; GetAssistant carries
// the dream's steps once the settings are served.
func TestAssistantBeta2Calls(t *testing.T) {
	a := &fakeAssistant{state: model.Assistant{On: true, ChatID: "c_8f2a", OffersOff: true, OffersProblem: "Can't read options.json: bad JSON"}}
	set := &fakeSettings{state: a.state}
	dr := &fakeDreams{dreams: model.Dreams{List: []model.Dream{{Run: "r2", Days: []string{"2026-12-13"}}, {Run: "r1"}}, Next: "r2"}}
	sh := &fakeSheet{}
	s := &server{Services{Assistant: a, AssistantSettings: set, Dreams: dr, ScheduleSheet: sh}}
	ctx := t.Context()

	got, err := s.GetAssistant(ctx, connect.NewRequest(&nushiv1.GetAssistantRequest{}))
	if err != nil || got.Msg.GetDreamSteps() != "Consolidation of your memory." || !got.Msg.GetAssistant().GetOffersOff() ||
		got.Msg.GetAssistant().GetOffersProblem() == "" {
		t.Fatalf("GetAssistant: %v, %v", got, err)
	}
	agent, err := s.SetAssistantAgent(ctx, connect.NewRequest(&nushiv1.SetAssistantAgentRequest{Agent: "codex"}))
	if err != nil || agent.Msg.GetAssistant().GetAgent() != "codex" {
		t.Fatalf("SetAssistantAgent: %v, %v", agent, err)
	}
	offers, err := s.SetAssistantOffers(ctx, connect.NewRequest(&nushiv1.SetAssistantOffersRequest{On: true}))
	if err != nil || offers.Msg.GetAssistant().GetOffersOff() {
		t.Fatalf("SetAssistantOffers: %v, %v", offers, err)
	}
	if !slices.Equal(set.calls, []string{"agent codex", "offers on"}) {
		t.Errorf("the settings were asked %q", set.calls)
	}

	list, err := s.ListDreams(ctx, connect.NewRequest(&nushiv1.ListDreamsRequest{}))
	if err != nil || len(list.Msg.GetDreams()) != 2 || list.Msg.GetDreams()[0].GetRun() != "r2" || list.Msg.GetNext() != "r2" ||
		!slices.Equal(list.Msg.GetDreams()[0].GetDays(), []string{"2026-12-13"}) {
		t.Fatalf("ListDreams: %v, %v", list, err)
	}
	undo, err := s.UndoDream(ctx, connect.NewRequest(&nushiv1.UndoDreamRequest{Run: "r2"}))
	if err != nil || undo.Msg.GetDream().GetRun() != "r2" || undo.Msg.GetDream().GetUndone() == 0 {
		t.Fatalf("UndoDream: %v, %v", undo, err)
	}
	for _, r := range []*nushiv1.RestoreAssistantFileRequest{{What: "dream"}, {What: "chat", Run: "r1"}} {
		if _, err := s.RestoreAssistantFile(ctx, connect.NewRequest(r)); err != nil {
			t.Fatalf("RestoreAssistantFile %v: %v", r, err)
		}
	}
	if !slices.Equal(dr.calls, []string{"undo r2", "restore dream ", "restore chat r1"}) {
		t.Errorf("the dreams were asked %q", dr.calls)
	}

	once := true
	saved, err := s.SaveSchedule(ctx, connect.NewRequest(&nushiv1.SaveScheduleRequest{File: "morning-prep.md", Name: "Morning prep",
		When: "weekdays 08:00", Task: "Prep my 1:1 with Ben.", On: true, Late: true, OnceADay: &once, CheckOnly: true}))
	if err != nil || saved.Msg.GetSchedule().GetWords() != "Weekdays at 08:00" || saved.Msg.GetSchedule().GetFile() != "morning-prep.md" {
		t.Fatalf("SaveSchedule: %v, %v", saved, err)
	}
	want := model.ScheduleEdit{File: "morning-prep.md", Name: "Morning prep", When: "weekdays 08:00", Task: "Prep my 1:1 with Ben.", On: true, Late: true}
	if len(sh.saved) != 1 || sh.saved[0].OnceADay == nil || !*sh.saved[0].OnceADay || !sh.check[0] {
		t.Fatalf("the sheet saved %+v, check only %v", sh.saved, sh.check)
	}
	first := sh.saved[0]
	first.OnceADay = nil
	if first != want {
		t.Errorf("the sheet saved %+v, want %+v", first, want)
	}
	// An app before API 178 sends no once a day: the sheet keeps the file's.
	if _, err := s.SaveSchedule(ctx, connect.NewRequest(&nushiv1.SaveScheduleRequest{File: "morning-prep.md", Name: "Morning prep",
		When: "weekdays 08:00", On: true})); err != nil {
		t.Fatal(err)
	}
	if len(sh.saved) != 2 || sh.saved[1].OnceADay != nil {
		t.Errorf("an old app's save = %+v", sh.saved)
	}
	if _, err := s.DeleteSchedule(ctx, connect.NewRequest(&nushiv1.DeleteScheduleRequest{File: "morning-prep.md"})); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StopScheduleRun(ctx, connect.NewRequest(&nushiv1.StopScheduleRunRequest{File: "dream.md"})); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sh.calls, []string{"delete morning-prep.md", "stop dream.md"}) {
		t.Errorf("the sheet was asked %q", sh.calls)
	}
}

// A request the services can't take is refused before they are asked: a
// schedule named by a path, an empty agent or run, something Restore
// doesn't know; a service's error refuses the call.
func TestAssistantBeta2CallsRefuse(t *testing.T) {
	set, dr, sh := &fakeSettings{}, &fakeDreams{}, &fakeSheet{}
	s := &server{Services{AssistantSettings: set, Dreams: dr, ScheduleSheet: sh}}
	ctx := t.Context()
	invalidArg := func(name string, err error) {
		t.Helper()
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: %v, want InvalidArgument", name, err)
		}
	}
	for _, file := range []string{"", ".", "..", "../assistant.json", "sub/x.md", "/etc/passwd"} {
		_, err := s.SaveSchedule(ctx, connect.NewRequest(&nushiv1.SaveScheduleRequest{File: file, Name: "x", When: "daily 08:00"}))
		invalidArg("SaveSchedule "+file, err)
		_, err = s.DeleteSchedule(ctx, connect.NewRequest(&nushiv1.DeleteScheduleRequest{File: file}))
		invalidArg("DeleteSchedule "+file, err)
		_, err = s.StopScheduleRun(ctx, connect.NewRequest(&nushiv1.StopScheduleRunRequest{File: file}))
		invalidArg("StopScheduleRun "+file, err)
	}
	_, err := s.SetAssistantAgent(ctx, connect.NewRequest(&nushiv1.SetAssistantAgentRequest{}))
	invalidArg("SetAssistantAgent with no agent", err)
	_, err = s.UndoDream(ctx, connect.NewRequest(&nushiv1.UndoDreamRequest{}))
	invalidArg("UndoDream with no run", err)
	for _, r := range []*nushiv1.RestoreAssistantFileRequest{{What: "", Run: "r1"}, {What: "options", Run: "r1"}, {What: "chat"}} {
		_, err = s.RestoreAssistantFile(ctx, connect.NewRequest(r))
		invalidArg("RestoreAssistantFile "+r.String(), err)
	}
	if len(set.calls) != 0 || len(dr.calls) != 0 || len(sh.saved) != 0 || len(sh.calls) != 0 {
		t.Errorf("the services were asked %q, %q, %v, %q", set.calls, dr.calls, sh.saved, sh.calls)
	}

	set.err, dr.err, sh.err = errors.New("a turn runs"), errors.New("the dream is running"), errors.New("the assistant is off")
	errs := map[string]error{}
	_, errs["SetAssistantAgent"] = s.SetAssistantAgent(ctx, connect.NewRequest(&nushiv1.SetAssistantAgentRequest{Agent: "codex"}))
	_, errs["SetAssistantOffers"] = s.SetAssistantOffers(ctx, connect.NewRequest(&nushiv1.SetAssistantOffersRequest{}))
	_, errs["ListDreams"] = s.ListDreams(ctx, connect.NewRequest(&nushiv1.ListDreamsRequest{}))
	_, errs["UndoDream"] = s.UndoDream(ctx, connect.NewRequest(&nushiv1.UndoDreamRequest{Run: "r1"}))
	_, errs["RestoreAssistantFile"] = s.RestoreAssistantFile(ctx, connect.NewRequest(&nushiv1.RestoreAssistantFileRequest{What: "dream"}))
	_, errs["SaveSchedule"] = s.SaveSchedule(ctx, connect.NewRequest(&nushiv1.SaveScheduleRequest{File: "dream.md"}))
	_, errs["DeleteSchedule"] = s.DeleteSchedule(ctx, connect.NewRequest(&nushiv1.DeleteScheduleRequest{File: "tea.md"}))
	_, errs["StopScheduleRun"] = s.StopScheduleRun(ctx, connect.NewRequest(&nushiv1.StopScheduleRunRequest{File: "tea.md"}))
	for name, err := range errs {
		if connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Errorf("%s: %v, want FailedPrecondition", name, err)
		}
	}
}

// A daemon that serves none of the beta 2 services answers each of their
// calls Unimplemented, as an older one would, and GetAssistant leaves the
// dream's steps empty.
func TestAssistantBeta2CallsWithoutServices(t *testing.T) {
	s := &server{Services{Assistant: &fakeAssistant{}}}
	ctx := t.Context()
	got, err := s.GetAssistant(ctx, connect.NewRequest(&nushiv1.GetAssistantRequest{}))
	if err != nil || got.Msg.GetDreamSteps() != "" {
		t.Errorf("GetAssistant without the settings: %v, %v", got, err)
	}
	errs := map[string]error{}
	_, errs["SetAssistantAgent"] = s.SetAssistantAgent(ctx, connect.NewRequest(&nushiv1.SetAssistantAgentRequest{Agent: "codex"}))
	_, errs["SetAssistantOffers"] = s.SetAssistantOffers(ctx, connect.NewRequest(&nushiv1.SetAssistantOffersRequest{On: true}))
	_, errs["ListDreams"] = s.ListDreams(ctx, connect.NewRequest(&nushiv1.ListDreamsRequest{}))
	_, errs["UndoDream"] = s.UndoDream(ctx, connect.NewRequest(&nushiv1.UndoDreamRequest{Run: "r1"}))
	_, errs["RestoreAssistantFile"] = s.RestoreAssistantFile(ctx, connect.NewRequest(&nushiv1.RestoreAssistantFileRequest{What: "dream"}))
	_, errs["SaveSchedule"] = s.SaveSchedule(ctx, connect.NewRequest(&nushiv1.SaveScheduleRequest{File: "dream.md"}))
	_, errs["DeleteSchedule"] = s.DeleteSchedule(ctx, connect.NewRequest(&nushiv1.DeleteScheduleRequest{File: "tea.md"}))
	_, errs["StopScheduleRun"] = s.StopScheduleRun(ctx, connect.NewRequest(&nushiv1.StopScheduleRunRequest{File: "tea.md"}))
	for name, err := range errs {
		if connect.CodeOf(err) != connect.CodeUnimplemented {
			t.Errorf("%s: %v, want Unimplemented", name, err)
		}
	}
}

// A paired device is refused each beta 2 call before its service is
// asked.
func TestAssistantBeta2FromADevice(t *testing.T) {
	set, dr, sh := &fakeSettings{}, &fakeDreams{}, &fakeSheet{}
	c := asDevice(t, ForDevices(Services{Assistant: &fakeAssistant{}, AssistantSettings: set, Dreams: dr, ScheduleSheet: sh}), "d2")
	ctx := t.Context()
	errs := map[string]error{}
	_, errs["SetAssistantAgent"] = c.SetAssistantAgent(ctx, connect.NewRequest(&nushiv1.SetAssistantAgentRequest{Agent: "codex"}))
	_, errs["SetAssistantOffers"] = c.SetAssistantOffers(ctx, connect.NewRequest(&nushiv1.SetAssistantOffersRequest{On: true}))
	_, errs["ListDreams"] = c.ListDreams(ctx, connect.NewRequest(&nushiv1.ListDreamsRequest{}))
	_, errs["UndoDream"] = c.UndoDream(ctx, connect.NewRequest(&nushiv1.UndoDreamRequest{Run: "r1"}))
	_, errs["RestoreAssistantFile"] = c.RestoreAssistantFile(ctx, connect.NewRequest(&nushiv1.RestoreAssistantFileRequest{What: "dream"}))
	_, errs["SaveSchedule"] = c.SaveSchedule(ctx, connect.NewRequest(&nushiv1.SaveScheduleRequest{File: "dream.md"}))
	_, errs["DeleteSchedule"] = c.DeleteSchedule(ctx, connect.NewRequest(&nushiv1.DeleteScheduleRequest{File: "tea.md"}))
	_, errs["StopScheduleRun"] = c.StopScheduleRun(ctx, connect.NewRequest(&nushiv1.StopScheduleRunRequest{File: "tea.md"}))
	for name, err := range errs {
		if connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s from a device: %v, want PermissionDenied", name, err)
		}
	}
	if len(set.calls) != 0 || len(dr.calls) != 0 || len(sh.saved) != 0 || len(sh.calls) != 0 {
		t.Errorf("a device's calls reached the services: %q, %q, %v, %q", set.calls, dr.calls, sh.saved, sh.calls)
	}
}
