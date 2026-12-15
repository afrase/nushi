package assistant

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/afrase/nushi/internal/model"
)

// TodoList is the list as the To do page shows it: every item in its group,
// in the page's order, with what its note and the chats add. A held home
// answers no items and its problem; a home that can't be read, an error.
func (s *Service) TodoList() (model.TodoList, error) {
	if !s.current().On {
		return model.TodoList{}, errTodoOff
	}
	data, err := s.readHome(todoFile)
	if errors.Is(err, errHeld) {
		return model.TodoList{Problem: s.home.Load().held}, nil
	}
	if err != nil {
		return model.TodoList{}, fmt.Errorf("reading TODO.md: %w", err)
	}
	d, day := parseTodo(data), s.todoDay()
	s.sawListed(d)
	list := model.TodoList{Version: d.version, Day: day, Entries: todoEntries(d, day)}
	s.addNotes(list.Entries)
	s.addProjects(list.Entries)
	s.addFocus(list.Entries)
	return list, nil
}

// addFocus fills each entry's focus chat: the one open beside the
// assistant's chat on its note, as the events last showed it, and its
// newest archived one.
func (s *Service) addFocus(entries []model.TodoEntry) {
	if !slices.ContainsFunc(entries, func(e model.TodoEntry) bool { return e.Note != "" }) {
		return
	}
	w := s.watch.Load()
	archived := s.chats.ArchivedFocus(s.current().Chat)
	for i := range entries {
		e := &entries[i]
		if e.Note == "" {
			continue
		}
		if e.Note == w.focusNote {
			e.FocusChat = w.focus
		}
		e.ArchivedFocus = archived[e.Note]
	}
}

// todoEntries are d's items as entries, grouped and in the page's
// order: Next, Waiting and Later (Someday) each by due date, soonest
// first (the overdue lead), then the undated by their from date, oldest
// first, then in file order; Done the newest done first.
func todoEntries(d *todoDoc, day string) []model.TodoEntry {
	entries := make([]model.TodoEntry, 0, len(d.items))
	for _, it := range d.items {
		k := it.Keys
		e := model.TodoEntry{Index: it.Index, Line: it.Line, Text: it.Text, Done: it.Done, Due: k.Due, From: k.From,
			Project: k.Project, Waiting: k.Waiting, Note: k.Note, DoneOn: k.Done, Someday: it.Section == secSomeday,
			Overdue: !it.Done && isDate(k.Due) && k.Due < day}
		e.FromTitle = parseFrom(k.From).title
		switch {
		case it.Done:
			e.Group = model.TodoDone
		case e.Someday:
			e.Group = model.TodoLater
		case k.Waiting != "":
			e.Group = model.TodoWaiting
		default:
			e.Group = model.TodoNext
		}
		entries = append(entries, e)
	}
	slices.SortStableFunc(entries, entryOrder)
	return entries
}

// groupOrder is the groups' place on the page.
var groupOrder = map[string]int{model.TodoNext: 0, model.TodoWaiting: 1, model.TodoLater: 2, model.TodoDone: 3}

// entryOrder orders two entries as the page shows them; equal ones keep
// their file order (a stable sort).
func entryOrder(a, b model.TodoEntry) int {
	if c := cmp.Compare(groupOrder[a.Group], groupOrder[b.Group]); c != 0 {
		return c
	}
	if a.Group == model.TodoDone {
		x, y := dateOr(a.DoneOn), dateOr(b.DoneOn)
		if x == "" || y == "" {
			return datedFirst(x, y) // the undated last
		}
		return cmp.Compare(y, x)
	}
	x, y := dateOr(a.Due), dateOr(b.Due)
	if x == "" && y == "" {
		return datedFirst(parseFrom(a.From).date, parseFrom(b.From).date)
	}
	return datedFirst(x, y)
}

// dateOr is v when it is a date, else "".
func dateOr(v string) string {
	if isDate(v) {
		return v
	}
	return ""
}

// datedFirst orders two dates soonest first, the undated ("") last.
func datedFirst(a, b string) int {
	switch {
	case a == b:
		return 0
	case a == "":
		return 1
	case b == "":
		return -1
	}
	return cmp.Compare(a, b)
}

// addNotes fills each entry's source chat, its note's version and its
// summary from its note file, and for an open item its body and quote,
// or that its note is too long to carry. Done items carry no body, so
// the listing stays small. A note that can't be read adds nothing.
func (s *Service) addNotes(entries []model.TodoEntry) {
	root, err := s.openHome()
	if err != nil {
		return
	}
	defer root.Close() //nolint:errcheck // read-only
	for i := range entries {
		e := &entries[i]
		if !validNote(e.Note) {
			continue
		}
		data, err := readNote(root, e.Note)
		if err != nil {
			continue
		}
		n := noteParts(data)
		e.FromChat, e.BodyVersion, e.Summary = noteChat(data), todoVersion(data), n.summary()
		switch {
		case e.Done:
		case len(data) > maxNoteBody:
			e.BodyLong = true
		default:
			e.Body, e.Quote = n.shownBody(), n.quoted
		}
	}
}

// addProjects resolves each entry's project to the folder of the chats'
// projects whose name it is, the most recently used, or says why it
// can't be: none of that name, or two.
func (s *Service) addProjects(entries []model.TodoEntry) {
	var folders []string
	asked := false
	for i := range entries {
		e := &entries[i]
		if e.Project == "" {
			continue
		}
		if !asked {
			folders, asked = s.chats.Projects(), true
		}
		var named []string
		for _, f := range folders {
			if filepath.Base(f) == e.Project && !slices.Contains(named, f) {
				named = append(named, f)
			}
		}
		switch len(named) {
		case 0:
			e.ProjectWhy = "No project named " + e.Project + " in Nushi."
		case 1:
			e.ProjectFolder = named[0]
		default:
			e.ProjectFolder = named[0]
			e.ProjectWhy = "Two projects are named " + e.Project + ". Edit the item's project."
		}
	}
}
