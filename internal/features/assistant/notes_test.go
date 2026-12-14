package assistant

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// note writes the home's file name with text, changed ago before the
// rig's clock.
func note(t *testing.T, r *rig, name, text string, ago time.Duration) {
	t.Helper()
	p := filepath.Join(r.s.homePath(), filepath.FromSlash(name))
	testcheck.Write(t, p, text)
	at := r.clock.now().Add(-ago)
	testcheck.NoErr(t, os.Chtimes(p, at, at))
}

// paths are the notes' paths, in order.
func paths(n model.Notes) []string {
	var out []string
	for _, x := range n.List {
		out = append(out, x.Path)
	}
	return out
}

// Notes lists notes/ at any depth, newest change first, each with its
// title (a Markdown file's first heading, an HTML page's <title>, none
// for another kind); the home's memory and Nushi's files are not notes.
func TestNotesNewestFirstWithTitles(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	note(t, r, "notes/1-1-ben.md", "---\ntags: [team]\n---\n\n# 1:1 with Ben\n\n## 2026-12-14\n- seed order\n", time.Hour)
	note(t, r, "notes/garden/beds.html", "<!doctype html><html><head><TITLE>\n  Raised beds &amp; paths </title></head></html>", time.Minute)
	note(t, r, "notes/plain.md", "```md\n# not a heading\n```\nno heading here\n", 3*time.Hour)
	note(t, r, "notes/seeds.csv", "name,count\nkale,4\n", 2*time.Hour)
	note(t, r, "memory/garden.md", "# Garden\n", 0)
	note(t, r, "journal/2026-12-13.md", "# Saturday\n", 0)

	got, err := r.s.Notes(0)
	testcheck.NoErr(t, err)
	want := []model.Note{
		{Path: "notes/garden/beds.html", Title: "Raised beds & paths"},
		{Path: "notes/1-1-ben.md", Title: "1:1 with Ben"},
		{Path: "notes/seeds.csv"},
		{Path: "notes/plain.md"},
	}
	if got.Total != len(want) || len(got.List) != len(want) {
		t.Fatalf("got %d of %d: %v", len(got.List), got.Total, paths(got))
	}
	for i, w := range want {
		g := got.List[i]
		if g.Path != w.Path || g.Title != w.Title || g.Changed.IsZero() {
			t.Errorf("note %d: %+v, want %+v", i, g, w)
		}
	}

	few, err := r.s.Notes(2)
	testcheck.NoErr(t, err)
	if strings.Join(paths(few), " ") != "notes/garden/beds.html notes/1-1-ben.md" || few.Total != 4 {
		t.Errorf("the newest 2: %v of %d", paths(few), few.Total)
	}
}

// A home with no notes/ has none, and so does one never made.
func TestNotesNone(t *testing.T) {
	r := newRig(t)
	got, err := r.s.Notes(0)
	if err != nil || len(got.List) != 0 || got.Total != 0 {
		t.Fatalf("before Turn on: %+v, %v", got, err)
	}
	r.on(t, "")
	got, err = r.s.Notes(0)
	if err != nil || len(got.List) != 0 || got.Total != 0 {
		t.Fatalf("no notes/: %+v, %v", got, err)
	}
}

// A held home is not read: Notes answers none while the home is partway
// through its move, and its notes again once it is not.
func TestNotesNoneWhileHeld(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	note(t, r, "notes/plan.md", "# Plan\n", time.Minute)
	in := r.s.home.Load()
	r.s.home.Store(&homeIn{path: in.path, held: "partway through its move"})
	got, err := r.s.Notes(0)
	if err != nil || len(got.List) != 0 || got.Total != 0 {
		t.Fatalf("while held: %+v, %v", got, err)
	}
	r.s.home.Store(in)
	got, err = r.s.Notes(0)
	if err != nil || got.Total != 1 {
		t.Fatalf("after: %+v, %v", got, err)
	}
}

