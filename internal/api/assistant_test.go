package api

import (
	"context"
	"errors"
	"slices"
	"testing"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// fakeAssistant is an Assistant that records what it is asked.
type fakeAssistant struct {
	state model.Assistant
	set   []string // "on agent about" of each Set
	err   error
}

func (f *fakeAssistant) State() model.Assistant { return f.state }
func (f *fakeAssistant) Instructions() string {
	return "# Assistant\nSearch chat/ before saying you forgot."
}

func (f *fakeAssistant) Set(_ context.Context, on bool, agent, about string) (model.Assistant, error) {
	if f.err != nil {
		return model.Assistant{}, f.err
	}
	f.set = append(f.set, onWord(on)+" "+agent+" "+about)
	f.state.On, f.state.Agent = on, agent
	if on && agent == "" {
		f.state.Problem = "The assistant keeps its history with git. Install the Command Line Tools first."
	}
	return f.state, nil
}

// fakeSchedules are Schedules that record what they are asked.
type fakeSchedules struct {
	list  []model.Schedule
	calls []string // "on file", "off file", "run file"
	err   error
}

func (f *fakeSchedules) List() ([]model.Schedule, error) { return f.list, f.err }

func (f *fakeSchedules) SetOn(_ context.Context, file string, on bool) error {
	f.calls = append(f.calls, onWord(on)+" "+file)
	return f.err
}

func (f *fakeSchedules) RunNow(_ context.Context, file string) error {
	f.calls = append(f.calls, "run "+file)
	return f.err
}

func onWord(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// Each of the assistant's calls reaches its service with what the client
// sent, and answers what the service says.
func TestAssistantCalls(t *testing.T) {
	a := &fakeAssistant{state: model.Assistant{ChatID: "c_8f2a", Home: "/data/assistant/home"}}
	sc := &fakeSchedules{list: []model.Schedule{{File: "dream.md", Name: "Dream", Dream: true, On: true}, {File: "morning-prep.md", Name: "Morning prep"}}}
	s := &server{Services{Assistant: a, Schedules: sc}}
	ctx := t.Context()

	got, err := s.GetAssistant(ctx, connect.NewRequest(&nushiv1.GetAssistantRequest{}))
	if err != nil || got.Msg.GetAssistant().GetChatId() != "c_8f2a" || got.Msg.GetAssistant().GetOn() || got.Msg.GetInstructions() == "" {
		t.Fatalf("GetAssistant: %v, %v", got, err)
	}
	set, err := s.SetAssistant(ctx, connect.NewRequest(&nushiv1.SetAssistantRequest{On: true, Agent: "claude", About: "Mika, product lead at Atlas."}))
	if err != nil || !set.Msg.GetAssistant().GetOn() || set.Msg.GetAssistant().GetAgent() != "claude" ||
		!slices.Equal(a.set, []string{"on claude Mika, product lead at Atlas."}) {
		t.Fatalf("SetAssistant: %v, %v, %q", set, err, a.set)
	}
	// A Turn on that fails for a reason the user fixes is an answer, not an
	// error.
	set, err = s.SetAssistant(ctx, connect.NewRequest(&nushiv1.SetAssistantRequest{On: true}))
	if err != nil || set.Msg.GetAssistant().GetProblem() == "" {
		t.Errorf("a Turn on with a problem: %v, %v", set, err)
	}

	list, err := s.ListSchedules(ctx, connect.NewRequest(&nushiv1.ListSchedulesRequest{}))
	if err != nil || len(list.Msg.GetSchedules()) != 2 || !list.Msg.GetSchedules()[0].GetDream() || list.Msg.GetSchedules()[1].GetFile() != "morning-prep.md" {
		t.Fatalf("ListSchedules: %v, %v", list, err)
	}
	if _, err := s.SetScheduleOn(ctx, connect.NewRequest(&nushiv1.SetScheduleOnRequest{File: "morning-prep.md", On: true})); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RunScheduleNow(ctx, connect.NewRequest(&nushiv1.RunScheduleNowRequest{File: "dream.md"})); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sc.calls, []string{"on morning-prep.md", "run dream.md"}) {
		t.Errorf("the schedules were asked %q", sc.calls)
	}
}

// A schedule named by a path, or by nothing, is refused before the
// schedules are asked; a service's error refuses the call.
func TestScheduleCallsRefuse(t *testing.T) {
	sc := &fakeSchedules{}
	s := &server{Services{Schedules: sc}}
	ctx := t.Context()
	for _, file := range []string{"", ".", "..", "../settings.json", "sub/x.md", "/etc/passwd"} {
		if _, err := s.SetScheduleOn(ctx, connect.NewRequest(&nushiv1.SetScheduleOnRequest{File: file, On: true})); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("SetScheduleOn %q: %v", file, err)
		}
		if _, err := s.RunScheduleNow(ctx, connect.NewRequest(&nushiv1.RunScheduleNowRequest{File: file})); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("RunScheduleNow %q: %v", file, err)
		}
	}
	if len(sc.calls) != 0 {
		t.Errorf("the schedules were asked %q", sc.calls)
	}
	sc.err = errors.New("the assistant is off")
	if _, err := s.RunScheduleNow(ctx, connect.NewRequest(&nushiv1.RunScheduleNowRequest{File: "dream.md"})); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("RunScheduleNow refused: %v", err)
	}
	if _, err := s.ListSchedules(ctx, connect.NewRequest(&nushiv1.ListSchedulesRequest{})); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("ListSchedules refused: %v", err)
	}
	a := &fakeAssistant{err: errors.New("the data folder can't be written")}
	s = &server{Services{Assistant: a}}
	if _, err := s.SetAssistant(ctx, connect.NewRequest(&nushiv1.SetAssistantRequest{On: true, Agent: "claude"})); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("SetAssistant refused: %v", err)
	}
}

