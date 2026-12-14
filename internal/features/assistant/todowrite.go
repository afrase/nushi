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

// todoRef names an item as a listing showed it.
type todoRef struct {
	version string
	index   int
	line    string
}

// set changes line i's text.
func (d *todoDoc) set(i int, text string) {
	d.lines[i].text = text
	d.index()
}

// remove removes line i; a last line without an ending leaves the one
// before it without one.
func (d *todoDoc) remove(i int) {
	if i == len(d.lines)-1 && d.lines[i].eol == "" && i > 0 {
		d.lines[i-1].eol = ""
	}
	d.lines = slices.Delete(d.lines, i, i+1)
	d.index()
}

// insert puts text in as line i. A line put after a last line without an
// ending takes over its lack of one.
func (d *todoDoc) insert(i int, text string) {
	l := todoLine{text: text, eol: d.eol}
	if i == len(d.lines) && i > 0 && d.lines[i-1].eol == "" {
		d.lines[i-1].eol, l.eol = d.eol, ""
	}
	d.lines = slices.Insert(d.lines, i, l)
	d.index()
}

// replace changes line i to text in place.
func (d *todoDoc) replace(i int, text string) lineEdit {
	e := lineEdit{before: d.lines[i].text, after: text, hasBefore: true, hasAfter: true, from: i, to: i}
	d.set(i, text)
	return e
}

// move takes line i out and puts text in where to says, asked once the
// line is out.
func (d *todoDoc) move(i int, text string, to func() int) lineEdit {
	e := d.removeAt(i)
	j := to()
	d.insert(j, text)
	e.after, e.hasAfter, e.moved, e.to = text, true, true, j
	return e
}

// removeAt removes line i.
func (d *todoDoc) removeAt(i int) lineEdit {
	e := lineEdit{before: d.lines[i].text, hasBefore: true, from: i}
	if i > 0 {
		e.above, e.hasAbove = d.lines[i-1].text, true
	}
	d.remove(i)
	return e
}

// add puts text in where at says.
func (d *todoDoc) add(at int, text string) lineEdit {
	d.insert(at, text)
	return lineEdit{after: text, hasAfter: true, to: at}
}

// sectionEnd is the line after section heading h's part: the next of
// the list's headings, or the end.
func (d *todoDoc) sectionEnd(h int) int {
	for _, i := range d.headLines {
		if i > h {
			return i
		}
	}
	return len(d.lines)
}

// endOf is where a line goes at the end of section sec: after its last
// line that isn't blank, its heading added when missing.
func (d *todoDoc) endOf(sec string) int {
	h := d.ensureHead(sec)
	p := h + 1
	for i := h + 1; i < d.sectionEnd(h); i++ {
		if strings.TrimSpace(d.lines[i].text) != "" {
			p = i + 1
		}
	}
	return p
}

// ensureHead is section sec's heading line, added when missing: "# To
// do" at the top, "## Someday" right before "## Done" (or at the end),
// "## Done" at the end.
func (d *todoDoc) ensureHead(sec string) int {
	if h, ok := d.heads[sec]; ok {
		return h
	}
	switch sec {
	case secTodo:
		d.insert(0, "# To do")
		d.headEdits = append(d.headEdits, lineEdit{after: "# To do", hasAfter: true})
		return 0
	case secSomeday:
		if h, ok := d.heads[secDone]; ok {
			d.insert(h, "")
			d.insert(h, "## Someday")
			d.headEdits = append(d.headEdits, lineEdit{after: "## Someday", hasAfter: true, to: h, blank: 1})
			return h
		}
		return d.appendHead("## Someday")
	default:
		return d.appendHead("## Done")
	}
}

// appendHead adds heading at the end, after a blank line.
func (d *todoDoc) appendHead(heading string) int {
	e := lineEdit{after: heading, hasAfter: true}
	if n := len(d.lines); n > 0 && strings.TrimSpace(d.lines[n-1].text) != "" {
		d.insert(n, "")
		e.blank = -1
	}
	d.insert(len(d.lines), heading)
	e.to = len(d.lines) - 1
	d.headEdits = append(d.headEdits, e)
	return e.to
}

