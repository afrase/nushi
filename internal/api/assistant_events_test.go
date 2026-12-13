package api

import (
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/events"
	"github.com/afrase/nushi/internal/features/chats"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/store"
	"github.com/afrase/nushi/internal/testcheck"
)

// While the assistant is off, as when the daemon starts, a client's
// Events never carry its chat's or its kept side chat's: another chat's
// event sent after them is the first to arrive. Turned on, they arrive.
func TestEventsLeaveTheHiddenAssistantOut(t *testing.T) {
	st := store.New(t.TempDir())
	for _, r := range []model.ChatRecord{
		{ID: "a1", Agent: "a", Folder: t.TempDir(), Assistant: true, Created: time.Now()},
		{ID: "k1", Agent: "a", Folder: t.TempDir(), Archived: true, SideOf: &model.SideOf{Chat: "a1"}, Created: time.Now()},
		{ID: "c1", Agent: "a", Folder: t.TempDir(), Created: time.Now()},
	} {
		testcheck.NoErr(t, st.SaveSession(r))
	}
	svc := chats.New(t.Context(), []chats.Kind{{Harness: model.HarnessInfo{Name: "a", Title: "A"}}}, chats.Options{Remembered: st, Sessions: st, Scratch: t.TempDir()})
	t.Cleanup(svc.Close)
	hub := &events.Hub{}
	c := client(t, New(Services{Chats: svc, Hub: hub}))
	stream, err := c.Events(t.Context(), connect.NewRequest(&nushiv1.EventsRequest{}))
	testcheck.NoErr(t, err)
	t.Cleanup(func() { _ = stream.Close() })
	if !stream.Receive() { // the empty one: the subscription is live
		t.Fatalf("no first message: %v", stream.Err())
	}
	next := func() string {
		t.Helper()
		if !stream.Receive() {
			t.Fatalf("stream ended: %v", stream.Err())
		}
		return stream.Msg().GetChatId() + " " + stream.Msg().GetDropped()
	}
	for _, id := range []string{"a1", "k1", "c1"} {
		hub.Publish(model.Event{ChatID: id, Dropped: "item-1"})
	}
	if got := next(); got != "c1 item-1" {
		t.Errorf("off: the first event to arrive is %q", got)
	}
	svc.ShowAssistant(true)
	for _, id := range []string{"a1", "k1", "c1"} {
		hub.Publish(model.Event{ChatID: id, Dropped: "item-2"})
	}
	for _, want := range []string{"a1 item-2", "k1 item-2", "c1 item-2"} {
		if got := next(); got != want {
			t.Errorf("on: %q, want %q", got, want)
		}
	}
	svc.ShowAssistant(false)
	for _, id := range []string{"a1", "k1", "c1"} {
		hub.Publish(model.Event{ChatID: id, Dropped: "item-3"})
	}
	if got := next(); got != "c1 item-3" {
		t.Errorf("off again: the first event to arrive is %q", got)
	}
}
