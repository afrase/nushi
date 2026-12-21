package api

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// Assistant is the assistant (internal/features/assistant, ADR 0168): its
// state, Nushi's own instructions for it, and turning it on or off.
type Assistant interface {
	State() model.Assistant
	// Instructions is Nushi's part of the home's AGENTS.md, as Settings
	// shows it read only.
	Instructions() string
	// Set turns the assistant on, on agent and with about for a home made
	// now, or off. A Turn on that fails for a reason the user can fix
	// (git missing) answers the assistant with its Problem; err is for
	// what the call itself can't do.
	Set(ctx context.Context, on bool, agent, about string) (model.Assistant, error)
}

// Schedules are the assistant's schedules (internal/features/schedule):
// the files of its home's schedules/ folder, and their runs.
type Schedules interface {
	List() ([]model.Schedule, error)
	// SetOn writes the on line of file, a name in schedules/.
	SetOn(ctx context.Context, file string, on bool) error
	// RunNow runs file now, whatever its slots; dream.md's run is Dream
	// now.
	RunNow(ctx context.Context, file string) error
}

// AssistantSettings are the assistant's settings beside on and off
// (internal/features/assistant): its agent, its offers and the dream's
// built-in steps.
type AssistantSettings interface {
	// SetAgent switches the assistant's chat to agent: the switch is a
	// roll, refused while something is in the chat.
	SetAgent(ctx context.Context, agent string) (model.Assistant, error)
	// SetOffers writes the home's options.json with offers on or off,
	// which also writes a broken one again.
	SetOffers(ctx context.Context, on bool) (model.Assistant, error)
	// DreamSteps is the dream's text with the user's rules left out, as
	// the dream's sheet shows it read only.
	DreamSteps() string
}

// Dreams are the assistant's dream runs (internal/features/assistant):
// listed for the Memory page, undone one at a time, and what a run
// changed in dream.md or chat/ brought back.
type Dreams interface {
	Dreams(ctx context.Context) (model.Dreams, error)
	// Undo steps back run, which must be the one Dreams names Next.
	Undo(ctx context.Context, run string) (model.Dream, error)
	// Restore brings back what as it was before run (dream.md needs no
	// run: its newest version that reads).
	Restore(ctx context.Context, what model.RestoreWhat, run string) error
}

// AssistantNotes are the documents the assistant wrote for the user in
// its home's notes/ (internal/features/assistant), for Today's Notes.
type AssistantNotes interface {
	// Notes are the newest limit of them (0: the most it answers), newest
	// change first, and how many there are.
	Notes(limit int) (model.Notes, error)
}

// ScheduleSheet is a schedule's sheet in the app (internal/features/
// schedule): saving its edits, deleting it, and stopping its run.
type ScheduleSheet interface {
	// Save writes e to its file, or with checkOnly answers the schedule
	// as e would read, writing nothing.
	Save(ctx context.Context, e model.ScheduleEdit, checkOnly bool) (model.Schedule, error)
	Delete(ctx context.Context, file string) error
	// Stop stops file's running run.
	Stop(ctx context.Context, file string) error
}

// errNoAssistant answers the assistant's calls on a daemon that doesn't
// serve it.
var errNoAssistant = connect.NewError(connect.CodeUnimplemented, errors.New("this Nushi has no assistant"))

// GetAssistant is the assistant as it stands, and Nushi's instructions
// for it.
func (s *server) GetAssistant(context.Context, *connect.Request[nushiv1.GetAssistantRequest]) (*connect.Response[nushiv1.GetAssistantResponse], error) {
	if s.Assistant == nil {
		return nil, errNoAssistant
	}
	out := &nushiv1.GetAssistantResponse{Assistant: assistantProto(s.Assistant.State()), Instructions: s.Assistant.Instructions()}
	if s.AssistantSettings != nil {
		out.DreamSteps = s.AssistantSettings.DreamSteps()
	}
	return connect.NewResponse(out), nil
}

// SetAssistant turns the assistant on or off.
func (s *server) SetAssistant(ctx context.Context, req *connect.Request[nushiv1.SetAssistantRequest]) (*connect.Response[nushiv1.SetAssistantResponse], error) {
	if s.Assistant == nil {
		return nil, errNoAssistant
	}
	a, err := s.Assistant.Set(ctx, req.Msg.GetOn(), req.Msg.GetAgent(), req.Msg.GetAbout())
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	return connect.NewResponse(&nushiv1.SetAssistantResponse{Assistant: assistantProto(a)}), nil
}

