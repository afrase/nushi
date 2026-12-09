package api

import (
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/usersettings"
)

// A settings file with a string saved in another encoding is sent as it
// was read: the value refused, every string of the message valid UTF-8,
// so it marshals without the mending interceptor's help.
func TestSettingsFileNotUTF8(t *testing.T) {
	text := usersettings.Parse([]byte("{\"fonts.code\": \"\xc3\", \"vim.enable\": true}"))
	f := settingsFile(usersettings.State{Path: "/data/User/settings.json", Text: text, Values: text.Values, Read: true, Version: 1})
	if _, err := proto.Marshal(&nushiv1.WatchSettingsResponse{File: f}); err != nil {
		t.Fatal(err)
	}
	if _, there := f.GetValues()["fonts.code"]; there || len(f.GetProblems()) != 1 {
		t.Errorf("sent %+v", f)
	}
}

// fileEdits is a SettingsFile that records the changes it is given.
type fileEdits struct{ got []usersettings.Change }

func (f *fileEdits) State() (usersettings.State, <-chan struct{}) {
	return usersettings.State{}, make(chan struct{})
}

func (f *fileEdits) Edit(c []usersettings.Change) (usersettings.State, error) {
	f.got = append(f.got, c...)
	return usersettings.State{}, nil
}

// A row's value the list refuses fails the call; a move's (if_missing)
// goes on to the edit, which leaves it out, so the rest of the move is
// made.
func TestEditSettingsLetsAMoveThrough(t *testing.T) {
	file := &fileEdits{}
	s := &server{Services{SettingsFile: file}}
	long := `"` + strings.Repeat("x", 101) + `"`
	_, err := s.EditSettings(t.Context(), connect.NewRequest(&nushiv1.EditSettingsRequest{Edits: []*nushiv1.SettingsEdit{
		{Key: "fonts.code", Value: long},
	}}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument || len(file.got) != 0 {
		t.Fatalf("a row's: %v, %d edits", err, len(file.got))
	}
	_, err = s.EditSettings(t.Context(), connect.NewRequest(&nushiv1.EditSettingsRequest{Edits: []*nushiv1.SettingsEdit{
		{Key: "fonts.code", Value: long, IfMissing: true},
		{Key: "vim.enable", Value: "true", IfMissing: true},
	}}))
	if err != nil || len(file.got) != 2 {
		t.Fatalf("a move's: %v, %+v", err, file.got)
	}
}