// A daemon that serves no assistant answers each of its calls
// Unimplemented, as an older one would, so the app can tell.
func TestAssistantCallsWithoutServices(t *testing.T) {
	s := &server{Services{}}
	ctx := t.Context()
	errs := map[string]error{}
	_, errs["GetAssistant"] = s.GetAssistant(ctx, connect.NewRequest(&nushiv1.GetAssistantRequest{}))
	_, errs["SetAssistant"] = s.SetAssistant(ctx, connect.NewRequest(&nushiv1.SetAssistantRequest{On: true}))
	_, errs["ListSchedules"] = s.ListSchedules(ctx, connect.NewRequest(&nushiv1.ListSchedulesRequest{}))
	_, errs["SetScheduleOn"] = s.SetScheduleOn(ctx, connect.NewRequest(&nushiv1.SetScheduleOnRequest{File: "dream.md"}))
	_, errs["RunScheduleNow"] = s.RunScheduleNow(ctx, connect.NewRequest(&nushiv1.RunScheduleNowRequest{File: "dream.md"}))
	for name, err := range errs {
		if connect.CodeOf(err) != connect.CodeUnimplemented {
			t.Errorf("%s: %v, want Unimplemented", name, err)
		}
	}
}

// A paired device reads the assistant, so the phone knows whether to
// show its chat, and is refused every other assistant call before its
// service is asked.
func TestAssistantFromADevice(t *testing.T) {
	a := &fakeAssistant{state: model.Assistant{On: true, ChatID: "c_8f2a", Agent: "claude"}}
	sc := &fakeSchedules{}
	c := asDevice(t, ForDevices(Services{Assistant: a, Schedules: sc}), "d1")
	ctx := t.Context()
	got, err := c.GetAssistant(ctx, connect.NewRequest(&nushiv1.GetAssistantRequest{}))
	if err != nil || !got.Msg.GetAssistant().GetOn() || got.Msg.GetAssistant().GetChatId() != "c_8f2a" {
		t.Fatalf("GetAssistant: %v, %v", got, err)
	}
	errs := map[string]error{}
	_, errs["SetAssistant"] = c.SetAssistant(ctx, connect.NewRequest(&nushiv1.SetAssistantRequest{}))
	_, errs["ListSchedules"] = c.ListSchedules(ctx, connect.NewRequest(&nushiv1.ListSchedulesRequest{}))
	_, errs["SetScheduleOn"] = c.SetScheduleOn(ctx, connect.NewRequest(&nushiv1.SetScheduleOnRequest{File: "dream.md", On: true}))
	_, errs["RunScheduleNow"] = c.RunScheduleNow(ctx, connect.NewRequest(&nushiv1.RunScheduleNowRequest{File: "dream.md"}))
	for name, err := range errs {
		if connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s from a device: %v, want PermissionDenied", name, err)
		}
	}
	if len(a.set) != 0 || len(sc.calls) != 0 {
		t.Errorf("a device's calls reached the services: %q, %q", a.set, sc.calls)
	}
}
