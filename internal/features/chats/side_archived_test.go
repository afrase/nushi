package chats

import (
	"errors"
	"slices"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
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

// A chat brought back while an archive still ends its turn keeps its side chat,
// and doesn't say that it is archived.
func TestAChatBroughtBackAsItsTurnEndsKeepsItsSideChat(t *testing.T) {
	for name, way := range map[string]struct {
		archive, back func(svc *Service, id string) error
	}{
		"the user":     {func(svc *Service, id string) error { return svc.Archive(id, true) }, func(svc *Service, id string) error { return svc.Archive(id, false) }},
		"another chat": {func(svc *Service, id string) error { return svc.ArchiveBy(id, tidy(true)) }, (*Service).BringBack},
	} {
		t.Run(name, func(t *testing.T) {
			svc, agent, c, side := keptSide(t, true)
			agent.mu.Lock()
			agent.gate, agent.ignoreCancel = make(chan struct{}), true
			agent.mu.Unlock()
			testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Bake"}, SendIdle))
			archived := make(chan error, 1)
			go func() { archived <- way.archive(svc, c.id) }()
			eventually(t, c, func() bool { return c.record.Archived && c.stopped })
			testcheck.NoErr(t, way.back(svc, c.id))
			agent.release()
			testcheck.NoErr(t, <-archived)
			agent.mu.Lock()
			agent.gate, agent.ignoreCancel = nil, false
			agent.mu.Unlock()
			turn(t, svc, c, "Go on") // wakes the one that sleeps
			if back := shownSide(t, svc, c); back == nil || back.id != side.id || !slices.Contains(texts(back), "user:Why four each?") {
				t.Errorf("the side chat didn't come back: %v", back)
			}
			if got := agentNotices(c); isArchived(c) || len(got) > 0 {
				t.Errorf("archived %v, it says %q", isArchived(c), got)
			}
		})
	}
}

// A delete takes the chat's side chat along, open or archived with it, and its
// session is deleted once: a second agent deleting it meanwhile finds it in use.
func TestADeleteTakesTheSideChatOnce(t *testing.T) {
	for _, archived := range []bool{false, true} {
		svc, agent, c, side := keptSide(t, true)
		if archived {
			testcheck.NoErr(t, svc.Archive(c.id, true))
		}
		testcheck.NoErr(t, svc.Delete(t.Context(), c.id, nil))
		svc.Close() // what it began in the background has ended
		n := 0
		for _, id := range deletedFrom(agent) {
			if id == acp.SessionID(side.id) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("archived %v: the side chat's session was deleted %d times", archived, n)
		}
	}
}

// A delete that fails leaves the chat with its side chat, for the user too.
func TestADeleteThatFailsKeepsTheSideChat(t *testing.T) {
	for _, archived := range []bool{false, true} {
		svc, agent, c, side := keptSide(t, true)
		if archived {
			testcheck.NoErr(t, svc.Archive(c.id, true))
		}
		agent.mu.Lock()
		agent.deleteErr = errors.New("the oven is off")
		agent.mu.Unlock()
		if err := svc.Delete(t.Context(), c.id, nil); err == nil {
			t.Fatal("the chat went")
		}
		agent.mu.Lock()
		agent.deleteErr = nil
		agent.mu.Unlock()
		if archived {
			testcheck.NoErr(t, svc.Archive(c.id, false))
		} else {
			testcheck.NoErr(t, svc.Reopen(c.id))
		}
		if back := shownSide(t, svc, c); back == nil || back.id != side.id || !slices.Contains(texts(back), "user:Why four each?") {
			t.Errorf("archived %v: the side chat didn't come back: %v", archived, back)
		}
	}
}
