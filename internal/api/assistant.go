package api

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// errNoAssistant answers the assistant's calls on a daemon that doesn't
// serve it.
var errNoAssistant = connect.NewError(connect.CodeUnimplemented, errors.New("this Nushi has no assistant"))

// GetAssistant is the assistant as it stands (ADR 0168).
func (s *server) GetAssistant(context.Context, *connect.Request[nushiv1.GetAssistantRequest]) (*connect.Response[nushiv1.GetAssistantResponse], error) {
	return nil, errNoAssistant
}

// SetAssistant turns the assistant on or off.
func (s *server) SetAssistant(context.Context, *connect.Request[nushiv1.SetAssistantRequest]) (*connect.Response[nushiv1.SetAssistantResponse], error) {
	return nil, errNoAssistant
}

// ListSchedules lists the assistant's schedules.
func (s *server) ListSchedules(context.Context, *connect.Request[nushiv1.ListSchedulesRequest]) (*connect.Response[nushiv1.ListSchedulesResponse], error) {
	return nil, errNoAssistant
}

// SetScheduleOn turns a schedule on or off.
func (s *server) SetScheduleOn(context.Context, *connect.Request[nushiv1.SetScheduleOnRequest]) (*connect.Response[nushiv1.SetScheduleOnResponse], error) {
	return nil, errNoAssistant
}

// RunScheduleNow runs a schedule now.
func (s *server) RunScheduleNow(context.Context, *connect.Request[nushiv1.RunScheduleNowRequest]) (*connect.Response[nushiv1.RunScheduleNowResponse], error) {
	return nil, errNoAssistant
}
