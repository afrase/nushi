package api

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/usersettings"
)

// Settings are the daemon's own settings, in the settings file
// (internal/usersettings; ADR 0166): the debug log and transcripts'
// copies. A change is one edit, so a request is applied whole or not at
// all; what a changed value calls for (the log's level, the update
// checks) follows the file's change, however it was made.
type Settings interface {
	DebugLog() bool
	KeepTranscripts() bool
	TranscriptDays() int
	AgentsMessageChats() bool
	ChangeSettings(model.SettingsChange) error
}

func (s *server) GetSettings(context.Context, *connect.Request[nushiv1.GetSettingsRequest]) (*connect.Response[nushiv1.GetSettingsResponse], error) {
	set := &nushiv1.Settings{SleepAfterMinutes: int32(s.Chats.SleepAfter() / time.Minute)}
	set.DebugLog = s.Settings.DebugLog()
	keep, days, chats := s.Settings.KeepTranscripts(), int32(s.Settings.TranscriptDays()), s.Settings.AgentsMessageChats()
	set.KeepTranscripts, set.TranscriptDays, set.AgentsMessageChats = &keep, &days, &chats
	if s.Updates != nil {
		on := s.Updates.On()
		set.CheckUpdates = &on
	}
	return connect.NewResponse(&nushiv1.GetSettingsResponse{Settings: set}), nil
}

// SetSettings checks every field before anything is written, then makes
// the change in one edit of the settings file.
// sleep_after_minutes and debug_log are always set (proto's Settings); the
// others only when given.
func (s *server) SetSettings(_ context.Context, req *connect.Request[nushiv1.SetSettingsRequest]) (*connect.Response[nushiv1.SetSettingsResponse], error) {
	set := req.Msg.GetSettings()
	switch {
	case set.GetSleepAfterMinutes() < 0:
		return nil, invalid(errors.New("sleep_after_minutes can't be negative"))
	case set.TranscriptDays != nil && *set.TranscriptDays < 0:
		return nil, invalid(errors.New("transcript_days can't be negative"))
	}
	sleep, debug := time.Duration(set.GetSleepAfterMinutes())*time.Minute, set.GetDebugLog()
	change := model.SettingsChange{SleepAfter: &sleep, DebugLog: &debug, KeepTranscripts: set.KeepTranscripts, AgentsMessageChats: set.AgentsMessageChats}
	if set.TranscriptDays != nil {
		change.TranscriptDays = new(int(*set.TranscriptDays))
	}
	if s.Updates != nil {
		change.CheckUpdates = set.CheckUpdates
	}
	if err := s.Settings.ChangeSettings(change); err != nil {
		return nil, settingsRefused(err)
	}
	return connect.NewResponse(&nushiv1.SetSettingsResponse{}), nil
}

// settingsRefused is a change of the settings file refused: a broken or
// unreadable file is the user's to fix (FailedPrecondition, its words
// naming the line or why), anything else the daemon's trouble.
func settingsRefused(err error) error {
	if errors.As(err, new(usersettings.BrokenError)) || errors.As(err, new(usersettings.UnreadableError)) {
		return connect.NewError(connect.CodeFailedPrecondition, err)
	}
	return connect.NewError(connect.CodeInternal, err)
}
