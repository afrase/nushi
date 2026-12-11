//go:build unix

package freehand

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"
	"golang.org/x/sys/unix"

	"github.com/afrase/nushi/internal/freehand/freehandtest"
	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/testcheck"
)

// holdTurn holds session sid's lock as a Freehand process running a turn
// in it does (an exclusive flock on .state/session.lock), until the
// returned func lets it go.
func holdTurn(t *testing.T, home, sid string) (letGo func()) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(home, "sessions", sid, ".state", "session.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, unix.Flock(int(f.Fd()), unix.LOCK_EX))
	letGo = func() { _ = f.Close() }
	t.Cleanup(letGo)
	return letGo
}

// A turn of the session in another Freehand process (the chat's own
// agent, which a Fork chat's new bridge doesn't run, or a terminal's)
// isn't copied: its files may be half way through it. The fork says so,
// leaves nothing behind, and goes through once the turn is done.
func TestForkWaitsForATurnElsewhere(t *testing.T) {
	home, from := t.TempDir(), t.TempDir()
	sid := inventSession(t, home, realpath.Of(from))
	letGo := holdTurn(t, home, sid)
	before := files(t, filepath.Join(home, "sessions", sid))
	p := storeBridge(t, freehandtest.New(home))
	req := &acp.ForkSessionRequest{SessionID: acp.SessionID(sid), Cwd: t.TempDir()}
	_, err := p.ForkSession(context.Background(), req)
	if err == nil || !strings.Contains(err.Error(), "still working") {
		t.Fatalf("fork during a turn elsewhere = %v", err)
	}
	inSessions, inHome := sessions(t, home)
	if !slices.Equal(inSessions, []string{sid}) || !slices.Equal(inHome, []string{"sessions"}) {
		t.Errorf("left: sessions %v, home %v", inSessions, inHome)
	}
	if now := files(t, filepath.Join(home, "sessions", sid)); !maps.Equal(now, before) {
		t.Error("the refused fork changed the original")
	}
	letGo()
	_, err = p.ForkSession(context.Background(), req)
	testcheck.NoErr(t, err)
}

// A turn that starts elsewhere while the copy is made is seen once the
// copy is loaded: the copy, which may hold half of it, is removed and
// the fork says why.
func TestForkDropsACopyATurnStartedUnder(t *testing.T) {
	home, from := t.TempDir(), t.TempDir()
	sid := inventSession(t, home, realpath.Of(from))
	store := freehandtest.New(home)
	store.OnLoad = func(string) { holdTurn(t, home, sid) }
	p := storeBridge(t, store)
	_, err := p.ForkSession(context.Background(), &acp.ForkSessionRequest{SessionID: acp.SessionID(sid), Cwd: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "still working") {
		t.Fatalf("fork with a turn started under it = %v", err)
	}
	if inSessions, inHome := sessions(t, home); !slices.Equal(inSessions, []string{sid}) || !slices.Equal(inHome, []string{"sessions"}) {
		t.Errorf("left: sessions %v, home %v", inSessions, inHome)
	}
}
