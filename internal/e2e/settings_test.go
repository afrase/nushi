package e2e

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// A SetSettings with one field refused changes nothing: every field is
// checked before any is written, and the rest go in one write.
func TestSetSettingsRefusedWritesNothing(t *testing.T) {
	ctx := context.Background()
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	get := func() *nushiv1.Settings {
		t.Helper()
		return must(a.c.GetSettings(ctx, connect.NewRequest(&nushiv1.GetSettingsRequest{}))).Settings
	}
	off, days := false, int32(-1)
	_, err := a.c.SetSettings(ctx, connect.NewRequest(&nushiv1.SetSettingsRequest{Settings: &nushiv1.Settings{SleepAfterMinutes: 15, KeepTranscripts: &off, TranscriptDays: &days}}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("a negative transcript_days: %v", err)
	}
	if got := get(); got.SleepAfterMinutes != 30 || !got.GetKeepTranscripts() || got.GetTranscriptDays() != 0 {
		t.Errorf("refused, yet written: %v", got)
	}
	days = 7
	must(a.c.SetSettings(ctx, connect.NewRequest(&nushiv1.SetSettingsRequest{Settings: &nushiv1.Settings{SleepAfterMinutes: 15, KeepTranscripts: &off, TranscriptDays: &days}})))
	if got := get(); got.SleepAfterMinutes != 15 || got.GetKeepTranscripts() || got.GetTranscriptDays() != 7 {
		t.Errorf("written: %v", got)
	}
}

// The daemon's settings live in User/settings.json: an older app's
// SetSettings writes there (a default as no key) and in the old
// settings.json's copy, and a hand edit applies at the next look.
func TestSettingsFile(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	d := startDaemon(t, dir, &acptest.History{})
	a := open(t, d)
	off := false
	must(a.c.SetSettings(ctx, connect.NewRequest(&nushiv1.SetSettingsRequest{Settings: &nushiv1.Settings{SleepAfterMinutes: 60, KeepTranscripts: &off}})))
	file := filepath.Join(dir, "User", "settings.json")
	if b, _ := os.ReadFile(file); string(b) != "{\n  \"chats.sleepAfterMinutes\": 60,\n  \"history.keepTranscripts\": false\n}\n" {
		t.Errorf("settings.json: %q", b)
	}
	var old struct {
		Sleep int   `json:"sleepAfterMinutes"`
		Keep  *bool `json:"keepTranscripts"`
	}
	b, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	if json.Unmarshal(b, &old) != nil || old.Sleep != 60 || old.Keep == nil || *old.Keep {
		t.Errorf("the old copy: %s", b)
	}
	testcheck.Write(t, file, "{\n  // by hand\n  \"chats.sleepAfterMinutes\": 15,\n  \"logs.debugLines\": true\n}\n")
	d.settings.Look()
	got := must(a.c.GetSettings(ctx, connect.NewRequest(&nushiv1.GetSettingsRequest{}))).Settings
	if got.SleepAfterMinutes != 15 || !got.DebugLog || !got.GetKeepTranscripts() {
		t.Errorf("after a hand edit: %v", got)
	}
}