// Nothing is listed or read through a link: notes/ that is a link, or a
// link to a file or a folder outside the home; nor a dot file or folder. A file a link was put in place of keeps no title.
func TestNotesNoLinksOut(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	outside := t.TempDir()
	testcheck.Write(t, filepath.Join(outside, "secret.md"), "# Secret\n")
	note(t, r, "notes/real.md", "# Real\n", time.Minute)
	note(t, r, "notes/.draft.md", "# Draft\n", 0)
	note(t, r, "notes/.cache/x.md", "# Cached\n", 0)
	notes := filepath.Join(r.s.homePath(), notesDir)
	testcheck.Link(t, filepath.Join(outside, "secret.md"), filepath.Join(notes, "linked.md"))
	testcheck.Link(t, outside, filepath.Join(notes, "out"))

	got, err := r.s.Notes(0)
	testcheck.NoErr(t, err)
	if strings.Join(paths(got), " ") != "notes/real.md" || got.Total != 1 || got.List[0].Title != "Real" {
		t.Fatalf("got %+v", got)
	}

	// notes/ itself a link out: no notes.
	testcheck.NoErr(t, os.RemoveAll(notes))
	testcheck.Link(t, outside, notes)
	got, err = r.s.Notes(0)
	if err != nil || got.Total != 0 {
		t.Fatalf("notes/ a link out: %+v, %v", got, err)
	}

	// A note swapped for a link after the listing keeps no title.
	testcheck.NoErr(t, os.Remove(notes))
	note(t, r, "notes/later.md", "# Later\n", 0)
	root, err := os.OpenRoot(r.s.homePath())
	testcheck.NoErr(t, err)
	defer root.Close() //nolint:errcheck // read-only
	testcheck.NoErr(t, os.Remove(filepath.Join(notes, "later.md")))
	testcheck.Link(t, filepath.Join(outside, "secret.md"), filepath.Join(notes, "later.md"))
	if title := noteTitle(root, "notes/later.md"); title != "" {
		t.Errorf("a link's title was read: %q", title)
	}
}

// A fifo among the notes is left out, and nothing waits on it.
func TestNotesNoFifo(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	note(t, r, "notes/real.md", "# Real\n", 0)
	testcheck.Fifo(t, filepath.Join(r.s.homePath(), notesDir, "pipe.md"))
	got, err := r.s.Notes(0)
	if err != nil || strings.Join(paths(got), " ") != "notes/real.md" || got.Total != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// The listing is bounded: at most maxNotes answered whatever is asked,
// at most maxNoteEntries entries looked at, folders at most maxNoteDepth
// deep, and a title read from the first titleBytes only, kept to
// titleRunes on one line.
func TestNotesBounded(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	for i := range maxNotes + 5 {
		note(t, r, fmt.Sprintf("notes/n%03d.md", i), "x\n", time.Duration(i)*time.Second)
	}
	got, err := r.s.Notes(maxNotes * 2)
	testcheck.NoErr(t, err)
	if len(got.List) != maxNotes || got.Total != maxNotes+5 || got.List[0].Path != "notes/n000.md" {
		t.Fatalf("got %d of %d, first %s", len(got.List), got.Total, got.List[0].Path)
	}

	deep := "notes/" + strings.Repeat("d/", maxNoteDepth+1)
	note(t, r, deep+"too-deep.md", "x\n", 0)
	note(t, r, "notes/"+strings.Repeat("d/", maxNoteDepth)+"deep-enough.md", "x\n", 0)
	got, err = r.s.Notes(1)
	testcheck.NoErr(t, err)
	if got.List[0].Path != "notes/"+strings.Repeat("d/", maxNoteDepth)+"deep-enough.md" || got.Total != maxNotes+6 {
		t.Errorf("deep: %v of %d", paths(got), got.Total)
	}

	note(t, r, "notes/late-heading.md", strings.Repeat("filler line\n", titleBytes/12+1)+"# Too late\n", 0)
	note(t, r, "notes/long.md", "# "+strings.Repeat("パン ", titleRunes)+"\n", 0)
	note(t, r, "notes/marks.md", "#   Seeds\u202e and\u0007 bulbs ##\n", 0)
	root, err := os.OpenRoot(r.s.homePath())
	testcheck.NoErr(t, err)
	defer root.Close() //nolint:errcheck // read-only
	if title := noteTitle(root, "notes/late-heading.md"); title != "" {
		t.Errorf("a heading past the first %d bytes: %q", titleBytes, title)
	}
	if title := noteTitle(root, "notes/long.md"); len([]rune(title)) > titleRunes || !strings.HasPrefix(title, "パン パン") {
		t.Errorf("a long title: %d runes, %q", len([]rune(title)), title)
	}
	if title := noteTitle(root, "notes/marks.md"); title != "Seeds and bulbs" {
		t.Errorf("marks: %q", title)
	}
}

// A notes/ with more entries than a listing looks at answers what it
// found, and counts no more than it looked at.
func TestNotesEntryCap(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	dir := filepath.Join(r.s.homePath(), notesDir)
	testcheck.NoErr(t, os.MkdirAll(dir, 0o700))
	for i := range maxNoteEntries + 50 {
		testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, fmt.Sprintf("n%04d.md", i)), nil, 0o600))
	}
	got, err := r.s.Notes(0)
	testcheck.NoErr(t, err)
	if got.Total != maxNoteEntries || len(got.List) != maxNotes {
		t.Errorf("got %d of %d", len(got.List), got.Total)
	}
}
