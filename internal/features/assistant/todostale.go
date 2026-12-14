package assistant

import (
	"cmp"
	"slices"
	"strconv"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// The stale question: once a day at most, the page asks about the
// oldest item that has waited long, "Still want it?", and Keep, Someday,
// Remove or Not now answers it for the day.

// An item is stale once added staleFrom days before the day, or due
// staleDue days before it.
const (
	staleFrom = 21
	staleDue  = 14
)

// staleQuestion is the day's question: the oldest stale item, by its
// from date, then its due date; nil when none is. Stale is open, in the
// To do part, not waiting, not snoozed past the day, never answered Keep
// (asked:), not one of the day's picks, and added three weeks ago or
// more, or overdue by two weeks or more; an item with no from date is
// stale only by its due date.
func staleQuestion(d *todoDoc, day string) *model.TodoQuestion {
	type stale struct {
		it              todoItem
		from, due       string
		waited, overdue int
	}
	var all []stale
	for _, it := range d.items {
		k := it.Keys
		if it.Done || it.Section != secTodo || k.Waiting != "" || k.Snooze > day || k.Asked != "" || k.Today == day {
			continue
		}
		st := stale{it: it, from: parseFrom(k.From).date, due: dateOr(k.Due)}
		st.waited, st.overdue = daysBetween(st.from, day), daysBetween(st.due, day)
		if st.from != "" && st.waited >= staleFrom || st.due != "" && st.overdue >= staleDue {
			all = append(all, st)
		}
	}
	if len(all) == 0 {
		return nil
	}
	oldest := slices.MinFunc(all, func(a, b stale) int {
		return cmp.Or(datedFirst(a.from, b.from), datedFirst(a.due, b.due))
	})
	q := &model.TodoQuestion{Index: oldest.it.Index, Line: oldest.it.Line, Text: oldest.it.Text, Since: oldest.from, Due: oldest.due}
	if oldest.from != "" && oldest.waited >= staleFrom {
		q.Words = "“" + q.Text + "” has waited " + ageWords(oldest.waited) + ". Still want it?"
	} else {
		q.Words = "“" + q.Text + "” was due " + strconv.Itoa(oldest.overdue) + " days ago. Still want it?"
	}
	return q
}

// ageWords is how long days are in words: "three weeks" up to "six
// weeks", then "two months", "three months" and on.
func ageWords(days int) string {
	if weeks := days / 7; weeks <= 6 {
		return countWord(weeks) + " weeks"
	}
	return countWord(max(2, days/30)) + " months"
}

// countWord is n in words up to twelve, else in figures.
func countWord(n int) string {
	words := []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return strconv.Itoa(n)
}

// daysBetween is how many days from a to b (negative when b is
// earlier); 0 when either isn't a date.
func daysBetween(a, b string) int {
	ta, err := time.Parse(dateLayout, a)
	if err != nil {
		return 0
	}
	tb, err := time.Parse(dateLayout, b)
	if err != nil {
		return 0
	}
	return int(tb.Sub(ta).Hours() / 24)
}
