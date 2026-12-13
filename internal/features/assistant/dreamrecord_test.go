package assistant

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/gitstore"
)

// Every turn of one dream run records the same run id; the next run,
// even at the same instant, gets another.
func TestDreamRunSharesOneID(t *testing.T) {
	r, _, _ := dreamRig(t, func(context.Context, string) (string, error) { return "Done.", nil })
	for day := 8; day <= 13; day++ {
		putHome(t, r, fmt.Sprintf("chat/2026-12-%02d.md", day), "## 09:00 User\nHello.\n\n")
	}
	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	putHome(t, r, "chat/2026-12-13.md", "## 09:00 User\nHello.\n\n## 09:30 User\nAgain.\n\n")
	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	dreams := readDreamsOf(t, r)
	if len(dreams) != 3 {
		t.Fatalf("%d records, want 3", len(dreams))
	}
	first, second := dreams[0].Run, dreams[2].Run
	if first == "" || dreams[1].Run != first {
		t.Errorf("the first run's turns: %q and %q", first, dreams[1].Run)
	}
	if second == "" || second == first {
		t.Errorf("the second run's id %q, the first's %q", second, first)
	}
}

// storeGit is git on a real store in the test's temp folder, as the
// daemon wires it.
type storeGit struct{}

func (storeGit) Available(ctx context.Context) error { return gitstore.Available(ctx) }

func (storeGit) Open(ctx context.Context, gitDir, tree string, exclude []string) (History, error) {
	return gitstore.Open(ctx, gitDir, tree, exclude)
}

// storeRig is a rig turned on with a real git store, whose chats run
// hidden turns with run; today is 2026-12-14.
func storeRig(t *testing.T, run func(ctx context.Context, text string) (string, error)) *rig {
	t.Helper()
	r := newRig(t)
	r.s.chats, r.s.git = &hiddenChats{fakeChats: r.chats, run: run}, storeGit{}
	r.on(t, "")
	return r
}

// storeOf is the rig's open store.
func storeOf(t *testing.T, r *rig) History {
	t.Helper()
	r.s.homeMu.Lock()
	defer r.s.homeMu.Unlock()
	h, err := r.s.historyLocked(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// removeHome removes the rig's home file name.
func removeHome(t *testing.T, r *rig, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(r.dir, homeDir, filepath.FromSlash(name))); err != nil {
		t.Fatal(err)
	}
}

// memoryBefore is MEMORY.md before the tests' dreams.
const memoryBefore = "# Memory\n\n- Mika likes rye.\n- Ben calls on Fridays.\n"

// A dream's record counts the lines it added and removed outside chat/,
// and the lines the tracked files but chat/'s held before it; Nushi's
// appends to a day file while it runs change neither the counts nor
// ChatChanged. It keeps its days and its rules' hash.
func TestDreamRecordCountsItsChange(t *testing.T) {
	var r *rig
	r = storeRig(t, func(context.Context, string) (string, error) {
		putHome(t, r, "MEMORY.md", "# Memory\n\n- Mika likes rye bread.\n- Ben calls on Fridays.\n- Cai owns the mill.\n")
		// Nushi writes a turn that ended meanwhile to today's day file.
		putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n## 23:59 User\nLate.\n\n## 23:59 Assistant\nNoted.\n\n")
		return "Added 1 line, changed 1.", nil
	})
	putHome(t, r, "MEMORY.md", memoryBefore)
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	dreams := readDreamsOf(t, r)
	if len(dreams) != 1 {
		t.Fatalf("dreams.json %+v", dreams)
	}
	d := dreams[0]
	if !d.Counted || d.Added != 2 || d.Removed != 1 || d.ChatChanged {
		t.Errorf("counted %v, +%d -%d, chat changed %v; want true, +2 -1, false", d.Counted, d.Added, d.Removed, d.ChatChanged)
	}
	h := storeOf(t, r)
	before, err := h.Lines(t.Context(), d.Before, chatDir)
	if err != nil {
		t.Fatal(err)
	}
	withChat, err := h.Lines(t.Context(), d.Before)
	if err != nil {
		t.Fatal(err)
	}
	if d.TrackedBefore != before || before == 0 || withChat <= before {
		t.Errorf("tracked before %d, want %d (with chat/ %d)", d.TrackedBefore, before, withChat)
	}
	if len(d.Days) != 1 || d.Days[0] != "2026-12-13" || !strings.HasPrefix(d.RulesHash, "sha256:") {
		t.Errorf("days %v, rules hash %q", d.Days, d.RulesHash)
	}
}

// A dream that edits a chat/ file in place, or removes one, sets
// ChatChanged, and its lines are not counted; one that only adds a new
// day file doesn't.
func TestDreamRecordChatChanged(t *testing.T) {
	for _, c := range []struct {
		name string
		// file is what the dream writes, text its new content ("" removes it).
		file, text string
		want       bool
	}{
		{"edited in place", "chat/2026-12-13.md", "## 10:30 User\nCalled the mill.\n\n", true},
		{"removed", "chat/2026-12-13.md", "", true},
		{"a new day file", "chat/2026-12-14.md", "## 00:10 User\nStill up.\n\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var r *rig
			r = storeRig(t, func(context.Context, string) (string, error) {
				if c.text == "" {
					removeHome(t, r, c.file)
				} else {
					putHome(t, r, c.file, c.text)
				}
				return "Done.", nil
			})
			putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
			if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
				t.Fatal(err)
			}
			dreams := readDreamsOf(t, r)
			if len(dreams) != 1 {
				t.Fatalf("dreams.json %+v", dreams)
			}
			if d := dreams[0]; !d.Counted || d.ChatChanged != c.want || d.Added != 0 || d.Removed != 0 {
				t.Errorf("counted %v, chat changed %v (want %v), +%d -%d", d.Counted, d.ChatChanged, c.want, d.Added, d.Removed)
			}
		})
	}
}

// The rules' hash follows dream.md's rules: the same rules give the same
// hash, other rules another.
func TestDreamRecordRulesHash(t *testing.T) {
	r, _, _ := dreamRig(t, func(context.Context, string) (string, error) { return "Done.", nil })
	dream := func(rules string) string {
		t.Helper()
		putHome(t, r, "schedules/dream.md", "name: Dream\nwhen: daily 03:00\non: true\n---\n"+rules)
		putHome(t, r, "chat/2026-12-13.md", strings.Repeat("## 10:30 User\nHello.\n\n", len(readDreamsOf(t, r))+1))
		if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
			t.Fatal(err)
		}
		dreams := readDreamsOf(t, r)
		return dreams[len(dreams)-1].RulesHash
	}
	none, again, rules := dream(""), dream(""), dream("Keep recipes in memory/recipes.md.\n")
	if none == "" || none != again || rules == none {
		t.Errorf("hashes %q, %q, %q", none, again, rules)
	}
}
