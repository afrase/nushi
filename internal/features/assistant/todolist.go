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
	if s.current().TodoAsked != day {
		list.Question = staleQuestion(d, day)
	}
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
// order: Today in file order; Next with the overdue first, oldest due
// first, then by due date, then the undated in file order; Waiting in
// file order; Later the snoozed by their day, then Someday in file
// order; Done the newest done first.
func todoEntries(d *todoDoc, day string) []model.TodoEntry {
	picks := map[int]bool{}
	for _, it := range todayPicks(d, day) {
		picks[it.Index] = true
	}
	entries := make([]model.TodoEntry, 0, len(d.items))
	for _, it := range d.items {
		k := it.Keys
		e := model.TodoEntry{Index: it.Index, Line: it.Line, Text: it.Text, Done: it.Done, Due: k.Due, From: k.From,
			Project: k.Project, Today: k.Today, Step: k.Step, Waiting: k.Waiting, Snooze: k.Snooze, Note: k.Note,
			Asked: k.Asked, DoneOn: k.Done, Someday: it.Section == secSomeday, Overdue: !it.Done && isDate(k.Due) && k.Due < day}
		e.FromTitle = parseFrom(k.From).title
		switch {
		case it.Done:
			e.Group = model.TodoDone
		case picks[it.Index]:
			e.Group = model.TodoToday
		case e.Someday || k.Snooze > day:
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
var groupOrder = map[string]int{model.TodoToday: 0, model.TodoNext: 1, model.TodoWaiting: 2, model.TodoLater: 3, model.TodoDone: 4}

// entryOrder orders two entries as the page shows them; equal ones keep
// their file order (a stable sort).
func entryOrder(a, b model.TodoEntry) int {
	if c := cmp.Compare(groupOrder[a.Group], groupOrder[b.Group]); c != 0 {
		return c
	}
	switch a.Group {
	case model.TodoNext:
		// Dated first (the overdue are the earliest dates), soonest first.
		return datedFirst(dateOr(a.Due), dateOr(b.Due))
	case model.TodoLater:
		if a.Someday != b.Someday {
			if a.Someday {
				return 1
			}
			return -1
		}
		if !a.Someday {
			return datedFirst(dateOr(a.Snooze), dateOr(b.Snooze))
		}
	case model.TodoDone:
		x, y := dateOr(a.DoneOn), dateOr(b.DoneOn)
		if x == "" || y == "" {
			return datedFirst(x, y) // the undated last
		}
		return cmp.Compare(y, x)
	}
	return 0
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

// addNotes fills each entry's newest result and the chat it came from,
// from its note file. A note that can't be read adds nothing.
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
		e.ResultOn, e.Result = newestResult(data)
		e.FromChat = noteChat(data)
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
