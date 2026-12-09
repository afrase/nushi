package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/usersettings"
)

// SettingsFile is the settings file, User/settings.json (ADR 0166): its
// state and the channel closed at its next change, and edits of it.
type SettingsFile interface {
	State() (usersettings.State, <-chan struct{})
	Edit([]usersettings.Change) (usersettings.State, error)
}

// maxSettingsEdits is how many keys one EditSettings changes at most:
// every setting of the list, and some.
const maxSettingsEdits = 200

// WatchSettings sends the file as last read, then again on each change,
// until the call ends; a burst of changes may come as its last.
func (s *server) WatchSettings(ctx context.Context, _ *connect.Request[nushiv1.WatchSettingsRequest], stream *connect.ServerStream[nushiv1.WatchSettingsResponse]) error {
	if s.SettingsFile == nil {
		return connect.NewError(connect.CodeUnimplemented, errors.New("no settings file"))
	}
	for {
		st, next := s.SettingsFile.State()
		if err := stream.Send(&nushiv1.WatchSettingsResponse{File: settingsFile(st)}); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-next:
		}
	}
}

// EditSettings checks every edit against the list of settings, then
// makes them in one edit of the file. A move's value the list refuses
// (if_missing) is left out rather than refusing the rest.
func (s *server) EditSettings(_ context.Context, req *connect.Request[nushiv1.EditSettingsRequest]) (*connect.Response[nushiv1.EditSettingsResponse], error) {
	if s.SettingsFile == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("no settings file"))
	}
	edits := req.Msg.GetEdits()
	if len(edits) > maxSettingsEdits {
		return nil, invalid(fmt.Errorf("%d edits, %d at most", len(edits), maxSettingsEdits))
	}
	changes := make([]usersettings.Change, 0, len(edits))
	for _, e := range edits {
		set, ok := usersettings.Lookup(e.GetKey())
		if !ok {
			return nil, invalid(fmt.Errorf("Nushi doesn't know %q", e.GetKey()))
		}
		c := usersettings.Change{ID: set.ID, IfMissing: e.GetIfMissing()}
		if e.GetValue() != "" {
			c.Value = json.RawMessage(e.GetValue())
			// A move's value out of bounds is left out by the edit itself.
			if why := set.Check(c.Value); why != "" && !c.IfMissing {
				return nil, invalid(errors.New(why))
			}
		}
		changes = append(changes, c)
	}
	st, err := s.SettingsFile.Edit(changes)
	if err != nil {
		return nil, settingsRefused(err)
	}
	return connect.NewResponse(&nushiv1.EditSettingsResponse{File: settingsFile(st)}), nil
}

// settingsFile is st as the API says it.
func settingsFile(st usersettings.State) *nushiv1.SettingsFile {
	f := &nushiv1.SettingsFile{Path: st.Path, Missing: st.Text.Missing, Broken: st.Text.Broken, Read: st.Read,
		Sha256: st.Text.Sum, Version: st.Version, Values: map[string]string{}}
	for _, id := range slices.Sorted(maps.Keys(st.Values)) {
		f.Values[id] = string(st.Values[id])
	}
	for _, p := range st.Text.Problems {
		f.Problems = append(f.Problems, &nushiv1.SettingsProblem{Line: int32(p.Line), Key: p.Key, Reason: p.Reason, Kind: p.Kind})
	}
	return f
}
