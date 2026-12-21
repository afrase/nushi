package assistant

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// Nushi's writes to TODO.md change one line at a time and keep every
// other byte. The agent and the user's editor write the file too, so a
// change names the line as it was listed and is applied where that line
// is now (locate), and the file is read again just before the write:
// when it changed meanwhile, the change starts over from the new read.

// maxUndos are the changes an Undo can step back, newest kept.
const maxUndos = 50

// todoMemory is what the service keeps of the list in memory, under mu:
// the changes an Undo can step back, and the file as the checks last
// saw it.
type todoMemory struct {
	mu     sync.Mutex
	undos  []todoUndo
	seq    int
	prefix string
	seen   todoSeen
	// day is the list's day as the checks last saw it; "" before the
	// first.
	day string
	// listed are the versions listed last, newest last, each with its
	// item lines that it held more than once (twinsOf).
	listed []listedVersion
	// hook, nil but in tests, runs between a write's read and its read
	// again, as the agent's write would land.
	hook func()
}

// todoSeen is TODO.md as last seen: its size and change time, read
// cheaply each check, and its hash, read only when they moved.
type todoSeen struct {
	size  int64
	mtime time.Time
	hash  string
}

// todoUndo is one change's lines, for its Undo.
type todoUndo struct {
	id    string
	edits []lineEdit
}

// lineEdit is one line's change: before (none when added) at from, after
// (none when removed) at to; moved says it went elsewhere, and above is
// the line that was above it, where an Undo puts it back. blank is the
// side (-1 above, 1 below) of the blank line an added heading brought,
// which its Undo takes away with it.
type lineEdit struct {
	before, after       string
	hasBefore, hasAfter bool
	moved, hasAbove     bool
	from, to            int
	above               string
	blank               int
}

// todoRef names an item as a listing showed it; twin says that listing
// held another item of the same line (refFor).
type todoRef struct {
	version string
	index   int
	line    string
	twin    bool
}

// maxListed are the listed versions the service keeps its twins of.
const maxListed = 16

// listedVersion is a listed version and the item lines it held twice.
type listedVersion struct {
	version string
	twins   map[string]bool
}

// sawListed keeps the twins of d, as it was listed.
func (s *Service) sawListed(d *todoDoc) {
	s.todo.mu.Lock()
	defer s.todo.mu.Unlock()
	if slices.ContainsFunc(s.todo.listed, func(l listedVersion) bool { return l.version == d.version }) {
		return
	}
	seen, twins := map[string]bool{}, map[string]bool{}
	for _, it := range d.items {
		line := strings.ToValidUTF8(it.Line, "\uFFFD") // as listed (listedLine)
		twins[line] = twins[line] || seen[line]
		seen[line] = true
	}
	s.todo.listed = append(s.todo.listed, listedVersion{version: d.version, twins: twins})
	if n := len(s.todo.listed); n > maxListed {
		s.todo.listed = slices.Delete(s.todo.listed, 0, n-maxListed)
	}
}

// refFor is the ref of the item listed at index as line in version. Two
// changes sent from one listing to one of two equal lines (a double
// press, the page and Today's card at once) must not reach both: the
// first moves its line, and the second, finding the file changed, would
// take the other as the nearest. So a ref whose listing held its line
// twice is never found by its nearest line. A version not kept (the
// daemon started since) has twins unknown and is found as before.
func (s *Service) refFor(version string, index int, line string) todoRef {
	ref := todoRef{version: version, index: index, line: line}
	s.todo.mu.Lock()
	defer s.todo.mu.Unlock()
	for _, l := range s.todo.listed {
		if l.version == version {
			ref.twin = l.twins[line]
		}
	}
	return ref
}

// todoEdit changes a list read on day: the lines it changed, or why it
// was refused, or changed when its item can't be found.
type todoEdit func(d *todoDoc, day string) (edits []lineEdit, refused string, changed bool)

// todoWrite is what a write did.
type todoWrite struct {
	// undo is the change's id; to the line its last edit wrote.
	undo string
	to   int
	// refused and changed are an edit's refusal.
	refused string
	changed bool
	// edits are the lines it changed, as the file now has them.
	edits []lineEdit
}

// todoDreaming refuses a change to the list while the dream runs: it
// would land in the dream's commit, and Undo last dream would take it
// back with the dream's own changes.
const todoDreaming = "The consolidation is running. Try again when it ends."

