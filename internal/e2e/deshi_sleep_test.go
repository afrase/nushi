//go:build unix

package e2e

import (
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// memory reads the sidebar's figures, by chat and for the whole daemon.
func (a *app) memory() *nushiv1.GetMemoryResponse {
	a.t.Helper()
	return must(a.c.GetMemory(a.t.Context(), connect.NewRequest(&nushiv1.GetMemoryRequest{})))
}

// Deshi closes just the sleeping chat, not the shared harness. Reading
// doesn't wake it, Wake sends nothing, and a message resumes its history.
func TestDeshiSleep(t *testing.T) {
	server := deshiHome(t, fake.Reply{fake.Text("Two.")}, fake.Reply{fake.Text("Three.")})
	a := open(t, startDaemon(t, t.TempDir(), &acptest.History{}))
	id := deshiChat(a, t.TempDir())
	other := deshiChat(a, t.TempDir())
	a.pick(id, "effort", "high")
	a.say(id, "How many rolls?")
	before := a.get(id)
	if !before.Status.CanSleep {
		t.Fatalf("no Sleep: %v", before.Status)
	}
	if m := a.memory(); len(m.Chats) != 0 || len(m.Transcripts) != 2 || m.Transcripts[id] <= 0 || m.Transcripts[other] != 0 {
		t.Fatalf("two Deshi chats, one empty: %v", m)
	}
	sleep := func() {
		t.Helper()
		must(a.c.SleepChat(t.Context(), connect.NewRequest(&nushiv1.SleepChatRequest{ChatId: id})))
		if m := a.memory(); len(m.Transcripts) != 1 || m.Transcripts[other] != 0 {
			t.Fatalf("only the empty chat should remain: %v", m)
		}
		got := a.get(id)
		if !got.Status.Asleep || got.Status.CanSleep || transcript(got.Items) != transcript(before.Items) || !a.get(other).Status.CanSleep {
			t.Fatalf("after sleep: %v, %s", got.Status, transcript(got.Items))
		}
	}
	sleep()
	testcheck.NoErr(t, wake(t.Context(), a, id))
	until(t, "the chat to wake", func() bool { return a.get(id).Status.CanSleep })
	if m := a.memory(); len(m.Transcripts) != 2 || m.Transcripts[id] <= 0 {
		t.Fatalf("after waking Deshi: %v", m)
	}
	if got := a.get(id); got.Chat.SessionId != before.Chat.SessionId || transcript(got.Items) != transcript(before.Items) || len(modelRequests(server)) != 1 {
		t.Fatalf("after Wake: %v, %s", got.Status, transcript(got.Items))
	}
	sleep()
	a.say(id, "And with one more?")
	got := a.get(id)
	requests := modelRequests(server)
	if got.Chat.SessionId != before.Chat.SessionId || len(got.Config) != 2 || got.Config[1].Current != "high" || len(requests) != 2 || !strings.Contains(string(requests[1].Body), "How many rolls?") {
		t.Errorf("after sending: %v, %s", got.Config, transcript(got.Items))
	}
}