// ListSchedules lists the assistant's schedules.
func (s *server) ListSchedules(context.Context, *connect.Request[nushiv1.ListSchedulesRequest]) (*connect.Response[nushiv1.ListSchedulesResponse], error) {
	if s.Schedules == nil {
		return nil, errNoAssistant
	}
	list, err := s.Schedules.List()
	if err != nil {
		return nil, refused(err)
	}
	out := make([]*nushiv1.Schedule, 0, len(list))
	for i := range list {
		out = append(out, scheduleProto(&list[i]))
	}
	return connect.NewResponse(&nushiv1.ListSchedulesResponse{Schedules: out}), nil
}

// SetScheduleOn turns a schedule on or off.
func (s *server) SetScheduleOn(ctx context.Context, req *connect.Request[nushiv1.SetScheduleOnRequest]) (*connect.Response[nushiv1.SetScheduleOnResponse], error) {
	if s.Schedules == nil {
		return nil, errNoAssistant
	}
	file := req.Msg.GetFile()
	if err := scheduleFile(file); err != nil {
		return nil, err
	}
	return done[nushiv1.SetScheduleOnResponse](s.Schedules.SetOn(ctx, file, req.Msg.GetOn()), func(err error) error { return waitErr(ctx, err) })
}

// RunScheduleNow runs a schedule now.
func (s *server) RunScheduleNow(ctx context.Context, req *connect.Request[nushiv1.RunScheduleNowRequest]) (*connect.Response[nushiv1.RunScheduleNowResponse], error) {
	if s.Schedules == nil {
		return nil, errNoAssistant
	}
	file := req.Msg.GetFile()
	if err := scheduleFile(file); err != nil {
		return nil, err
	}
	return done[nushiv1.RunScheduleNowResponse](s.Schedules.RunNow(ctx, file), func(err error) error { return waitErr(ctx, err) })
}

// scheduleFile refuses a schedule's name that isn't a plain file name in
// schedules/: empty, or a path.
func scheduleFile(file string) error {
	if file == "" || file != filepath.Base(file) || file == "." || file == ".." {
		return invalid(errors.New("no such schedule"))
	}
	return nil
}

// SetAssistantAgent switches the assistant's agent.
func (s *server) SetAssistantAgent(ctx context.Context, req *connect.Request[nushiv1.SetAssistantAgentRequest]) (*connect.Response[nushiv1.SetAssistantAgentResponse], error) {
	if s.AssistantSettings == nil {
		return nil, errNoAssistant
	}
	agent := req.Msg.GetAgent()
	if agent == "" {
		return nil, invalid(errors.New("no agent was picked"))
	}
	a, err := s.AssistantSettings.SetAgent(ctx, agent)
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	return connect.NewResponse(&nushiv1.SetAssistantAgentResponse{Assistant: assistantProto(a)}), nil
}

// SetAssistantOffers turns the assistant's offers on or off.
func (s *server) SetAssistantOffers(ctx context.Context, req *connect.Request[nushiv1.SetAssistantOffersRequest]) (*connect.Response[nushiv1.SetAssistantOffersResponse], error) {
	if s.AssistantSettings == nil {
		return nil, errNoAssistant
	}
	a, err := s.AssistantSettings.SetOffers(ctx, req.Msg.GetOn())
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	return connect.NewResponse(&nushiv1.SetAssistantOffersResponse{Assistant: assistantProto(a)}), nil
}

// ListDreams lists the dream runs, newest first.
func (s *server) ListDreams(ctx context.Context, _ *connect.Request[nushiv1.ListDreamsRequest]) (*connect.Response[nushiv1.ListDreamsResponse], error) {
	if s.Dreams == nil {
		return nil, errNoAssistant
	}
	d, err := s.Dreams.Dreams(ctx)
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	out := make([]*nushiv1.Dream, 0, len(d.List))
	for i := range d.List {
		out = append(out, dreamProto(&d.List[i]))
	}
	return connect.NewResponse(&nushiv1.ListDreamsResponse{Dreams: out, Next: d.Next}), nil
}

