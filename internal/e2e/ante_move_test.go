package e2e

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// An Ante chat with messages moves as a Claude chat does, through
// MoveChat: the bridge forks its session with Ante's fork and sets the
// fork's saved folder to the new one, the chat goes on there with its
// transcript, the original session's meta.json stays as it was, and the
// moved chat reopens in the new folder after a restart with its whole
// history.
func TestMoveAnAnteChat(t *testing.T) {
	ctx := context.Background()
	dataDir, from, to := t.TempDir(), t.TempDir(), t.TempDir()
	d := startDaemon(t, dataDir, &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "ante", Folder: from})
	a.say(id, "hello")
	a.say(id, "pwd")
	snap := a.get(id)
	before, original := transcript(snap.Items), snap.Chat.SessionId
	meta := filepath.Join(anteStores(dataDir).Home, "sessions", original, "meta.json")
	kept, err := os.ReadFile(meta)
	if err != nil {
		t.Fatal(err)
	}

	must(a.c.MoveChat(ctx, connect.NewRequest(&nushiv1.MoveChatRequest{ChatId: id, Folder: to})))
	snap = a.get(id)
	if c := snap.Chat; c.Folder != to || c.SessionId == original || transcript(snap.Items) != before {
		t.Fatalf("after the move: %v\n%s\nwant\n%s", c, transcript(snap.Items), before)
	}
	a.say(id, "pwd again")
	items := a.get(id).Items
	if last := items[len(items)-1].Text; last != "cwd: "+to {
		t.Errorf("the moved chat's agent says %q", last)
	}
	if now, _ := os.ReadFile(meta); !bytes.Equal(now, kept) {
		t.Error("the move changed the original session's meta.json")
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

// An Ante chat whose folder is gone (a removed worktree) moves too, as
// its reopen's notice offers: Ante won't resume the session there to fork
// it, so the bridge copies it into the new folder. The chat goes on there
// with its whole transcript, and the original session's files stay.
func TestMoveAnAnteChatWhoseFolderIsGone(t *testing.T) {
	ctx := context.Background()
	dataDir, to := t.TempDir(), t.TempDir()
	from := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(from, 0o700); err != nil {
		t.Fatal(err)
	}
	d := startDaemon(t, dataDir, &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "ante", Folder: from})
	a.say(id, "hello")
	a.say(id, "pwd")
	original := a.get(id).Chat.SessionId
	meta := filepath.Join(anteStores(dataDir).Home, "sessions", original, "meta.json")
	kept, err := os.ReadFile(meta)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(from); err != nil {
		t.Fatal(err)
	}
	a = d.reopen(t)
	a.get(id) // opens it
	until(t, "the chat's reopen failed", func() bool { st := a.get(id).Status; return st.ReopenFailed && !st.Busy })
	must(a.c.MoveChat(ctx, connect.NewRequest(&nushiv1.MoveChatRequest{ChatId: id, Folder: to})))
	until(t, "the moved chat reopened", func() bool { st := a.get(id).Status; return !st.ReopenFailed && !st.Busy })
	snap := a.get(id)
	if got := transcript(snap.Items); snap.Chat.Folder != to || snap.Chat.SessionId == original ||
		!strings.Contains(got, "USER_MESSAGE:hello:") || !strings.Contains(got, "cwd: "+from) {
		t.Fatalf("after the move: %v\n%s", snap.Chat, got)
	}
	a.say(id, "pwd again")
	items := a.get(id).Items
	if last := items[len(items)-1].Text; last != "cwd: "+to {
		t.Errorf("the moved chat's agent says %q", last)
	}
	if now, _ := os.ReadFile(meta); !bytes.Equal(now, kept) {
		t.Error("the move changed the original session's meta.json")
	}
}
