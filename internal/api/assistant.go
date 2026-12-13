package api

import (
	"context"
	"errors"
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

// errNoAssistant answers the assistant's calls on a daemon that doesn't
// serve it.
var errNoAssistant = connect.NewError(connect.CodeUnimplemented, errors.New("this Nushi has no assistant"))

// GetAssistant is the assistant as it stands, and Nushi's instructions
// for it.
func (s *server) GetAssistant(context.Context, *connect.Request[nushiv1.GetAssistantRequest]) (*connect.Response[nushiv1.GetAssistantResponse], error) {
	if s.Assistant == nil {
		return nil, errNoAssistant
	}
	return connect.NewResponse(&nushiv1.GetAssistantResponse{Assistant: assistantProto(s.Assistant.State()), Instructions: s.Assistant.Instructions()}), nil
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

// The assistant's beta 2 calls (API 171), each answering Unimplemented
// until its service is served.

// SetAssistantAgent switches the assistant's agent.
func (s *server) SetAssistantAgent(context.Context, *connect.Request[nushiv1.SetAssistantAgentRequest]) (*connect.Response[nushiv1.SetAssistantAgentResponse], error) {
	return nil, errNoAssistant
}

// SetAssistantOffers turns the assistant's offers on or off.
func (s *server) SetAssistantOffers(context.Context, *connect.Request[nushiv1.SetAssistantOffersRequest]) (*connect.Response[nushiv1.SetAssistantOffersResponse], error) {
	return nil, errNoAssistant
}

// ListDreams lists the dream runs.
func (s *server) ListDreams(context.Context, *connect.Request[nushiv1.ListDreamsRequest]) (*connect.Response[nushiv1.ListDreamsResponse], error) {
	return nil, errNoAssistant
}

// UndoDream steps back a dream run.
func (s *server) UndoDream(context.Context, *connect.Request[nushiv1.UndoDreamRequest]) (*connect.Response[nushiv1.UndoDreamResponse], error) {
	return nil, errNoAssistant
}

// RestoreAssistantFile brings back dream.md or chat/ as before a run.
func (s *server) RestoreAssistantFile(context.Context, *connect.Request[nushiv1.RestoreAssistantFileRequest]) (*connect.Response[nushiv1.RestoreAssistantFileResponse], error) {
	return nil, errNoAssistant
}

// SaveSchedule saves a schedule from its sheet.
func (s *server) SaveSchedule(context.Context, *connect.Request[nushiv1.SaveScheduleRequest]) (*connect.Response[nushiv1.SaveScheduleResponse], error) {
	return nil, errNoAssistant
}

// DeleteSchedule deletes a prompt schedule's file.
func (s *server) DeleteSchedule(context.Context, *connect.Request[nushiv1.DeleteScheduleRequest]) (*connect.Response[nushiv1.DeleteScheduleResponse], error) {
	return nil, errNoAssistant
}

// StopScheduleRun stops a schedule's running run.
func (s *server) StopScheduleRun(context.Context, *connect.Request[nushiv1.StopScheduleRunRequest]) (*connect.Response[nushiv1.StopScheduleRunResponse], error) {
	return nil, errNoAssistant
}
