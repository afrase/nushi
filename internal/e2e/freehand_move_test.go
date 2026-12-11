package e2e

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/realpath"
)

// A Freehand chat with messages moves as a Claude chat does, through
// MoveChat: the bridge copies its session into the new folder, the chat
// goes on there with its transcript and its commands run there, the
// original session's folder stays as it was, and the moved chat reopens
// in the new folder after a restart, its earlier command's output shown
// from the copy's own files with the original's gone. The whole chat
// forks in its folder the same way (Fork); a fork at a message stays
// refused.
func TestMoveAFreehandChat(t *testing.T) {
	ctx := context.Background()
	dataDir, from, to := t.TempDir(), t.TempDir(), t.TempDir()
	d := startDaemon(t, dataDir, &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "fhbridge", Folder: from})
	a.say(id, "hello")
	a.say(id, "pwd")
	snap := a.get(id)
	before, original := transcript(snap.Items), snap.Chat.SessionId
	if !snap.Status.CanFork || !strings.HasSuffix(before, "cwd: "+realpath.Of(from)+":") {
		t.Fatalf("before the move (status %v):\n%s", snap.Status, before)
	}
	sessions := filepath.Join(dataDir, "freehand", "sessions")
	kept := tree(t, filepath.Join(sessions, original))

	must(a.c.MoveChat(ctx, connect.NewRequest(&nushiv1.MoveChatRequest{ChatId: id, Folder: to})))
	snap = a.get(id)
	if c := snap.Chat; c.Folder != to || c.SessionId == original || transcript(snap.Items) != before {
		t.Fatalf("after the move: %v\n%s\nwant\n%s", c, transcript(snap.Items), before)
	}
	a.say(id, "pwd again")
	items := a.get(id).Items
	if last := items[len(items)-1].Text; last != "cwd: "+realpath.Of(to) {
		t.Errorf("the moved chat's agent says %q", last)
	}
	if now := tree(t, filepath.Join(sessions, original)); !maps.Equal(now, kept) {
		t.Error("the move changed the original session")
	}

	if err := os.Rename(filepath.Join(sessions, original, "log", "outputs"), filepath.Join(dataDir, "aside")); err != nil {
		t.Fatal(err)
	}
	a = d.reopen(t)
	got := transcript(a.follow(id, a.get(id)))
	if !strings.HasPrefix(got, "USER_MESSAGE:hello:") || !strings.Contains(got, realpath.Of(from)+"\n") || !strings.HasSuffix(got, "cwd: "+realpath.Of(to)+":") {
		t.Errorf("after a restart:\n%s", got)
	}
	a.say(id, "pwd after the restart")
	items = a.get(id).Items
	if last := items[len(items)-1].Text; last != "cwd: "+realpath.Of(to) {
		t.Errorf("after a restart the agent says %q", last)
	}

	fork := must(a.c.ForkAsChat(ctx, connect.NewRequest(&nushiv1.ForkAsChatRequest{ChatId: id}))).ChatId
	snap = a.get(fork)
	if c := snap.Chat; c.Folder != to || c.SessionId == a.get(id).Chat.SessionId || !strings.HasPrefix(transcript(snap.Items), "USER_MESSAGE:hello:") {
		t.Fatalf("the fork: %v\n%s", c, transcript(snap.Items))
	}
	a.say(fork, "pwd in the fork")
	items = a.get(fork).Items
	if last := items[len(items)-1].Text; last != "cwd: "+realpath.Of(to) {
		t.Errorf("the fork's agent says %q", last)
	}
	answer := items[len(items)-1]
	if _, err := a.c.ForkAsChat(ctx, connect.NewRequest(&nushiv1.ForkAsChatRequest{ChatId: fork, ItemId: answer.Id})); answer.Forkable || err == nil || !strings.Contains(err.Error(), "can't fork at a message") {
		t.Errorf("a fork at a message (forkable %v) = %v, want refused", answer.Forkable, err)
	}
}

// tree is the files under dir, by path, with their bytes.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path) //nolint:gosec // the test's own folder
		out[path] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