// writeTodo applies edit to TODO.md under the home lock and writes the
// file when it changed something, kept for an Undo when keep says so.
// The file is read again before the write: when the agent or an editor
// wrote it meanwhile, edit runs again on the new read, three times at
// most, then the change is refused as changed. A change that would write
// while the dream runs is refused (todoDreaming); one that writes
// nothing (a duplicate, a note there already) is answered as ever. A
// write publishes TodoChanged.
func (s *Service) writeTodo(edit todoEdit, keep bool) (todoWrite, error) {
	w, wrote, err := s.writeTodoLocked(edit, keep)
	if wrote {
		s.publish(model.Event{TodoChanged: true})
	}
	return w, err
}

func (s *Service) writeTodoLocked(edit todoEdit, keep bool) (w todoWrite, wrote bool, err error) {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	for range 3 {
		data, err := s.readHome(todoFile)
		if err != nil {
			return todoWrite{}, false, err
		}
		d := parseTodo(data)
		edits, refused, changed := edit(d, s.todoDay())
		if refused != "" || changed || len(edits) == 0 {
			return todoWrite{refused: refused, changed: changed}, false, nil
		}
		if s.dreamRuns() {
			return todoWrite{refused: todoDreaming}, false, nil
		}
		edits = append(d.headEdits, edits...) // undone last
		s.todo.mu.Lock()
		hook := s.todo.hook
		s.todo.mu.Unlock()
		if hook != nil {
			hook()
		}
		again, err := s.readHome(todoFile)
		if err != nil {
			return todoWrite{}, false, err
		}
		if !bytes.Equal(again, data) {
			continue
		}
		for _, f := range d.files {
			if err := s.writeHomeLocked(f.name, f.data); err != nil {
				return todoWrite{}, false, fmt.Errorf("writing %s: %w", f.name, err)
			}
		}
		out := d.bytes()
		if err := s.writeHomeLocked(todoFile, out); err != nil {
			return todoWrite{}, false, fmt.Errorf("writing TODO.md: %w", err)
		}
		s.sawTodoLocked(out)
		w = todoWrite{to: edits[len(edits)-1].to, edits: edits}
		if keep {
			w.undo = s.keepUndo(edits)
		}
		return w, true, nil
	}
	return todoWrite{changed: true}, false, nil
}

// keepUndo keeps edits for an Undo, under a new id.
func (s *Service) keepUndo(edits []lineEdit) string {
	s.todo.mu.Lock()
	defer s.todo.mu.Unlock()
	if s.todo.prefix == "" {
		b := make([]byte, 4)
		_, _ = rand.Read(b) // never fails (crypto/rand)
		s.todo.prefix = hex.EncodeToString(b)
	}
	s.todo.seq++
	id := s.todo.prefix + "-" + strconv.Itoa(s.todo.seq)
	s.todo.undos = append(s.todo.undos, todoUndo{id: id, edits: edits})
	if n := len(s.todo.undos); n > maxUndos {
		s.todo.undos = slices.Delete(s.todo.undos, 0, n-maxUndos)
	}
	return id
}

// undoTodo steps back the change id: refused as changed when it is not
// kept (the daemon started since) or its lines can't be found as it left
// them.
func (s *Service) undoTodo(id string) (todoWrite, error) {
	s.todo.mu.Lock()
	i := slices.IndexFunc(s.todo.undos, func(u todoUndo) bool { return u.id == id })
	var edits []lineEdit
	if i >= 0 {
		edits = s.todo.undos[i].edits
	}
	s.todo.mu.Unlock()
	if i < 0 {
		return todoWrite{changed: true}, nil
	}
	w, err := s.writeTodo(func(d *todoDoc, _ string) ([]lineEdit, string, bool) {
		if !d.undoEdits(edits) {
			return nil, "", true
		}
		return []lineEdit{{}}, "", false // the write's own lines are not undone again
	}, false)
	if err == nil && !w.changed && w.refused == "" {
		w.edits = inverted(edits)
		s.todo.mu.Lock()
		s.todo.undos = slices.DeleteFunc(s.todo.undos, func(u todoUndo) bool { return u.id == id })
		s.todo.mu.Unlock()
	}
	return w, err
}

// inverted are edits as their Undo changed the lines: each line's before
// and after swapped.
func inverted(edits []lineEdit) []lineEdit {
	out := make([]lineEdit, 0, len(edits))
	for _, e := range slices.Backward(edits) {
		e.before, e.after = e.after, e.before
		e.hasBefore, e.hasAfter = e.hasAfter, e.hasBefore
		e.from, e.to = e.to, e.from
		out = append(out, e)
	}
	return out
}
