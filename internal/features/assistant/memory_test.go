package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/gitstore"
)

// putDreams writes the rig's dreams.json.
func putDreams(t *testing.T, r *rig, recs []dreamRecord) {
	t.Helper()
	data, err := json.Marshal(recs)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.dir, dreamsFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// A run of two turns is one dream: its counts summed, Before its first
// turn's, Commit its last's, its days and reports together, and its
// files' lines from the whole run's diff.
func TestDreamsTakeARunTogether(t *testing.T) {
	var r *rig
	turn := 0
	r = storeRig(t, func(context.Context, string) (string, error) {
		turn++
		putHome(t, r, "MEMORY.md", memoryBefore+strings.Repeat("- Dana bakes on Sundays.\n", turn))
		return fmt.Sprintf("Turn %d.", turn), nil
	})
	putHome(t, r, "MEMORY.md", memoryBefore)
	for day := 10; day <= 13; day++ {
		putHome(t, r, fmt.Sprintf("chat/2026-12-%02d.md", day), "## 09:00 User\nHello.\n\n")
	}
	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	recs := readDreamsOf(t, r)
	if len(recs) != 2 {
		t.Fatalf("%d records, want 2", len(recs))
	}
	got, err := r.s.Dreams(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.List) != 1 {
		t.Fatalf("%d dreams, want 1: %+v", len(got.List), got.List)
	}
	d := got.List[0]
	if d.Run != recs[0].Run || d.Before != recs[0].Before || d.Commit != recs[1].Commit || got.Next != d.Run {
		t.Errorf("run %q before %q commit %q next %q; records %+v", d.Run, d.Before, d.Commit, got.Next, recs)
	}
	if d.Added != 2 || d.Removed != 0 || d.TrackedBefore != recs[0].TrackedBefore || d.ChatChanged || d.NewRules {
		t.Errorf("+%d -%d of %d, chat %v, new rules %v", d.Added, d.Removed, d.TrackedBefore, d.ChatChanged, d.NewRules)
	}
	if !slices.Equal(d.Days, []string{"2026-12-10", "2026-12-11", "2026-12-12", "2026-12-13"}) || d.Report != "Turn 1.\n\nTurn 2." {
		t.Errorf("days %v, report %q", d.Days, d.Report)
	}
	if len(d.Files) != 1 || d.Files[0].Path != "MEMORY.md" || len(d.Files[0].Added) != 2 || d.Files[0].More != 0 {
		t.Errorf("files %+v", d.Files)
	}
}

// A record from before runs and counts were kept is a run of its own,
// counted from the store when read, and dreams.json is left as it was.
func TestDreamsCountAnOldRecord(t *testing.T) {
	var r *rig
	r = storeRig(t, func(context.Context, string) (string, error) {
		putHome(t, r, "MEMORY.md", "# Memory\n\n- Mika likes rye bread.\n- Ben calls on Fridays.\n- Cai owns the mill.\n")
		putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCalled the mill.\n\n")
		return "Done.", nil
	})
	putHome(t, r, "MEMORY.md", memoryBefore)
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	rec := readDreamsOf(t, r)[0]
	old := dreamRecord{Commit: rec.Commit, Before: rec.Before, Started: rec.Started, Ended: rec.Ended, Offsets: rec.Offsets, Report: rec.Report}
	putDreams(t, r, []dreamRecord{old})
	file := filepath.Join(r.dir, dreamsFile)
	was, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.s.Dreams(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.List) != 1 {
		t.Fatalf("dreams %+v", got.List)
	}
	d := got.List[0]
	if d.Run != rec.Commit || d.Added != 2 || d.Removed != 1 || d.TrackedBefore != rec.TrackedBefore || !d.ChatChanged || got.Next != d.Run {
		t.Errorf("run %q, +%d -%d of %d, chat %v, next %q; counted when kept %+v", d.Run, d.Added, d.Removed, d.TrackedBefore, d.ChatChanged, got.Next, rec)
	}
	if now, err := os.ReadFile(file); err != nil || !bytes.Equal(now, was) {
		t.Errorf("dreams.json written back: %s, %v", now, err)
	}
}

// Next is the newest run not undone that changed something outside
// chat/: an undone run, an empty one and one that changed only chat/ are
// skipped. NewRules marks a run whose rules differ from the run before.
func TestDreamsNext(t *testing.T) {
	r, _, _ := dreamRig(t, func(context.Context, string) (string, error) { return "", nil })
	day := func(d int) time.Time { return time.Date(2026, 12, d, 3, 0, 0, 0, zone) }
	run := func(id string, d, added int, rules string) dreamRecord {
		return dreamRecord{Run: id, Commit: "c-" + id, Before: "b-" + id, Started: day(d), Ended: day(d).Add(time.Minute),
			Added: added, Counted: true, RulesHash: rules}
	}
	undone, chatOnly := run("undone", 11, 4, "h1"), run("chat-only", 13, 0, "h2")
	undone.Undone = day(14)
	chatOnly.ChatChanged = true
	putDreams(t, r, []dreamRecord{
		run("kept", 9, 1, ""), run("kept-2", 10, 3, "h1"), undone, run("empty", 12, 0, "h2"), chatOnly,
	})
	got, err := r.s.Dreams(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	var fresh []string
	for _, d := range got.List {
		ids = append(ids, d.Run)
		if d.NewRules {
			fresh = append(fresh, d.Run)
		}
	}
	if want := []string{"chat-only", "empty", "undone", "kept-2", "kept"}; !slices.Equal(ids, want) {
		t.Errorf("runs %v, want %v", ids, want)
	}
	if got.Next != "kept-2" {
		t.Errorf("next %q, want kept-2", got.Next)
	}
	if !slices.Equal(fresh, []string{"empty"}) {
		t.Errorf("new rules on %v, want [empty]", fresh)
	}
	if got.List[2].Undone.IsZero() || !got.List[0].ChatChanged {
		t.Errorf("undone %v, chat changed %v", got.List[2].Undone, got.List[0].ChatChanged)
	}
}

// No dreams.json is no runs and nothing to undo.
func TestDreamsNone(t *testing.T) {
	r, _, g := dreamRig(t, func(context.Context, string) (string, error) { return "", nil })
	got, err := r.s.Dreams(t.Context())
	if err != nil || len(got.List) != 0 || got.Next != "" {
		t.Errorf("%+v, %v", got, err)
	}
	if n := len(g.messages()); n != 1 {
		t.Errorf("%d commits, want only Start's", n)
	}
}

// linesGit is git whose store's Changes answers changes.
type linesGit struct {
	*numberedGit
	changes []gitstore.Change
}

func (g *linesGit) Open(context.Context, string, string, []string) (History, error) { return g, nil }

func (g *linesGit) Changes(context.Context, string, string, int) ([]gitstore.Change, error) {
	return g.changes, nil
}

// The newest run's files leave chat/ out and hold at most 200 lines in
// all, each cut to 400 bytes on a character's start; each file's More
// counts what it left out.
func TestDreamsFilesAreCut(t *testing.T) {
	r, _, g := dreamRig(t, func(context.Context, string) (string, error) { return "", nil })
	many := func(prefix string, n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("%s %d", prefix, i)
		}
		return out
	}
	long := strings.Repeat("a", 399) + "\u8a9e\u306e" // a 3-byte character across the cut
	r.s.git = &linesGit{numberedGit: g, changes: []gitstore.Change{
		{Path: "chat/2026-12-13.md", Added: many("chat", 50)},
		{Path: "MEMORY.md", Added: append([]string{long}, many("added", 119)...), Removed: many("removed", 30), More: 5},
		{Path: "memory/bakery.md", Added: many("bakery", 80)},
		{Path: "journal/2026-12-13.md", Added: many("journal", 10)},
	}}
	r.s.history = nil
	putDreams(t, r, []dreamRecord{{Run: "r1", Commit: "c2", Before: "c1", Added: 1, Counted: true}})
	got, err := r.s.Dreams(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	files := got.List[0].Files
	if len(files) != 3 || files[0].Path != "MEMORY.md" {
		t.Fatalf("files %+v", files)
	}
	shown := 0
	for _, f := range files {
		shown += len(f.Added) + len(f.Removed)
		for _, l := range slices.Concat(f.Added, f.Removed) {
			if len(l) > lineBytes || !utf8.ValidString(l) {
				t.Errorf("line of %d bytes, valid %v", len(l), utf8.ValidString(l))
			}
		}
	}
	if shown != runLines {
		t.Errorf("%d lines shown, want %d", shown, runLines)
	}
	if m := files[0]; len(m.Added) != 120 || len(m.Removed) != 30 || m.More != 5 || m.Added[0] != strings.Repeat("a", 399) {
		t.Errorf("MEMORY.md: +%d -%d more %d, first %d bytes", len(m.Added), len(m.Removed), m.More, len(m.Added[0]))
	}
	if b := files[1]; len(b.Added) != 50 || b.More != 30 {
		t.Errorf("bakery: +%d more %d", len(b.Added), b.More)
	}
	if j := files[2]; len(j.Added) != 0 || j.More != 10 {
		t.Errorf("journal: +%d more %d", len(j.Added), j.More)
	}
}
