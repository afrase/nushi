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

// A Pi or PiG chat with messages moves as a Claude chat does, through
// MoveChat: the bridge forks its session into the new folder with pi's
// --fork, the chat goes on there with its transcript, the original
// session's file stays as it was, and the moved chat reopens in the new
// folder after a restart with its whole history.
func TestMoveAPiChat(t *testing.T) {
	for _, agent := range []string{"pi", "pig"} {
		t.Run(agent, func(t *testing.T) { movePiChat(t, agent) })
	}
}

func movePiChat(t *testing.T, agent string) {
	t.Helper()
	ctx := context.Background()
	dataDir, from, to := t.TempDir(), t.TempDir(), t.TempDir()
	d := startDaemon(t, dataDir, &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: agent, Folder: from})
	a.say(id, "hello")
	a.say(id, "pwd")
	snap := a.get(id)
	before, original := transcript(snap.Items), snap.Chat.SessionId
	file := filepath.Join(piStores(t, dataDir).Sessions, original+".jsonl")
	kept, err := os.ReadFile(file)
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
	if now, _ := os.ReadFile(file); !bytes.Equal(now, kept) {
		t.Error("the move changed the original session's file")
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
