package assistant

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// When is the fake store's answer for a commit's time: none kept.
func (g *fakeGit) When(context.Context, string) (time.Time, error) { return time.Time{}, nil }

// noticesOf are the rig's notices so far, "kind text".
func (r *rig) noticesOf() []string {
	r.chats.mu.Lock()
	defer r.chats.mu.Unlock()
	return slices.Clone(r.chats.notices)
}

// read is the rig's home file name; "" when it is missing.
func (r *rig) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(r.home(name))
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// raw is the rig's store with no check in front of it, to make a commit
// the service itself refuses (a beta 1 home's).
func (r *rig) raw(t *testing.T) History {
	t.Helper()
	r.s.homeMu.Lock()
	defer r.s.homeMu.Unlock()
	h, err := r.s.historyLocked(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return h.(guarded).History
}

// savedRig is a store rig whose home holds a memory file and a schedule,
// committed: what a put-back must bring again. It answers that commit.
func savedRig(t *testing.T) (*rig, string) {
	t.Helper()
	r := gitRig(t)
	r.write(t, memoryFile, "# Memory\n\n- 2026-12-14: Mika prefers mornings.\n")
	r.write(t, "memory/people.md", "# People\n\n- Ben leads Atlas.\n")
	r.write(t, "schedules/standup.md", "name: Standup\nwhen: daily 09:00\non: true\n---\nWhat's on today?\n")
	if err := r.s.Changed(t.Context()); err != nil {
		t.Fatal(err)
	}
	saved := r.head(t)
	return r, saved
}

// wantPutBack fails the test unless the rig's home holds what savedRig
// committed, Nushi's own files again, a notice saying when that version
// was saved, and an immediate roll pending.
func wantPutBack(t *testing.T, r *rig, saved string) {
	t.Helper()
	if got := r.read(t, "memory/people.md"); got != "# People\n\n- Ben leads Atlas.\n" {
		t.Errorf("memory/people.md = %q", got)
	}
	if got := r.read(t, memoryFile); !strings.Contains(got, "Mika prefers mornings") {
		t.Errorf("MEMORY.md = %q", got)
	}
	if r.read(t, "schedules/standup.md") == "" {
		t.Error("the schedule isn't back")
	}
	for _, name := range []string{agentsFile, "CLAUDE.md", ".claude/settings.json", soulFile, todoFile} {
		if r.read(t, name) == "" {
			t.Errorf("%s isn't there", name)
		}
	}
	when, err := r.raw(t).When(t.Context(), saved)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{model.NoticeAssistantHome + " " + homeBackNotice(when, zone)}
	if got := r.noticesOf(); !slices.Equal(got, want) {
		t.Errorf("notices %q, want %q", got, want)
	}
	if p := r.s.current().RollPending; p != rollHome {
		t.Errorf("pending %q, want %q", p, rollHome)
	}
}

// A home removed while on is put back by the next check from its last
// saved version, with a notice saying when that was saved and a roll.
func TestHomePutBack(t *testing.T) {
	t.Parallel()
	r, saved := savedRig(t)
	r.remove(t)
	r.s.Check(t.Context())
	wantPutBack(t, r, saved)
	if head := r.head(t); head != saved {
		t.Errorf("the put-back committed: head %s, want %s", head, saved)
	}
}

// A home made again by a stray write before the check is put back too,
// and no commit in between recorded it as deleted; the stray file stays.
func TestHomeMadeAgainPutBack(t *testing.T) {
	t.Parallel()
	r, saved := savedRig(t)
	r.remove(t)
	r.write(t, "notes.md", "Dana called.\n")
	if err := r.s.Before(t.Context(), "Standup"); !errors.Is(err, errHomeGone) {
		t.Fatalf("Before: %v, want errHomeGone", err)
	}
	r.ended("", "", false) // a turn's end runs the checks
	wantPutBack(t, r, saved)
	if r.read(t, "notes.md") != "Dana called.\n" {
		t.Error("the stray file is gone")
	}
	if head := r.head(t); head != saved {
		t.Errorf("head %s, want %s: a commit recorded the removal", head, saved)
	}
}

// The version put back is the newest that holds the kept starters, not
// HEAD when HEAD recorded the home as deleted (a beta 1 home's commit).
func TestHomePutBackSkipsADeletedHead(t *testing.T) {
	t.Parallel()
	r, saved := savedRig(t)
	r.remove(t)
	r.write(t, "chat/2026-12-14.md", "## 09:14 User\n\nHello\n\n")
	if _, changed, err := r.raw(t).Commit(t.Context(), "Schedules changed"); err != nil || !changed {
		t.Fatalf("the deleted home's commit: %v, %v", changed, err)
	}
	r.s.Check(t.Context())
	wantPutBack(t, r, saved)
}

// A roll after the home went puts it back before it writes AGENTS.md.
func TestRollPutsTheHomeBack(t *testing.T) {
	t.Parallel()
	r, saved := savedRig(t)
	r.remove(t)
	if _, err := r.s.PrepareRoll("chat-a1"); err != nil {
		t.Fatal(err)
	}
	wantPutBack(t, r, saved)
}

// With its history gone too, the home is made new: the starters, a new
// store holding "Start", no dreams, and chat/ written again from the
// chat's copy, from its start.
func TestHomeAndHistoryGone(t *testing.T) {
	t.Parallel()
	r, _ := savedRig(t)
	r.say(model.Item{ID: "u1", Kind: model.UserMessage, Text: "Plan the week with Cai.", Sent: r.clock.now()},
		model.Item{ID: "a1", Kind: model.AgentMessage, Text: "Monday: Cai's review.", Sent: r.clock.now()})
	r.ended("u1", "a1", false)
	if err := os.WriteFile(filepath.Join(r.dir, dreamsFile), []byte("[]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.s.update(func(st *state) { st.Dreamed = map[string]int64{"chat/2026-12-14.md": 40} }); err != nil {
		t.Fatal(err)
	}
	r.remove(t)
	if err := os.RemoveAll(filepath.Join(r.dir, storeDir)); err != nil {
		t.Fatal(err)
	}
	r.s.Check(t.Context())
	r.s.work.settle()

	if got, want := r.noticesOf(), []string{model.NoticeAssistantHome + " " + homeNew}; !slices.Equal(got, want) {
		t.Errorf("notices %q, want %q", got, want)
	}
	for _, name := range append([]string{agentsFile, "CLAUDE.md"}, keptStarters...) {
		if r.read(t, name) == "" {
			t.Errorf("%s isn't there", name)
		}
	}
	if r.read(t, "memory/people.md") != "" {
		t.Error("an old memory file is there")
	}
	log, err := r.raw(t).Log(t.Context(), "", 0)
	if err != nil || len(log) != 1 {
		t.Fatalf("the new store's log %v, %v; want one commit", log, err)
	}
	if _, err := os.Lstat(filepath.Join(r.dir, dreamsFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("dreams.json is still there: %v", err)
	}
	st := r.s.current()
	if st.Dreamed != nil || st.RollPending != rollHome {
		t.Errorf("Dreamed %v, pending %q", st.Dreamed, st.RollPending)
	}
	day := r.read(t, "chat/2026-12-14.md")
	if strings.Count(day, "Plan the week with Cai.") != 1 || strings.Count(day, "Monday: Cai's review.") != 1 {
		t.Errorf("chat/ written again: %q", day)
	}
}

// A new home writes chat/ again from the whole of a chat longer than a
// turn's end reads back: its first item and its last are both there.
func TestNewHomeWritesALongChat(t *testing.T) {
	t.Parallel()
	r, _ := savedRig(t)
	items := make([]model.Item, 0, maxScan+10)
	for i := range maxScan + 10 {
		text := "Noted."
		switch i {
		case 0:
			text = "Plan the week with Cai."
		case maxScan + 9:
			text = "Monday: Cai's review."
		}
		items = append(items, model.Item{ID: fmt.Sprintf("i%d", i), Kind: model.AgentMessage, Text: text, Sent: r.clock.now()})
	}
	r.say(items...)
	r.remove(t, soulFile)
	if err := os.RemoveAll(filepath.Join(r.dir, storeDir)); err != nil {
		t.Fatal(err)
	}
	r.s.Check(t.Context())
	r.s.work.settle()
	day := r.read(t, "chat/2026-12-14.md")
	if !strings.Contains(day, "Plan the week with Cai.") || !strings.Contains(day, "Monday: Cai's review.") {
		t.Errorf("chat/ written again: %d bytes, first item there %v, last %v", len(day),
			strings.Contains(day, "Plan the week"), strings.Contains(day, "Monday:"))
	}
	if got := r.s.current().Written; got != fmt.Sprintf("i%d", maxScan+9) {
		t.Errorf("Written %q", got)
	}
}

// assistant.json removed while on is written again from memory, with no
// notice; the home is untouched.
func TestStateFileWrittenAgain(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.on(t, "")
	if err := os.Remove(filepath.Join(r.dir, stateFile)); err != nil {
		t.Fatal(err)
	}
	r.s.Check(t.Context())
	st, err := readState(filepath.Join(r.dir, stateFile))
	if err != nil || !st.On || st.Chat != "chat-a1" {
		t.Errorf("assistant.json read %+v, %v", st, err)
	}
	if n := r.noticesOf(); len(n) != 0 {
		t.Errorf("notices %q", n)
	}
}

// A kept starter deleted by hand, the rest of the home in place, is
// written again as a roll writes it: no put-back, no notice, no roll.
func TestOneStarterWrittenAgain(t *testing.T) {
	t.Parallel()
	r, _ := savedRig(t)
	r.remove(t, todoFile)
	r.s.Check(t.Context())
	if got := r.read(t, todoFile); got != "# To do\n\n## Done\n" {
		t.Errorf("TODO.md = %q", got)
	}
	if !strings.Contains(r.read(t, memoryFile), "Mika prefers mornings") {
		t.Error("MEMORY.md changed")
	}
	if n := r.noticesOf(); len(n) != 0 {
		t.Errorf("notices %q", n)
	}
	if p := r.s.current().RollPending; p != "" {
		t.Errorf("pending %q", p)
	}
}

// While the assistant is off nothing is checked or put back.
func TestNothingPutBackWhileOff(t *testing.T) {
	t.Parallel()
	r, _ := savedRig(t)
	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	r.remove(t)
	r.s.Check(t.Context())
	if _, err := os.Lstat(r.home()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the home came back while off: %v", err)
	}
	if n := r.noticesOf(); len(n) != 0 {
		t.Errorf("notices %q", n)
	}
}

// A home deleted while off is put back by the next Turn on, which then
// commits nothing new: the version put back is the last one.
func TestTurnOnPutsTheHomeBack(t *testing.T) {
	t.Parallel()
	r, saved := savedRig(t)
	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	r.remove(t)
	if a := r.on(t, ""); a.Problem != "" {
		t.Fatalf("Turn on: %s", a.Problem)
	}
	if got := r.read(t, "memory/people.md"); got != "# People\n\n- Ben leads Atlas.\n" {
		t.Errorf("memory/people.md = %q", got)
	}
	if r.read(t, agentsFile) == "" || r.read(t, "CLAUDE.md") == "" {
		t.Error("Nushi's own files aren't there")
	}
	if head := r.head(t); head != saved {
		t.Errorf("head %s, want %s", head, saved)
	}
}

// Two checks at once (a tick and a turn's end) put the home back once.
func TestTwoChecksPutBackOnce(t *testing.T) {
	t.Parallel()
	r, saved := savedRig(t)
	r.remove(t)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { r.s.Check(context.Background()) })
	}
	wg.Wait()
	wantPutBack(t, r, saved)
}

// The notice writes the saved version's time in the zone, as the chat
// shows times.
func TestHomeBackNotice(t *testing.T) {
	t.Parallel()
	got := homeBackNotice(time.Date(2026, 12, 13, 6, 20, 0, 0, time.UTC), zone)
	if want := "The assistant's home folder was gone. Nushi put back its last saved copy, from Sun 13 Dec 15:20."; got != want {
		t.Errorf("notice %q, want %q", got, want)
	}
}
