package assistant

import (
	"cmp"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/regularfile"
)

// The notes the assistant writes for the user (meeting notes, a page
// that tracks something) go in its home's notes/ folder, at any depth,
// and Today's Notes lists them (ADR 0168's amendment of 2026-12-14).
// Only notes/: the rest of the home is memory and Nushi's own files,
// which the Memory page and Schedules show.
const notesDir = "notes"

// A listing's limits: at most maxNotes notes answered, maxNoteEntries
// entries (files and folders) looked at in all, folders at most
// maxNoteDepth below notes/, and of each note answered its first
// titleBytes read for its title, kept to titleRunes.
const (
	maxNotes       = 100
	maxNoteEntries = 2000
	maxNoteDepth   = 8
	titleBytes     = 4 << 10
	titleRunes     = 120
)

// Notes are the newest limit notes (at most maxNotes; 0 is maxNotes) of
// the home's notes/, newest change first, each with its title, and how
// many there are. Only regular files count: a link, a fifo or a dot file
// or folder is left out, and nothing is read through a link (os.Root
// keeps every read in the home). A missing home or notes/ has none, and
// so does a held one (State's Problem says why): nothing reads a home
// partway through its move.
func (s *Service) Notes(limit int) (model.Notes, error) {
	if limit <= 0 || limit > maxNotes {
		limit = maxNotes
	}
	root, err := s.openHome()
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errHeld) {
		return model.Notes{}, nil
	}
	if err != nil {
		return model.Notes{}, fmt.Errorf("opening the assistant's home: %w", err)
	}
	defer root.Close() //nolint:errcheck // read-only
	fi, err := root.Lstat(notesDir)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !fi.IsDir() {
		return model.Notes{}, nil // none yet, or not a folder of the home's own
	}
	if err != nil {
		return model.Notes{}, fmt.Errorf("reading the home's notes/: %w", err)
	}
	all, err := walkNotes(root)
	if err != nil {
		return model.Notes{}, err
	}
	slices.SortFunc(all, func(a, b model.Note) int {
		if c := b.Changed.Compare(a.Changed); c != 0 {
			return c
		}
		return cmp.Compare(a.Path, b.Path)
	})
	list := all[:min(limit, len(all))]
	for i := range list {
		list[i].Title = noteTitle(root, list[i].Path)
	}
	return model.Notes{List: slices.Clip(list), Total: len(all)}, nil
}

// walkNotes are notes/'s regular files, not in order, their titles not
// read: at most maxNoteEntries entries looked at, folders maxNoteDepth
// deep. A folder below notes/ that can't be read is left out.
func walkNotes(root *os.Root) ([]model.Note, error) {
	type folder struct {
		name  string
		depth int
	}
	var notes []model.Note
	left := maxNoteEntries
	queue := []folder{{notesDir, 0}}
	for len(queue) > 0 && left > 0 {
		dir := queue[0]
		queue = queue[1:]
		entries, err := readSome(root, dir.name, left)
		if err != nil {
			if dir.name == notesDir {
				return nil, fmt.Errorf("reading the home's notes/: %w", err)
			}
			slog.Warn("a folder of the assistant's notes didn't read", "err", err)
			continue
		}
		left -= len(entries)
		for _, e := range entries {
			name := path.Join(dir.name, e.Name())
			switch {
			case strings.HasPrefix(e.Name(), "."):
			case e.IsDir():
				if dir.depth < maxNoteDepth {
					queue = append(queue, folder{name, dir.depth + 1})
				}
			case e.Type().IsRegular():
				if info, err := e.Info(); err == nil {
					notes = append(notes, model.Note{Path: name, Changed: info.ModTime()})
				}
			}
		}
	}
	return notes, nil
}

// readSome is at most n of folder dir's entries, in the order the system
// gives them: a folder of a million files is never read whole.
func readSome(root *os.Root, dir string, n int) ([]fs.DirEntry, error) {
	f, err := root.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	entries, err := f.ReadDir(n)
	if errors.Is(err, io.EOF) {
		return nil, nil
	}
	return entries, err
}

// Titles as notes write them: a Markdown heading's text, its closing #s
// left out; an HTML page's <title>.
var (
	mdHeading = regexp.MustCompile(`^ {0,3}#{1,6}[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
	htmlTitle = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title\s*>`)
)

// noteTitle is the title in the first titleBytes of the note at name: a
// Markdown file's first heading outside a fence and a front matter, an
// HTML page's <title>; "" for none, another kind of file, or one that
// can't be read (a link put in its place is not followed).
func noteTitle(root *os.Root, name string) string {
	ext := strings.ToLower(path.Ext(name))
	if ext != ".md" && ext != ".markdown" && ext != ".html" && ext != ".htm" {
		return ""
	}
	f, _, err := regularfile.OpenIn(root, name, false)
	if err != nil {
		return ""
	}
	defer f.Close() //nolint:errcheck // read-only
	head, err := io.ReadAll(io.LimitReader(f, titleBytes))
	if err != nil {
		return ""
	}
	if ext == ".html" || ext == ".htm" {
		if m := htmlTitle.FindSubmatch(head); m != nil {
			return cleanTitle(html.UnescapeString(string(m[1])))
		}
		return ""
	}
	return cleanTitle(markdownTitle(string(head)))
}

// markdownTitle is the first heading of text, past a front matter and
// outside fenced code; "" for none.
func markdownTitle(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				lines = lines[i+1:]
				break
			}
		}
	}
	fence := ""
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimLeft(line, " ")
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:3]
			continue
		}
		if m := mdHeading.FindStringSubmatch(line); len(m) == 2 && strings.TrimSpace(m[1]) != "" {
			return m[1]
		}
	}
	return ""
}

// cleanTitle is t on one line: its invalid bytes and control and format
// characters (a bidi mark among them) left out, its spaces folded, cut
// to titleRunes, never inside a character.
func cleanTitle(t string) string {
	t = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(t, ""))
	t = strings.Join(strings.Fields(t), " ")
	if utf8.RuneCountInString(t) <= titleRunes {
		return t
	}
	return strings.TrimSpace(string([]rune(t)[:titleRunes]))
}
