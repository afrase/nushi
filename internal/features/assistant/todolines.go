package assistant

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// The line edits of TODO.md's changes: each records what it changed, so
// an Undo can find the lines again and put them back (undoEdits).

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

// nearestLine is the line equal to text nearest line i (of the items
// only, an item's line as listed); ok is false for none, or two as near.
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
			if listedLine(it.Line, text) {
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

// listedLine says line, as the file holds it, is the line listed: the
// API mends what isn't valid UTF-8 in what it sends (U+FFFD for each
// bad byte run), so a hand-written line holding such bytes comes back
// mended.
func listedLine(line, listed string) bool {
	return line == listed || !utf8.ValidString(line) && strings.ToValidUTF8(line, "\uFFFD") == listed
}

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
// file is the one listed; else the same line nearest where it was, when
// the listing held it once; else the one item with the same note, while
// it is open (done, for an untick). ok is false when it can't be told:
// gone, or two as near.
func (d *todoDoc) locate(ref todoRef, untick bool) (todoItem, bool) {
	if d.version == ref.version && ref.index >= 0 && ref.index < len(d.lines) && listedLine(d.lines[ref.index].text, ref.line) {
		if it, ok := d.itemAt(ref.index); ok {
			return it, true
		}
	}
	if i, ok := d.nearestLine(ref.line, ref.index, true); ok && !ref.twin {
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
