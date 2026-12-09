package e2e

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// The Mac's app watches the settings file and edits it: the watch sends
// the file, then again after each change, an edit or a hand edit; a
// broken file refuses an edit by its line and keeps the last good
// values; a setting not in the list, or a value it can't take, is
// refused before anything is written.
func TestWatchAndEditSettings(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	d := startDaemon(t, dir, &acptest.History{})
	mac := open(t, d)
	stream, err := mac.c.WatchSettings(ctx, connect.NewRequest(&nushiv1.WatchSettingsRequest{}))
	testcheck.NoErr(t, err)
	defer func() { _ = stream.Close() }()
	next := func() *nushiv1.SettingsFile {
		t.Helper()
		if !stream.Receive() {
			t.Fatal(stream.Err())
		}
		return stream.Msg().GetFile()
	}
	file := filepath.Join(dir, "User", "settings.json")
	if f := next(); !f.Missing || !f.Read || len(f.Values) != 0 || f.Path != file {
		t.Fatalf("first: %v", f)
	}
	edit := func(edits ...*nushiv1.SettingsEdit) (*nushiv1.SettingsFile, error) {
		r, err := mac.c.EditSettings(ctx, connect.NewRequest(&nushiv1.EditSettingsRequest{Edits: edits}))
		if err != nil {
			return nil, err
		}
		return r.Msg.GetFile(), nil
	}
	got, err := edit(&nushiv1.SettingsEdit{Key: "terminal.fontSize", Value: "14"}, &nushiv1.SettingsEdit{Key: "vim.enable", Value: "false"})
	testcheck.NoErr(t, err)
	if got.Values["terminal.fontSize"] != "14" || len(got.Values) != 1 {
		t.Errorf("edited: %v", got)
	}
	if f := next(); f.Values["terminal.fontSize"] != "14" || f.Version != got.Version {
		t.Errorf("watched after the edit: %v", f)
	}
	for _, bad := range []*nushiv1.SettingsEdit{{Key: "chats.fooBar", Value: "1"}, {Key: "terminal.fontSize", Value: "40"}, {Key: "vim.enable", Value: "{"}} {
		if _, err := edit(bad); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%v: %v", bad, err)
		}
	}
	testcheck.Write(t, file, "{\n  \"terminal.fontSize\": 15\n  \"vim.enable\": true\n}\n")
	d.settings.Look()
	d.settings.Look() // newly broken: made known once read the same twice
	if f := next(); !f.Broken || f.Values["terminal.fontSize"] != "14" || len(f.Problems) != 1 || f.Problems[0].Line != 3 {
		t.Errorf("broken: %v", f)
	}
	_, err = edit(&nushiv1.SettingsEdit{Key: "vim.enable", Value: "true"})
	var cerr *connect.Error
	if !errors.As(err, &cerr) || cerr.Code() != connect.CodeFailedPrecondition || cerr.Message() != "settings.json has an error on line 3, so it wasn't changed" {
		t.Errorf("an edit of a broken file: %v", err)
	}
	if b, _ := os.ReadFile(file); string(b) != "{\n  \"terminal.fontSize\": 15\n  \"vim.enable\": true\n}\n" {
		t.Errorf("written over: %q", b)
	}
}

// A paired device can neither watch nor edit the settings file: it is
// this computer's alone.
func TestAPhoneGetsNoSettingsFile(t *testing.T) {
	ctx := t.Context()
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	phone := openAt(t, d.devices)
	stream, err := phone.c.WatchSettings(ctx, connect.NewRequest(&nushiv1.WatchSettingsRequest{}))
	if err == nil {
		if stream.Receive() {
			t.Error("a phone watched the settings file")
		}
		err = stream.Err()
		_ = stream.Close()
	}
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("watch: %v", err)
	}
	_, err = phone.c.EditSettings(ctx, connect.NewRequest(&nushiv1.EditSettingsRequest{Edits: []*nushiv1.SettingsEdit{{Key: "vim.enable", Value: "true"}}}))
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("edit: %v", err)
	}
}
