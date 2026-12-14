package chats

import (
	"errors"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// The assistant's chat moves to its home's new place as a roll: refused
// while its agent runs; once asleep, the session joins Earlier with the
// old folder, no session is left, a kept side chat goes, and the next
// prompt opens a fresh session in the new folder. A second Rehome to the
// same place changes nothing.
func TestRehomeMovesTheAssistantsChatAsARoll(t *testing.T) {
	r := newSwitchRig(t)
	moved := t.TempDir()
	if err := r.svc.Rehome(r.c.id, moved); !errors.Is(err, ErrRehomeRunning) {
		t.Fatalf("while its agent runs: %v", err)
	}
	testcheck.NoErr(t, r.svc.Sleep(r.c.id))
	r.c.mu.Lock()
	r.c.saveLocked(func(rec *model.ChatRecord) { rec.Side = &model.KeptSide{} })
	r.c.mu.Unlock()
	testcheck.NoErr(t, r.svc.Rehome(r.c.id, moved))
	rec := record(t, r.svc, r.c.id)
	if rec.Folder != moved || rec.SessionID != "" || rec.Side != nil || rec.Took != nil {
		t.Errorf("record after the move: %+v", rec)
	}
	want := []model.AgentSession{{ID: "s1", Folder: r.home, Agent: "claude"}}
	if !slices.Equal(rec.Earlier, want) {
		t.Errorf("earlier = %+v, want %+v", rec.Earlier, want)
	}
	testcheck.NoErr(t, r.svc.Rehome(r.c.id, moved+"/"))
	if again := record(t, r.svc, r.c.id); !slices.Equal(again.Earlier, want) {
		t.Errorf("a second move to the same place: %+v", again.Earlier)
	}
	testcheck.NoErr(t, r.svc.Prompt(t.Context(), r.c.id, model.Message{Text: "Still there?"}, SendIdle))
	idle(t, r.svc.opened(r.c.id))
	r.claude.mu.Lock()
	newIn := slices.Clone(r.claude.newIn)
	r.claude.mu.Unlock()
	if len(newIn) != 2 || newIn[1] != moved {
		t.Errorf("sessions made in %q", newIn)
	}
}

// A chat that isn't the assistant's never moves this way.
func TestRehomeRefusesAnotherChat(t *testing.T) {
	r := newSwitchRig(t)
	id, err := r.svc.StartOn(t.Context(), "claude", t.TempDir(), StartOptions{})
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, r.svc.Sleep(id))
	if err := r.svc.Rehome(id, t.TempDir()); err == nil {
		t.Error("another chat moved")
	}
}
