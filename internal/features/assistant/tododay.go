package assistant

import (
	"cmp"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"time"
)

// The list's day starts at 04:00 in the assistant's zone: a late night's
// work still belongs to the day before. Every date word, pick, stale
// check and snooze uses it, so an item is never "due today" in Today
// and "late" in Next at once.

// dayStartHour is the hour the list's day starts at.
const dayStartHour = 4

// dayOf is the list's day of t in zone, YYYY-MM-DD: t's local date, the
// day before when the wall clock reads before 04:00. It reads the wall
// clock, so a night whose clocks change still turns at 04:00.
func dayOf(t time.Time, zone *time.Location) string {
	lt := t.In(zone)
	if lt.Hour() < dayStartHour {
		lt = time.Date(lt.Year(), lt.Month(), lt.Day()-1, 12, 0, 0, 0, zone)
	}
	return lt.Format(dateLayout)
}

// todoDay is the list's day now.
func (s *Service) todoDay() string { return dayOf(s.now(), s.zone()) }

// todayPicks are the day's three: the first three open items, in file
// order, that carry today: day and are neither in Someday nor snoozed
// past it. More carried by a hand edit show in Next.
func todayPicks(d *todoDoc, day string) []todoItem {
	var picks []todoItem
	for _, it := range d.items {
		if len(picks) < 3 && !it.Done && it.Keys.Today == day && it.Section != secSomeday && it.Keys.Snooze <= day {
			picks = append(picks, it)
		}
	}
	return picks
}

// addDays is day moved n days, "" for a day that isn't a date.
func addDays(day string, n int) string {
	t, err := time.Parse(dateLayout, day)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, n).Format(dateLayout)
}

// Today's three by rule: at the first check of a day, while nobody has
// picked yet, Nushi picks up to three open items. The first pick of a
// day wins: once any item carries today: <day>, the rule leaves the day
// alone, and only the user (or the main chat when asked) changes it.

// pickOrder are the items the rule may pick on day, in the order it
// picks them: open items of the To do part, not waiting, not snoozed
// past the day, not picked already; the overdue first, the oldest due
// first; then those due on the day; then yesterday's picks still open;
// then those due within three days, soonest first; then by from's date,
// oldest first; the undated last, in file order.
func pickOrder(d *todoDoc, day string) []todoItem {
	type candidate struct {
		it     todoItem
		bucket int
		key    string
	}
	yesterday, soon := addDays(day, -1), addDays(day, 3)
	var cs []candidate
	for _, it := range d.items {
		k := it.Keys
		if it.Done || it.Section != secTodo || k.Waiting != "" || k.Snooze > day || k.Today == day {
			continue
		}
		due, from := dateOr(k.Due), parseFrom(k.From).date
		c := candidate{it: it, bucket: 5}
		switch {
		case due != "" && due < day:
			c.bucket, c.key = 0, due
		case due == day:
			c.bucket = 1
		case k.Today == yesterday:
			c.bucket = 2
		case due != "" && due <= soon:
			c.bucket, c.key = 3, due
		case from != "":
			c.bucket, c.key = 4, from
		}
		cs = append(cs, c)
	}
	slices.SortStableFunc(cs, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(a.bucket, b.bucket), cmp.Compare(a.key, b.key))
	})
	out := make([]todoItem, len(cs))
	for i, c := range cs {
		out[i] = c.it
	}
	return out
}

// pickEdits picks up to n more of day's three, beyond the open picks it
// has, and in the same write drops every other day's today: from open
// items; picked is how many it picked.
func pickEdits(d *todoDoc, day string, n int) (edits []lineEdit, picked int) {
	n = min(n, 3-len(todayPicks(d, day)))
	chosen := map[int]bool{}
	for _, it := range pickOrder(d, day) {
		if len(chosen) >= n {
			break
		}
		chosen[it.Index] = true
	}
	for _, it := range slices.Clone(d.items) {
		was := it.Keys.Today
		switch {
		case it.Done:
		case chosen[it.Index]:
			it.Keys.Today = day
		case was != day:
			it.Keys.Today = ""
		}
		if it.Keys.Today != was {
			edits = append(edits, d.replace(it.Index, it.line()))
		}
	}
	return edits, len(chosen)
}

// pickTodo is the page's Pick three or Pick one more: n more picks by
// the rule.
func (s *Service) pickTodo(value string) (todoWrite, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > 3 {
		return todoWrite{}, errTodoUnknown
	}
	return s.writeTodo(func(d *todoDoc, day string) ([]lineEdit, string, bool) {
		if len(todayPicks(d, day)) >= 3 {
			return nil, todayFull, false
		}
		edits, picked := pickEdits(d, day, n)
		if picked == 0 {
			return nil, nothingToPick, false
		}
		return edits, "", false
	}, true)
}

// pickToday picks the day's three by rule when the day has no pick yet
// and the rule hasn't run on it; wrote says it wrote the list. A dream
// or an Undo running skips it (the next check tries again): whichever
// picks first wins.
func (s *Service) pickToday() (wrote bool) {
	day := s.todoDay()
	if st := s.current(); st.TodoPicked == day || st.DreamInProgress {
		return false
	}
	if !s.undo.mu.TryLock() {
		return false
	}
	defer s.undo.mu.Unlock()
	picked := 0
	w, err := s.writeTodo(func(d *todoDoc, now string) ([]lineEdit, string, bool) {
		picked = 0
		if now != day || slices.ContainsFunc(d.items, func(it todoItem) bool { return it.Keys.Today == day }) {
			return nil, "", false // the day turned, or someone picked first
		}
		var edits []lineEdit
		edits, picked = pickEdits(d, day, 3)
		return edits, "", false
	}, false)
	if err != nil || w.changed {
		if err != nil && !errors.Is(err, errHeld) {
			slog.Warn("the day's three weren't picked", "err", err)
		}
		return false
	}
	if err := s.update(func(st *state) { st.TodoPicked = day }); err != nil {
		slog.Warn("the day's pick wasn't kept", "err", err)
	}
	if picked > 0 {
		slog.Info("todo picked", "day", day, "items", picked)
	}
	return picked > 0
}
