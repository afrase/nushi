package chats

import (
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A record handed out (Session, Get, an event) is the caller's: a later
// change of the chat's, here a pull request linked by hand again, which
// takes it out of NoPulls, leaves it as it was. The read runs beside the
// change, so the race detector sees a write through a shared slice.
func TestHandedOutRecordStays(t *testing.T) {
	svc, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	want := []string{"PR_1", "PR_2"}
	c.mu.Lock()
	c.saveLocked(func(s *model.ChatRecord) { s.NoPulls = slices.Clone(want) })
	c.mu.Unlock()
	rec, err := svc.Session(c.id)
	testcheck.NoErr(t, err)
	start, done := make(chan struct{}), make(chan error)
	go func() {
		<-start
		done <- svc.AddPull(c.id, pullLink(1, "")) // by hand: no longer unlinked
	}()
	close(start)
	seen := slices.Clone(rec.NoPulls)
	testcheck.NoErr(t, <-done)
	if !slices.Equal(seen, want) || !slices.Equal(rec.NoPulls, want) {
		t.Errorf("the record handed out changed: read %q, now %q", seen, rec.NoPulls)
	}
	if now, err := svc.Session(c.id); err != nil || !slices.Equal(now.NoPulls, []string{"PR_2"}) {
		t.Errorf("the chat's NoPulls = %q, %v", now.NoPulls, err)
	}
}

// The branch named for good and the branch told to the agent are written
// into the record's worktree in place: a record handed out before keeps
// the worktree it had.
func TestHandedOutWorktreeStays(t *testing.T) {
	svc, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	c.mu.Lock()
	c.saveLocked(func(s *model.ChatRecord) {
		s.Worktree = &model.Worktree{Path: "/work/sample-wt", Branch: "sample", AutoName: true}
	})
	c.mu.Unlock()
	rec, err := svc.Session(c.id)
	testcheck.NoErr(t, err)
	want := *rec.Worktree
	c.mu.Lock()
	c.branchNamedLocked("sample-named")
	c.toldLocked(&told{branch: "sample-named"})
	c.mu.Unlock()
	if *rec.Worktree != want {
		t.Errorf("the worktree handed out changed: %+v, want %+v", *rec.Worktree, want)
	}
	now, err := svc.Session(c.id)
	testcheck.NoErr(t, err)
	if wt := now.Worktree; wt.Branch != "sample-named" || wt.AutoName || wt.Told != "sample-named" {
		t.Errorf("the chat's worktree = %+v", *wt)
	}
}

// A change that writes into the record's slices and maps in place is a
// change: it is saved and told, as one that puts in new ones is.
func TestSaveTakesAChangeInPlace(t *testing.T) {
	_, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	sessions := c.svc.sessions.(*memSessions)
	first, then := time.Unix(1_700_000_000, 0), time.Unix(1_700_000_600, 0)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saveLocked(func(s *model.ChatRecord) {
		s.Pushed = []model.BranchPush{{Branch: "sub", First: first, Last: first}}
		s.Picks = map[string]string{"model": "small"}
	})
	sessions.mu.Lock()
	before := len(sessions.saved)
	sessions.mu.Unlock()
	c.saveLocked(func(s *model.ChatRecord) { s.Pushed[0].Last = then })
	c.saveLocked(func(s *model.ChatRecord) { s.Picks["model"] = "large" })
	sessions.mu.Lock()
	saved := sessions.saved[before:]
	sessions.mu.Unlock()
	if len(saved) != 2 || !saved[0].Pushed[0].Last.Equal(then) || saved[1].Picks["model"] != "large" {
		t.Errorf("saves of changes in place: %d, want 2", len(saved))
	}
}

// dropSessions stores nothing: a benchmark's saves cost what chats does,
// not a file's write.
type dropSessions struct{}

func (dropSessions) SaveSession(model.ChatRecord) error    { return nil }
func (dropSessions) Sessions() ([]model.ChatRecord, error) { return nil, nil }
func (dropSessions) Unreadable() []string                  { return nil }
func (dropSessions) DeleteSession(string) error            { return nil }

// largeRecord is a record as long as a busy chat's gets: every list at or
// near its most (related worktrees past the 256 hidden kept), each
// pointer set.
func largeRecord() model.ChatRecord {
	at := time.Unix(1_700_000_000, 0)
	r := model.ChatRecord{ID: "chat", SessionID: "s1", Agent: "claude", Folder: "/work/sample", Title: "A sample chat",
		Worktree: &model.Worktree{Path: "/work/sample-wt", Branch: "sample"}, Issue: &model.ChatIssue{Key: "SAMPLE-1"},
		GitHub: &model.ChatGitHub{ID: "PR_0"}, Side: &model.KeptSide{SessionID: "side"}, Took: &model.AgentTook{Images: true},
		Last: &model.LastTurn{Worked: time.Minute}, Picks: map[string]string{"model": "large", "effort": "high", "thinking": "on"},
		SidePicks: map[string]string{"model": "small"}}
	for i := range 10 {
		r.Earlier = append(r.Earlier, model.AgentSession{ID: fmt.Sprint("old", i), Folder: "/work/sample"})
		r.EarlierWorktrees = append(r.EarlierWorktrees, model.Worktree{Path: fmt.Sprint("/work/old", i), Branch: fmt.Sprint("old", i)})
		r.Throwaway = append(r.Throwaway, fmt.Sprint("thrown", i))
		r.Pulls = append(r.Pulls, pullLink(i+1, fmt.Sprint("branch", i)))
		r.NoPulls = append(r.NoPulls, fmt.Sprint("PR_", 100+i))
	}
	for i := range 300 {
		r.RelatedWorktrees = append(r.RelatedWorktrees, model.RelatedWorktree{Path: fmt.Sprint("/work/related", i), Branch: fmt.Sprint("agent-", i),
			BaseCommit: "0123456789abcdef0123456789abcdef01234567", LastHead: "89abcdef0123456789abcdef0123456789abcdef", CallID: fmt.Sprint("call", i)})
	}
	for i := range model.MaxPushed {
		r.Pushed = append(r.Pushed, model.BranchPush{Branch: fmt.Sprint("branch", i), First: at, Last: at})
	}
	for i := range 40 {
		r.Pins = append(r.Pins, model.MessagePin{Item: fmt.Sprint("m", i), Kind: model.UserMessage, Start: "pinned", Runes: 40, Title: "A pinned message"})
	}
	for i := range model.MaxUnfinished {
		r.Unfinished = append(r.Unfinished, model.UnfinishedTask{Kind: "command", Title: fmt.Sprint("task ", i)})
	}
	return r
}

// BenchmarkRecordClone is a large record's Clone (`go test -run '^$'
// -bench 'RecordClone|Save' -benchmem ./internal/features/chats`).
func BenchmarkRecordClone(b *testing.B) {
	r := largeRecord()
	for b.Loop() {
		_ = r.Clone()
	}
}

// BenchmarkSave is saving a large record: the tasks a stop would cut
// short, unchanged (what each update of a task's call asks for), a change
// that changes nothing, and one that sets the title.
func BenchmarkSave(b *testing.B) {
	agent := &fakeAgent{}
	svc := New(b.Context(), []Kind{{Harness: testHarness{Name: "claude", Title: "Claude"}, Launch: agent.launch}},
		Options{Remembered: &memModes{}, Sessions: dropSessions{}, Scratch: b.TempDir()})
	b.Cleanup(svc.Close)
	id, err := svc.Start(b.Context(), "", b.TempDir(), false)
	if err != nil {
		b.Fatal(err)
	}
	c := svc.opened(id)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.record = largeRecord()
	c.record.Unfinished = nil // as the fake agent runs none
	b.Run("tasks unchanged", func(b *testing.B) {
		for b.Loop() {
			c.saveUnfinishedLocked()
		}
	})
	tasks := slices.Clone(largeRecord().Unfinished)
	b.Run("unchanged", func(b *testing.B) {
		for b.Loop() {
			c.saveLocked(func(r *model.ChatRecord) { r.Unfinished, r.UnfinishedMore = tasks, 0 })
		}
	})
	b.Run("title", func(b *testing.B) {
		n := 0
		for b.Loop() {
			n++
			c.saveLocked(func(r *model.ChatRecord) { r.Title = strconv.Itoa(n) })
		}
	})
}