// nearestLine is the line equal to text nearest line i; ok is false for
// none, or two as near.
func (d *todoDoc) nearestLine(text string, i int, itemsOnly bool) (int, bool) {
	best, tie := -1, false
	consider := func(j int) {
		switch {
		case best < 0 || abs(j-i) < abs(best-i):
			best, tie = j, false
		case abs(j-i) == abs(best-i):
			tie = true
		}
	}
	if itemsOnly {
		for _, it := range d.items {
			if it.Line == text {
				consider(it.Index)
			}
		}
	} else {
		for j, l := range d.lines {
			if l.text == text {
				consider(j)
			}
		}
	}
	return best, best >= 0 && !tie
}

func abs(n int) int { return max(n, -n) }

// itemAt is the item of line i.
func (d *todoDoc) itemAt(i int) (todoItem, bool) {
	for _, it := range d.items {
		if it.Index == i {
			return it, true
		}
	}
	return todoItem{}, false
}

// locate is the item ref names, as the file stands: its line when the
// file is the one listed; else the same line nearest where it was; else
// the one item with the same note, while it is open (done, for an
// untick). ok is false when it can't be told: gone, or two as near.
func (d *todoDoc) locate(ref todoRef, untick bool) (todoItem, bool) {
	if d.version == ref.version && ref.index >= 0 && ref.index < len(d.lines) && d.lines[ref.index].text == ref.line {
		if it, ok := d.itemAt(ref.index); ok {
			return it, true
		}
	}
	if i, ok := d.nearestLine(ref.line, ref.index, true); ok {
		return d.itemAt(i)
	}
	was, ok := readItem(ref.line)
	if !ok || was.Keys.Note == "" {
		return todoItem{}, false
	}
	var found []todoItem
	for _, it := range d.items {
		if it.Keys.Note == was.Keys.Note {
			found = append(found, it)
		}
	}
	if len(found) != 1 || found[0].Done != untick {
		return todoItem{}, false
	}
	return found[0], true
}

// undoEdits steps edits back, newest first; false when a line they
// wrote can't be found as it was.
func (d *todoDoc) undoEdits(edits []lineEdit) bool {
	for _, e := range slices.Backward(edits) {
		if e.hasAfter {
			j, ok := d.nearestLine(e.after, e.to, false)
			if !ok {
				return false
			}
			if e.hasBefore && !e.moved {
				d.set(j, e.before)
				continue
			}
			d.remove(j)
			if k := j + min(e.blank, 0); e.blank != 0 && k >= 0 && k < len(d.lines) && strings.TrimSpace(d.lines[k].text) == "" {
				d.remove(k)
			}
		}
		if e.hasBefore {
			d.insert(d.placeBack(e), e.before)
		}
	}
	return true
}

// placeBack is where an Undo puts e's line back: after the line that was
// above it, nearest where it was; else where it was, as far as the file
// reaches.
func (d *todoDoc) placeBack(e lineEdit) int {
	if !e.hasAbove {
		return 0
	}
	if j, ok := d.nearestLine(e.above, e.from-1, false); ok {
		return j + 1
	}
	return min(max(e.from, 0), len(d.lines))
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
}

// writeTodo applies edit to TODO.md under the home lock and writes the
// file when it changed something, kept for an Undo when keep says so.
// The file is read again before the write: when the agent or an editor
// wrote it meanwhile, edit runs again on the new read, three times at
// most, then the change is refused as changed. A write publishes
// TodoChanged.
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
		w = todoWrite{to: edits[len(edits)-1].to}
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
	if err == nil && !w.changed {
		s.todo.mu.Lock()
		s.todo.undos = slices.DeleteFunc(s.todo.undos, func(u todoUndo) bool { return u.id == id })
		s.todo.mu.Unlock()
	}
	return w, err
}
