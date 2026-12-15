package assistant

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// putHome writes the rig's home file name (a path in the home) whole.
func putHome(t *testing.T, r *rig, name, text string) {
	t.Helper()
	file := filepath.Join(r.dir, homeDir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// dreamed sets how much of each day file the last dream took.
func dreamed(t *testing.T, r *rig, took map[string]int64) {
	t.Helper()
	if err := r.s.update(func(st *state) { st.Dreamed = took }); err != nil {
		t.Fatal(err)
	}
}

// names are the day files of days.
func names(days []dreamDay) []string {
	var out []string
	for _, d := range days {
		out = append(out, d.name)
	}
	return out
}

// A scheduled dream takes past days' files that grew, oldest first;
// Dream now takes today's too; nothing past today, nothing that didn't
// grow, and nothing while the assistant is off.
func TestDreamDays(t *testing.T) {
	r := newRig(t) // today is 2026-12-14
	if r.s.Dreamable(true) {
		t.Error("dreamable before Turn on")
	}
	r.on(t, "")
	if r.s.Dreamable(true) {
		t.Error("dreamable with no day files")
	}
	putHome(t, r, "chat/2026-12-11.md", "## 21:02 User\nAll done.\n\n")
	putHome(t, r, "chat/2026-12-12.md", "## 08:00 User\nOrder rye.\n\n")
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
	putHome(t, r, "chat/2026-12-14.md", "## 09:00 User\nMorning.\n\n")
	putHome(t, r, "chat/2026-12-15.md", "## 00:01 User\nFrom a clock ahead.\n\n")
	putHome(t, r, "chat/notes.md", "not a day file\n")
	dreamed(t, r, map[string]int64{"chat/2026-12-11.md": 25, "chat/2026-12-12.md": 10})

	days, err := r.s.dreamDays(false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(days), []string{"chat/2026-12-12.md", "chat/2026-12-13.md"}; !slices.Equal(got, want) {
		t.Errorf("past days: %v, want %v", got, want)
	}
	if days[0].from != 10 || days[0].to != 26 || days[1].from != 0 {
		t.Errorf("offsets: %+v", days)
	}
	days, err = r.s.dreamDays(true)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(days), []string{"chat/2026-12-12.md", "chat/2026-12-13.md", "chat/2026-12-14.md"}; !slices.Equal(got, want) {
		t.Errorf("with today: %v, want %v", got, want)
	}

	dreamed(t, r, map[string]int64{"chat/2026-12-11.md": 25, "chat/2026-12-12.md": 26, "chat/2026-12-13.md": 32})
	if r.s.Dreamable(false) {
		t.Error("dreamable with no past day grown")
	}
	if !r.s.Dreamable(true) {
		t.Error("today's file not dreamable with today")
	}
	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	if r.s.Dreamable(true) {
		t.Error("dreamable while off")
	}
}

// The dream's text names each day file, with the line its new part
// starts on for one dreamed before, then the user's rules or "(none)".
func TestDreamPrompt(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	putHome(t, r, "chat/2026-12-12.md", "## 08:00 User\nOrder rye.\n\n")
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n## 10:31 Assistant\nCalled.\n\n")
	dreamed(t, r, map[string]int64{"chat/2026-12-13.md": 32})
	days, err := r.s.dreamDays(false)
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := r.s.dreamPrompt(days)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "dream-none.md", []byte(text))

	putHome(t, r, "schedules/dream.md", "name: Dream\nwhen: daily 03:00\non: true\n---\n\nKeep recipes in memory/recipes.md.\nNever journal weekends.\n")
	text, _, err = r.s.dreamPrompt(days)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "dream-rules.md", []byte(text))

	putHome(t, r, "schedules/dream.md", "when: daily 03:00\n")
	if _, _, err := r.s.dreamPrompt(days); err == nil || !strings.Contains(err.Error(), "schedules/dream.md") {
		t.Errorf("a dream file that doesn't read: %v", err)
	}
	if err := os.Remove(filepath.Join(r.dir, homeDir, "schedules", "dream.md")); err != nil {
		t.Fatal(err)
	}
	if text, _, err := r.s.dreamPrompt(days); err != nil || !strings.HasSuffix(text, "\n(none)\n") {
		t.Errorf("a missing dream file: %v, %q", err, text[len(text)-20:])
	}
}

// The dream's step 4 adds only what the user said and ticks only what
// they said is done, whatever the list holds: it is never told to
// pick, merge, add follow-ups or first steps.
func TestTheDreamPicksNothing(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	putHome(t, r, todoFile, "# To do\n- [ ] Order rye flour (due 2026-12-16)\n- [ ] Call Ivy about the tasting (today: 2026-12-14)\n")
	text, _, err := r.s.dreamPrompt(nil)
	testcheck.NoErr(t, err)
	_, step, _ := strings.Cut(text, "4. To do.")
	step, _, _ = strings.Cut(step, "\n5. ")
	if !strings.Contains(step, "Add only what the user said") || !strings.Contains(step, "said it is done.\n   Move") {
		t.Errorf("step 4:\n%s", step)
	}
	for _, gone := range []string{"three", "{pick}", "pick", "Merge", "follow-up", "step:"} {
		if strings.Contains(step, gone) {
			t.Errorf("step 4 holds %q:\n%s", gone, step)
		}
	}
}

// The line a byte falls on counts from 1.
func TestLineAt(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	putHome(t, r, "chat/2026-12-13.md", "a\nbb\n\nccc\n")
	for off, want := range map[int64]int{0: 1, 1: 1, 2: 2, 5: 3, 6: 4, 10: 5} {
		if got, err := r.s.lineAt("chat/2026-12-13.md", off); err != nil || got != want {
			t.Errorf("lineAt(%d) = %d, %v; want %d", off, got, err, want)
		}
	}
}
