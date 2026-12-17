package api

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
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

func (f *fileEdits) ReadText() (usersettings.Raw, error) {
	return usersettings.Raw{Missing: true}, nil
}

func (f *fileEdits) SaveText([]byte, string) (usersettings.State, error) {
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

// noOld is a daemon's old settings file of defaults, the move made.
type noOld struct{}

func (noOld) SleepAfter() time.Duration                 { return 30 * time.Minute }
func (noOld) DebugLog() bool                            { return false }
func (noOld) KeepTranscripts() bool                     { return true }
func (noOld) TranscriptDays() int                       { return 0 }
func (noOld) CheckUpdates() bool                        { return true }
func (noOld) AgentsMessageChats() bool                  { return true }
func (noOld) ChangeSettings(model.SettingsChange) error { return nil }
func (noOld) Moved() (bool, error)                      { return true, nil }
func (noOld) SetMoved() error                           { return nil }

// A save on a text the file no longer has is Aborted, one too large
// InvalidArgument, a file that can't be read FailedPrecondition, each
// with the words the app shows; a save that writes answers the file.
func TestSaveSettingsTextCodes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "User", "settings.json")
	file := usersettings.Open(path, noOld{})
	s := &server{Services{SettingsFile: file}}
	save := func(text, base string) (*nushiv1.SettingsFile, error) {
		r, err := s.SaveSettingsText(t.Context(), connect.NewRequest(&nushiv1.SaveSettingsTextRequest{Text: []byte(text), BaseSha256: base}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetFile(), nil
	}
	got, err := save("{\"vim.enable\": true}\n", "")
	if err != nil || got.GetValues()["vim.enable"] != "true" || got.GetMissing() {
		t.Fatalf("saved: %v, %v", got, err)
	}
	r, err := s.ReadSettingsText(t.Context(), connect.NewRequest(&nushiv1.ReadSettingsTextRequest{}))
	if err != nil || string(r.Msg.GetText()) != "{\"vim.enable\": true}\n" || r.Msg.GetSha256() != got.GetSha256() || r.Msg.GetPath() != path {
		t.Errorf("read: %v, %v", r, err)
	}
	if _, err := save("{}\n", ""); connect.CodeOf(err) != connect.CodeAborted {
		t.Errorf("changed since: %v", err)
	}
	if _, err := save(strings.Repeat(" ", 1<<20+1), got.GetSha256()); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("too large: %v", err)
	}
	testcheck.NoErr(t, os.Remove(path))
	testcheck.NoErr(t, os.Mkdir(path, 0o700))
	if _, err := save("{}\n", ""); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("a folder in its place: %v", err)
	}
	_, err = s.ReadSettingsText(t.Context(), connect.NewRequest(&nushiv1.ReadSettingsTextRequest{}))
	var cerr *connect.Error
	if !errors.As(err, &cerr) || cerr.Code() != connect.CodeFailedPrecondition || cerr.Message() != "it isn't a plain file" {
		t.Errorf("reading a folder: %v", err)
	}
}
