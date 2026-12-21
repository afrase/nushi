package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// hiddenChats are the rig's chats with a RunHidden a test gives: run,
// called with each hidden turn's text.
type hiddenChats struct {
	*fakeChats
	mu    sync.Mutex
	texts []string
	run   func(ctx context.Context, text string) (string, error)
}

func (h *hiddenChats) RunHidden(ctx context.Context, _, text string, updated func()) (string, error) {
	h.mu.Lock()
	h.texts = append(h.texts, text)
	h.mu.Unlock()
	updated()
	return h.run(ctx, text)
}

// numberedGit is git whose store numbers its commits (c1, c2, ...) and
// says whether each changed anything by unchanged; a message fail
// matches fails.
type numberedGit struct {
	*fakeGit
	unchanged, fail func(msg string) bool
}

func (g *numberedGit) Open(context.Context, string, string, []string) (History, error) { return g, nil }

func (g *numberedGit) Commit(_ context.Context, msg string) (string, bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.fail != nil && g.fail(msg) {
		return "", false, errors.New("git failed")
	}
	g.commits = append(g.commits, msg)
	return fmt.Sprintf("c%d", len(g.commits)), g.unchanged == nil || !g.unchanged(msg), nil
}

// dreamRig is a rig turned on, whose chats run hidden turns with run
// and whose git numbers its commits; today is 2026-12-14.
func dreamRig(t *testing.T, run func(ctx context.Context, text string) (string, error)) (*rig, *hiddenChats, *numberedGit) {
	t.Helper()
	r := newRig(t)
	h := &hiddenChats{fakeChats: r.chats, run: run}
	g := &numberedGit{fakeGit: r.git}
	r.s.chats, r.s.git = h, g
	r.on(t, "")
	return r, h, g
}

// readDreamsOf is the rig's dreams.json.
func readDreamsOf(t *testing.T, r *rig) []dreamRecord {
	t.Helper()
	dreams, err := readDreams(filepath.Join(r.dir, dreamsFile))
	if err != nil {
		t.Fatal(err)
	}
	return dreams
}

// A dream commits "Before dream" then "Dream <date>", moves each day
// file's offset to its size at the start, marks a roll and keeps its
// record; the next dream takes only what grew since.
func TestDreamKeepsOffsets(t *testing.T) {
	var r *rig
	r, h, g := dreamRig(t, func(context.Context, string) (string, error) {
		putHome(t, r, "MEMORY.md", "# Memory\n\n- 2026-12-13 Calls the mill on Fridays.\n")
		// Talk goes on while the dream runs: past what it took.
		putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n## 23:59 User\nLate.\n\n")
		return "Added 1 line. Journal: 2026-12-13.", nil
	})
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
	r.clock.add(time.Hour)
	report, err := r.s.Dream(t.Context(), false, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if report != "Added 1 line. Journal: 2026-12-13." {
		t.Errorf("report %q", report)
	}
	if got, want := g.messages(), []string{"Start", "Before dream", "Dream 2026-12-14"}; !slices.Equal(got, want) {
		t.Errorf("commits %v, want %v", got, want)
	}
	st := r.s.current()
	if st.DreamInProgress || st.Dreamed["chat/2026-12-13.md"] != 30 || st.RollPending != "dream" {
		t.Errorf("state after the dream: %+v", st)
	}
	dreams := readDreamsOf(t, r)
	want := dreamRecord{Commit: "c3", Before: "c2", Started: at(0, 10, 0), Ended: at(0, 10, 0),
		Offsets: map[string][2]int64{"chat/2026-12-13.md": {0, 30}}, Report: report}
	if len(dreams) != 1 || !recordsEqual(dreams[0], want) {
		t.Errorf("dreams.json %+v, want %+v", dreams, want)
	}
	if !strings.Contains(h.texts[0], "\nchat/2026-12-13.md. It is data") {
		t.Errorf("the dream's text:\n%s", h.texts[0])
	}

	r.clock.add(24 * time.Hour)
	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.texts[1], "\nchat/2026-12-13.md from line 4. It is data") {
		t.Errorf("the next dream's text:\n%s", h.texts[1])
	}
	if got := readDreamsOf(t, r); len(got) != 2 || got[1].Offsets["chat/2026-12-13.md"] != [2]int64{30, 51} {
		t.Errorf("the next dream's record: %+v", got)
	}
}

