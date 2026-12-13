package chats

import (
	"errors"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// newAssistant is a service of a Claude-shaped fake agent with the
// assistant's chat started in a home of the test's, as the assistant
// starts it; its records are kept as saved unless o says.
func newAssistant(t *testing.T, o Options) (*Service, *fakeAgent, *chat) {
	t.Helper()
	if o.Sessions == nil {
		o.Sessions = &liveSessions{}
	}
	agent := &fakeAgent{}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}}, o)
	t.Cleanup(svc.Close)
	id, err := svc.StartOn(t.Context(), "", t.TempDir(), StartOptions{Assistant: true})
	testcheck.NoErr(t, err)
	c := svc.opened(id)
	return svc, agent, c
}

func TestTheAssistantsChatStaysInPlace(t *testing.T) {
	svc, agent, c := newAssistant(t, Options{})
	if !c.record.Assistant || c.record.Scratch {
		t.Fatalf("record = %+v", c.record)
	}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
	idle(t, c)
	c.mu.Lock()
	user := c.items[0].ID
	c.mu.Unlock()
	refused := map[string]error{
		"archive": svc.Archive(c.id, true),
		"move":    svc.Move(t.Context(), c.id, t.TempDir(), false),
		"delete":  svc.Delete(t.Context(), c.id, DeleteOptions{}),
	}
	_, refused["fork"] = svc.ForkAsChat(t.Context(), c.id, "")
	_, refused["rewind"] = svc.Rewind(t.Context(), c.id, user)
	_, refused["plan delete"] = svc.PlanDelete(t.Context(), c.id)
	for what, err := range refused {
		if !errors.Is(err, ErrAssistant) {
			t.Errorf("%s: %v, want ErrAssistant", what, err)
		}
	}
	sess, err := svc.Session(c.id)
	testcheck.NoErr(t, err)
	if sess.Archived || sess.Folder != c.record.Folder {
		t.Errorf("after the refusals: %+v", sess)
	}
	// A Stop works as in any chat.
	agent.gate = make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "again"}, SendIdle))
	if _, err := svc.Stop(t.Context(), c.id, false); err != nil {
		t.Errorf("Stop: %v", err)
	}
	idle(t, c)
}

// Another chat is still archived, forked and the rest: only the
// assistant's record refuses.
func TestOtherChatsAreNotTheAssistants(t *testing.T) {
	svc, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	if c.record.Assistant {
		t.Fatal("a plain chat is the assistant's")
	}
	testcheck.NoErr(t, svc.Archive(c.id, true))
	if _, err := svc.PlanDelete(t.Context(), c.id); errors.Is(err, ErrAssistant) {
		t.Errorf("PlanDelete: %v", err)
	}
}
