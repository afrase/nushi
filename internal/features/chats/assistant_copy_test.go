package chats

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/transcripts"
)

// The assistant's chat keeps its copy with Keep transcripts off, and a
// clear, by hand or by age, skips it; another chat's goes as before.
func TestTheAssistantsCopyIsAlwaysKept(t *testing.T) {
	store, err := transcripts.Open(filepath.Join(t.TempDir(), "transcripts"))
	testcheck.NoErr(t, err)
	off := func() bool { return false }
	svc, _, a := newAssistant(t, Options{Copies: store, CopiesOn: off})
	other := startChat(t, svc, t.TempDir())
	for _, c := range []*chat{a, other} {
		testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
		idle(t, c)
	}
	if got := copied(t, store, a.id); got != "user:hello" {
		t.Errorf("the assistant's copy with Keep transcripts off: %q", got)
	}
	if store.Has(other.id) {
		t.Error("another chat wrote its copy with Keep transcripts off")
	}

	// With copies on again, the other chat writes one too; Clear all and
	// the clean-up by age leave the assistant's.
	svc2, _, a2 := newAssistant(t, Options{Copies: store})
	other2 := startChat(t, svc2, t.TempDir())
	for _, c := range []*chat{a2, other2} {
		testcheck.NoErr(t, svc2.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
		idle(t, c)
	}
	svc2.ShowAssistant(true)
	n, _, err := svc2.ClearCopies(t.Context(), []string{a2.id, other2.id})
	testcheck.NoErr(t, err)
	if n != 1 || !store.Has(a2.id) || store.Has(other2.id) {
		t.Errorf("cleared %d: the assistant's there %v, the other's %v", n, store.Has(a2.id), store.Has(other2.id))
	}
	svc2.clearOlder(-time.Hour) // every copy is older than that
	if !store.Has(a2.id) {
		t.Error("the clean-up by age took the assistant's copy")
	}
}