// UndoDream steps back a dream run.
func (s *server) UndoDream(ctx context.Context, req *connect.Request[nushiv1.UndoDreamRequest]) (*connect.Response[nushiv1.UndoDreamResponse], error) {
	if s.Dreams == nil {
		return nil, errNoAssistant
	}
	run := req.Msg.GetRun()
	if run == "" {
		return nil, invalid(errors.New("no consolidation was named"))
	}
	d, err := s.Dreams.Undo(ctx, run)
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	return connect.NewResponse(&nushiv1.UndoDreamResponse{Dream: dreamProto(&d)}), nil
}

// RestoreAssistantFile brings back dream.md, or chat/ as it was before a
// dream run.
func (s *server) RestoreAssistantFile(ctx context.Context, req *connect.Request[nushiv1.RestoreAssistantFileRequest]) (*connect.Response[nushiv1.RestoreAssistantFileResponse], error) {
	if s.Dreams == nil {
		return nil, errNoAssistant
	}
	what, run := model.RestoreWhat(req.Msg.GetWhat()), req.Msg.GetRun()
	switch {
	case what != model.RestoreDream && what != model.RestoreChat:
		return nil, invalid(fmt.Errorf("can't restore %q", what))
	case what == model.RestoreChat && run == "":
		return nil, invalid(errors.New("no consolidation was named"))
	}
	return done[nushiv1.RestoreAssistantFileResponse](s.Dreams.Restore(ctx, what, run), func(err error) error { return waitErr(ctx, err) })
}

// SaveSchedule saves a schedule from its sheet, or reads its when only.
func (s *server) SaveSchedule(ctx context.Context, req *connect.Request[nushiv1.SaveScheduleRequest]) (*connect.Response[nushiv1.SaveScheduleResponse], error) {
	if s.ScheduleSheet == nil {
		return nil, errNoAssistant
	}
	m := req.Msg
	if err := scheduleFile(m.GetFile()); err != nil {
		return nil, err
	}
	e := model.ScheduleEdit{File: m.GetFile(), Name: m.GetName(), When: m.GetWhen(), Task: m.GetTask(), On: m.GetOn(), Late: m.GetLate()}
	if m.OnceADay != nil { // unset from an app before API 178: the file's line stays
		once := m.GetOnceADay()
		e.OnceADay = &once
	}
	sc, err := s.ScheduleSheet.Save(ctx, e, m.GetCheckOnly())
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	return connect.NewResponse(&nushiv1.SaveScheduleResponse{Schedule: scheduleProto(&sc)}), nil
}

// DeleteSchedule deletes a prompt schedule's file.
func (s *server) DeleteSchedule(ctx context.Context, req *connect.Request[nushiv1.DeleteScheduleRequest]) (*connect.Response[nushiv1.DeleteScheduleResponse], error) {
	if s.ScheduleSheet == nil {
		return nil, errNoAssistant
	}
	file := req.Msg.GetFile()
	if err := scheduleFile(file); err != nil {
		return nil, err
	}
	return done[nushiv1.DeleteScheduleResponse](s.ScheduleSheet.Delete(ctx, file), func(err error) error { return waitErr(ctx, err) })
}

// StopScheduleRun stops a schedule's running run.
func (s *server) StopScheduleRun(ctx context.Context, req *connect.Request[nushiv1.StopScheduleRunRequest]) (*connect.Response[nushiv1.StopScheduleRunResponse], error) {
	if s.ScheduleSheet == nil {
		return nil, errNoAssistant
	}
	file := req.Msg.GetFile()
	if err := scheduleFile(file); err != nil {
		return nil, err
	}
	return done[nushiv1.StopScheduleRunResponse](s.ScheduleSheet.Stop(ctx, file), func(err error) error { return waitErr(ctx, err) })
}

// ListAssistantNotes lists the assistant's notes, newest change first.
func (s *server) ListAssistantNotes(ctx context.Context, req *connect.Request[nushiv1.ListAssistantNotesRequest]) (*connect.Response[nushiv1.ListAssistantNotesResponse], error) {
	if s.AssistantNotes == nil {
		return nil, errNoAssistant
	}
	n, err := s.AssistantNotes.Notes(int(req.Msg.GetLimit()))
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	out := make([]*nushiv1.AssistantNote, 0, len(n.List))
	for _, x := range n.List {
		out = append(out, &nushiv1.AssistantNote{Path: x.Path, Title: x.Title, Changed: unixMs(x.Changed)})
	}
	return connect.NewResponse(&nushiv1.ListAssistantNotesResponse{Notes: out, Total: int32(n.Total)}), nil
}
