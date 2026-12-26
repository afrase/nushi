package chats

import (
	"slices"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/transcripts"
)

// An archive keeps the chat's side chat, open or closed, asleep or not,
// without starting an agent for it: brought back, also by a later daemon,
// the chat opens it again with what was said there.
func TestAnArchiveKeepsTheSideChat(t *testing.T) {
	ways := map[string]func(t *testing.T, svc *Service, c, side *chat){
		"open": func(*testing.T, *Service, *chat, *chat) {},
		"closed": func(_ *testing.T, svc *Service, _, side *chat) {
			svc.sideIdle(side.id)
		},
		"asleep": func(t *testing.T, svc *Service, c, side *chat) {
			t.Helper()
			svc.sideIdle(side.id)
			svc.doze(c, 0)
			c.mu.Lock()
			defer c.mu.Unlock()
			if !c.asleep {
				t.Fatal("the chat isn't asleep")
			}
		},
	}
	for name, way := range ways {
		for _, restarted := range []bool{false, true} {
			t.Run(name+map[bool]string{true: ", restarted"}[restarted], func(t *testing.T) {
				svc, agent, c, side := keptSide(t, true)
				way(t, svc, c, side)
				agent.mu.Lock()
				launched := agent.launches
				agent.mu.Unlock()
				testcheck.NoErr(t, svc.Archive(c.id, true))
				if restarted {
					svc.Close()
					svc = restartedFromSaved(t, agent, svc, c.id, svc.copies.(*transcripts.Store))
					var err error
					c, err = svc.lookup(c.id)
					testcheck.NoErr(t, err)
				}
				c.mu.Lock()
				rec := c.record
				c.mu.Unlock()
				if rec.Side == nil || rec.Side.SessionID != side.id || rec.Side.Empty || len(rec.Throwaway) > 0 || rec.SidePicks["model"] != "sonnet" {
					t.Fatalf("archived, the chat keeps %+v on %v, to delete %v", rec.Side, rec.SidePicks, rec.Throwaway)
				}
				agent.mu.Lock()
				if agent.launches != launched {
					t.Errorf("the archive started %d agents", agent.launches-launched)
				}
				agent.mu.Unlock()

				testcheck.NoErr(t, svc.Archive(c.id, false))
				if back := shownSide(t, svc, c); back == nil || back.id != side.id || !slices.Contains(texts(back), "user:Why four each?") {
					t.Errorf("the side chat didn't come back: %v", back)
				}
				agent.mu.Lock()
				defer agent.mu.Unlock()
				if slices.Contains(agent.deleted, acp.SessionID(side.id)) {
					t.Error("the side chat's session was deleted")
				}
			})
		}
	}
}

// A delete of the archived chat takes its side chat along.
func TestADeleteOfAnArchivedChatTakesItsSideChat(t *testing.T) {
	svc, agent, c, side := keptSide(t, true)
	testcheck.NoErr(t, svc.Archive(c.id, true))
	testcheck.NoErr(t, svc.Delete(t.Context(), c.id, nil))
	agent.mu.Lock()
	defer agent.mu.Unlock()
	if !slices.Contains(agent.deleted, acp.SessionID(side.id)) {
		t.Errorf("deleted %v, not the side chat", agent.deleted)
	}
}