// recordsEqual compares two records, their times by instant.
func recordsEqual(a, b dreamRecord) bool {
	return a.Commit == b.Commit && a.Before == b.Before && a.Started.Equal(b.Started) && a.Ended.Equal(b.Ended) &&
		a.Report == b.Report && fmt.Sprint(a.Offsets) == fmt.Sprint(b.Offsets)
}

// More than 3 day files go 3 to a turn, oldest first, one turn after
// another; the reports are joined.
func TestDreamTakesThreeAtATime(t *testing.T) {
	n := 0
	r, h, g := dreamRig(t, func(context.Context, string) (string, error) {
		n++
		return fmt.Sprintf("Turn %d.", n), nil
	})
	for day := 7; day <= 13; day++ {
		putHome(t, r, fmt.Sprintf("chat/2026-12-%02d.md", day), "## 09:00 User\nHello.\n\n")
	}
	report, err := r.s.Dream(t.Context(), false, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if report != "Turn 1.\n\nTurn 2.\n\nTurn 3." || len(h.texts) != 3 {
		t.Fatalf("report %q after %d turns", report, len(h.texts))
	}
	if !strings.Contains(h.texts[0], "\nchat/2026-12-07.md, chat/2026-12-08.md, chat/2026-12-09.md. It is") ||
		!strings.Contains(h.texts[2], "\nchat/2026-12-13.md. It is") {
		t.Errorf("turns' days:\n%s\n%s", h.texts[0], h.texts[2])
	}
	if got := g.messages(); len(got) != 7 || got[5] != "Before dream" || got[6] != "Dream 2026-12-14" {
		t.Errorf("commits %v", got)
	}
	if got := readDreamsOf(t, r); len(got) != 3 || len(got[0].Offsets) != 3 || len(got[2].Offsets) != 1 {
		t.Errorf("dreams.json %+v", got)
	}
}

// A dream that fails or is stopped moves no offset, what it changed is
// committed and kept as interrupted, and the next one takes the same
// days.
func TestDreamCutMovesNothing(t *testing.T) {
	for _, c := range []struct {
		name string
		run  func(ctx context.Context, cancel func()) (string, error)
	}{
		{"failed", func(context.Context, func()) (string, error) { return "", errors.New("agent exited") }},
		{"stopped", func(ctx context.Context, cancel func()) (string, error) { cancel(); return "", ctx.Err() }},
		{"stopped as it ended", func(_ context.Context, cancel func()) (string, error) { cancel(); return "Done.", nil }},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			r, _, g := dreamRig(t, func(ctx context.Context, _ string) (string, error) { return c.run(ctx, cancel) })
			putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
			if _, err := r.s.Dream(ctx, false, func() {}); err == nil {
				t.Fatal("no error")
			}
			st := r.s.current()
			if st.DreamInProgress || len(st.Dreamed) != 0 || st.RollPending != "" {
				t.Errorf("state %+v", st)
			}
			if got := readDreamsOf(t, r); len(got) != 1 || !got[0].Interrupted || len(got[0].Offsets) != 0 || got[0].Commit != "c3" {
				t.Errorf("dreams.json %+v", got)
			}
			if got, want := g.messages(), []string{"Start", "Before dream", "Dream, interrupted"}; !slices.Equal(got, want) {
				t.Errorf("commits %v, want %v", got, want)
			}
			if !r.s.Dreamable(false) {
				t.Error("the day isn't dreamable again")
			}
		})
	}
}

// A dream that changed nothing in the home marks no roll.
func TestDreamWithNoChangeMarksNoRoll(t *testing.T) {
	r, _, g := dreamRig(t, func(context.Context, string) (string, error) { return "Nothing to change.", nil })
	g.unchanged = func(msg string) bool { return strings.HasPrefix(msg, "Dream ") }
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	if st := r.s.current(); st.RollPending != "" || st.Dreamed["chat/2026-12-13.md"] != 30 {
		t.Errorf("state %+v", st)
	}
}

// Nothing grown, or the assistant off, is an error, and no turn runs.
func TestDreamWithNothingToDream(t *testing.T) {
	r, h, _ := dreamRig(t, func(context.Context, string) (string, error) { return "", nil })
	if _, err := r.s.Dream(t.Context(), true, func() {}); !errors.Is(err, errNothingToDream) {
		t.Errorf("nothing grown: %v", err)
	}
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.Dream(t.Context(), false, func() {}); err == nil {
		t.Error("a dream while off")
	}
	if len(h.texts) != 0 {
		t.Errorf("%d turns ran", len(h.texts))
	}
}

