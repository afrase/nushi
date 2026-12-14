package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// The assistant's home moves to ~/.nushi/assistant (ADR 0168's amendment
// of 2026-12-14) on the daemon that ships: a beta 2 data folder, its home
// in the data folder, is started with a user's home folder; the home is
// there whole, the old place leads to it, the chat moved with its session
// in Earlier and one line saying so, and the next prompt opens a fresh
// session at the new place. A daemon given no user's home makes nothing
// outside its data folder.
func TestTheAssistantsHomeMovesToNushisFolder(t *testing.T) {
	dataDir, user := t.TempDir(), t.TempDir()
	d := startDaemon(t, dataDir, &acptest.History{})
	as := turnOnIn(t, d, "fake")
	old := as.home
	if old != filepath.Join(dataDir, "assistant", "home") {
		t.Fatalf("the home before: %q", old)
	}
	as.a.say(as.chat, "the hives need a check")
	as.inDays("the hives need a check")
	before := as.session()
	if entries, _ := os.ReadDir(user); len(entries) != 0 {
		t.Fatalf("a daemon with no user's home made %d entries there", len(entries))
	}

	useUserHome(dataDir, user)
	as.a = d.reopen(t)
	n := filepath.Join(user, ".nushi", "assistant")
	as.home = n
	got := must(as.a.c.GetAssistant(t.Context(), connect.NewRequest(&nushiv1.GetAssistantRequest{}))).Assistant
	if got.GetHome() != n || !got.GetOn() || got.GetProblem() != "" {
		t.Fatalf("after the move: %v", got)
	}
	as.inDays("the hives need a check")
	if target, err := os.Readlink(old); err != nil || target != n {
		t.Errorf("the old place: %q %v", target, err)
	}
	rec := as.record()
	if rec.Folder != n || rec.SessionID != "" || len(rec.Earlier) != 1 || rec.Earlier[0].ID != before || rec.Earlier[0].Folder != old {
		t.Errorf("the record: %+v", rec)
	}
	lines := 0
	for _, it := range as.a.get(as.chat).Items {
		if it.GetKind() == nushiv1.ItemKind_ITEM_KIND_NOTICE && strings.Contains(it.GetText(), "home folder moved to ~/.nushi/assistant") {
			lines++
		}
	}
	if lines != 1 {
		t.Errorf("%d lines about the move", lines)
	}

	as.a.say(as.chat, "and the bees?")
	if after := as.session(); after == "" || after == before || !d.history.In(n, after) {
		t.Errorf("the session after the move: %q, in %s: %v", after, n, d.history.In(n, after))
	}
	as.inDays("and the bees?")
}
