package e2e

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/omp"
	"github.com/afrase/nushi/internal/testcheck"
)

// ompMoving is omp's harness with its Mover, which main has in Local, on
// the fake one-shot omp: the rest of Local reads omp's own folders.
type ompMoving struct {
	omp.Harness
	omp.Mover
}

// ompMover is omp's Mover on the fake one-shot omp (acptest.OmpFork):
// it forks the fake agent's sessions in history, writing the copies'
// files under the data folder's "omp", where a daemon started again on
// it finds them.
func ompMover(dataDir string, history *acptest.History) omp.Mover {
	fork := acptest.OmpFork{History: history, Sessions: ompSessions(dataDir)}
	return omp.Mover{Sessions: ompSessions(dataDir), Spawn: func(_ context.Context, _ model.AgentRun, dir string, args []string) (omp.OneShot, error) {
		inR, inW := io.Pipe()
		outR, outW := io.Pipe()
		code := make(chan int, 1)
		go func() {
			c := fork.Serve(dir, args, inR, outW)
			_, _ = outW.Close(), inR.Close() // its end closes its input too, as a process's does
			code <- c
		}()
		return omp.OneShot{In: inW, Out: outR, Wait: func() error {
			if c := <-code; c != 0 {
				return fmt.Errorf("exit status %d", c)
			}
			return nil
		}}, nil
	}}
}

// ompSessions is where the fake one-shot omp writes its copies.
func ompSessions(dataDir string) string { return filepath.Join(dataDir, "omp") }

// ompCopies are the session files the fake one-shot omp left.
func ompCopies(t *testing.T, dataDir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(ompSessions(dataDir), "*", "*.jsonl"))
	testcheck.NoErr(t, err)
	return files
}

// An omp chat with messages moves through MoveChat: omp's ACP fork
// refuses another folder, so its one-shot `omp --fork` copies the session
// there and the chat opens the copy with session/load. The chat goes on
// in the new folder with its transcript shown once, the original stays
// in the old folder's history, and the moved chat reopens in the new
// folder after a restart. A folder omp would name otherwise (through a
// link: omp writes its real path) is refused first, its copy removed.
func TestMoveAnOmpChat(t *testing.T) {
	ctx := context.Background()
	dataDir, from, to := t.TempDir(), t.TempDir(), t.TempDir()
	d := startDaemon(t, dataDir, &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "omp", Folder: from})
	a.say(id, "hello")
	a.say(id, "pwd")
	snap := a.get(id)
	before, original := transcript(snap.Items), snap.Chat.SessionId

	if runtime.GOOS != "windows" { // no symlinks there without privileges
		link := filepath.Join(t.TempDir(), "link")
		testcheck.NoErr(t, os.Symlink(to, link))
		_, err := a.c.MoveChat(ctx, connect.NewRequest(&nushiv1.MoveChatRequest{ChatId: id, Folder: link}))
		if err == nil || !strings.Contains(err.Error(), "oh-my-pi names this folder "+acptest.Spelled(to)) {
			t.Fatalf("a move through a link: %v", err)
		}
		if c := a.get(id).Chat; c.Folder != from || c.SessionId != original {
			t.Fatalf("after a refused move: %v", c)
		}
		if left := ompCopies(t, dataDir); len(left) != 0 {
			t.Fatalf("a refused move left %q", left)
		}
		before = transcript(a.get(id).Items) // and its notice
	}

	must(a.c.MoveChat(ctx, connect.NewRequest(&nushiv1.MoveChatRequest{ChatId: id, Folder: to})))
	snap = a.get(id)
	if c := snap.Chat; c.Folder != to || c.SessionId == original || transcript(snap.Items) != before {
		t.Fatalf("after the move: %v\n%s\nwant\n%s", c, transcript(snap.Items), before)
	}
	if copies := ompCopies(t, dataDir); len(copies) != 1 || !strings.HasSuffix(copies[0], "_"+snap.Chat.SessionId+".jsonl") {
		t.Errorf("copies %q", copies)
	}
	if !d.history.In(from, original) {
		t.Error("the original left the old folder's history")
	}
	a.say(id, "pwd again")
	items := a.get(id).Items
	if last := items[len(items)-1].Text; last != "cwd: "+to {
		t.Errorf("the moved chat's agent says %q", last)
	}

	a = d.reopen(t)
	got := transcript(a.follow(id, a.get(id)))
	if !strings.HasPrefix(got, "USER_MESSAGE:hello:") || !strings.Contains(got, "cwd: "+from) || !strings.HasSuffix(got, "cwd: "+to+":") {
		t.Errorf("after a restart:\n%s", got)
	}
	a.say(id, "pwd after the restart")
	items = a.get(id).Items
	if last := items[len(items)-1].Text; last != "cwd: "+to {
		t.Errorf("after a restart the moved chat's agent says %q", last)
	}
}