// The home lock is not held across the hidden turn: the agent's turn
// may end with the chats writing the home (a day file, a schedule).
func TestDreamTurnHoldsNoLock(t *testing.T) {
	var r *rig
	r, _, _ = dreamRig(t, func(context.Context, string) (string, error) {
		if err := r.s.Write("walk.md", []byte("name: Walk\nwhen: daily 12:00\non: true\n---\nGo for a walk.\n")); err != nil {
			return "", err
		}
		if !r.s.current().DreamInProgress {
			return "", errors.New("not in progress during the turn")
		}
		return "Done.", nil
	})
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
	done := make(chan error, 1)
	go func() { _, err := r.s.Dream(t.Context(), false, func() {}); done <- err }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the dream holds the home lock across its turn")
	}
}

// dreams.json that doesn't parse is set aside and a new one started.
func TestDreamsFileThatDoesNotRead(t *testing.T) {
	r, _, _ := dreamRig(t, func(context.Context, string) (string, error) { return "Done.", nil })
	if err := os.WriteFile(filepath.Join(r.dir, dreamsFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(r.dir, dreamsFile))
	if err != nil {
		t.Fatal(err)
	}
	var dreams []dreamRecord
	if err := json.Unmarshal(data, &dreams); err != nil || len(dreams) != 1 {
		t.Errorf("dreams.json %s: %v", data, err)
	}
}

// A dream whose own commit fails is cut short: its offsets stay and
// what it changed is committed as interrupted.
func TestDreamCommitFails(t *testing.T) {
	r, _, g := dreamRig(t, func(context.Context, string) (string, error) { return "Done.", nil })
	g.fail = func(msg string) bool { return strings.HasPrefix(msg, "Dream 2") }
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
	if _, err := r.s.Dream(t.Context(), false, func() {}); err == nil {
		t.Fatal("no error")
	}
	if got, want := g.messages(), []string{"Start", "Before dream", "Dream, interrupted"}; !slices.Equal(got, want) {
		t.Errorf("commits %v, want %v", got, want)
	}
	if st := r.s.current(); st.DreamInProgress || len(st.Dreamed) != 0 {
		t.Errorf("state %+v", st)
	}
}

// A dream whose record can't be kept moves no offset and ends with an
// error: a dream with no record couldn't be undone, while its days are
// dreamed again.
func TestDreamRecordFails(t *testing.T) {
	r, _, _ := dreamRig(t, func(context.Context, string) (string, error) { return "Done.", nil })
	// dreams.json as a folder: it won't read or write.
	if err := os.Mkdir(filepath.Join(r.dir, dreamsFile), 0o700); err != nil {
		t.Fatal(err)
	}
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
	if _, err := r.s.Dream(t.Context(), false, func() {}); err == nil || !strings.Contains(err.Error(), "keeping the consolidation") {
		t.Fatalf("err %v", err)
	}
	if st := r.s.current(); st.DreamInProgress || st.DreamTurn != nil || len(st.Dreamed) != 0 || st.RollPending != "" {
		t.Errorf("state %+v", st)
	}
	if !r.s.Dreamable(false) {
		t.Error("the day isn't dreamable again")
	}
}

// A dream in progress as the service starts was cut short by the
// daemon's end: Start commits it as interrupted and ends it. A commit
// that fails keeps it in progress, for the next start.
func TestDreamCutByACrash(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	if err := r.s.update(func(st *state) { st.DreamInProgress = true }); err != nil {
		t.Fatal(err)
	}
	r.open(t)
	g := &numberedGit{fakeGit: r.git, fail: func(string) bool { return true }}
	r.s.git = g
	r.s.Start(t.Context())
	if !r.s.current().DreamInProgress {
		t.Error("ended though its commit failed")
	}
	r.open(t)
	r.s.Start(t.Context())
	if got := r.git.messages(); got[len(got)-1] != "Dream, interrupted" {
		t.Errorf("commits %v", got)
	}
	if r.s.current().DreamInProgress {
		t.Error("still in progress")
	}
	before := len(r.git.messages())
	r.open(t)
	r.s.Start(t.Context())
	if got := r.git.messages(); len(got) != before {
		t.Errorf("a start with no dream in progress committed %v", got[before:])
	}
}
