package assistant

import (
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// modelChangeOf is op on the item of list at line index.
func modelChangeOf(list model.TodoList, index int, op string, question bool) model.TodoChange {
	c := model.TodoChange{Version: list.Version, Index: index, Op: op, Question: question}
	for _, e := range list.Entries {
		if e.Index == index {
			c.Line = e.Line
		}
	}
	return c
}

// Stale is 21 days since added or 14 overdue; asked, waiting, snoozed,
// picked, Someday and done items never are; the oldest is asked.
func TestStaleQuestion(t *testing.T) {
	const day = "2026-12-14"
	for _, c := range []struct {
		list, words string
	}{
		{"- [ ] Twenty days (from: me 2026-11-24)\n", ""},
		{"- [ ] Twenty-one days (from: me 2026-11-23)\n", "“Twenty-one days” has waited three weeks. Still want it?"},
		{"- [ ] Overdue 13 (due 2026-12-01)\n", ""},
		{"- [ ] Overdue 14 (due 2026-11-30)\n", "“Overdue 14” was due 14 days ago. Still want it?"},
		{"- [ ] Old date but due soon (from: assistant 2026-11-30; due 2026-11-01)\n", "“Old date but due soon” was due 43 days ago. Still want it?"},
		{"- [ ] Kept (from: me 2026-10-01; asked: 2026-11-01)\n", ""},
		{"- [ ] Waits (from: me 2026-10-01; waiting: Theo)\n", ""},
		{"- [ ] Snoozed (from: me 2026-10-01; snooze: 2026-12-20)\n", ""},
		{"- [ ] Picked (from: me 2026-10-01; today: 2026-12-14)\n", ""},
		{"## Someday\n- [ ] Some day (from: me 2026-10-01)\n", ""},
		{"- [x] Done (from: me 2026-10-01)\n", ""},
		{"- [ ] Old way (from: assistant)\n", ""},
		{"- [ ] Six weeks (from: me 2026-11-02)\n", "“Six weeks” has waited six weeks. Still want it?"},
		{"- [ ] Seven weeks (from: me 2026-10-26)\n", "“Seven weeks” has waited two months. Still want it?"},
		{"- [ ] Newer (from: me 2026-11-01)\n- [ ] Older (from: chat 2026-10-01)\n- [ ] Due only (due 2026-09-01)\n",
			"“Older” has waited two months. Still want it?"},
	} {
		q := staleQuestion(parseTodo([]byte(c.list)), day)
		switch {
		case c.words == "" && q != nil:
			t.Errorf("%q asked %q", c.list, q.Words)
		case c.words != "" && (q == nil || q.Words != c.words):
			t.Errorf("%q: %+v", c.list, q)
		}
	}
}

// One question a day: an answer (Keep writes asked:) or Not now ends it
// until the next day.
func TestStaleQuestionOnceADay(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.writeList(t, "# To do\n- [ ] Order seed trays for spring (from: me 2026-11-01; today: 2026-12-14)\n"+
		"- [ ] Repaint the shop sign (from: me 2026-11-20)\n- [ ] Sharpen the shears (from: me 2026-11-10)\n")
	l := r.list(t)
	if l.Question == nil || l.Question.Text != "Sharpen the shears" || l.Question.Since != "2026-11-10" || l.Question.Index != 3 {
		t.Fatalf("question %+v", l.Question)
	}
	out, err := r.s.ChangeTodo(t.Context(), modelChangeOf(l, 3, "keep", true))
	if err != nil || out.List.Question != nil || r.readList(t) == "" {
		t.Fatalf("keep: %+v %v", out, err)
	}
	r.clock.add(24 * time.Hour)
	l = r.list(t)
	if l.Question == nil || l.Question.Text != "Order seed trays for spring" { // yesterday's pick, picked no more
		t.Fatalf("the next day: %+v", l.Question)
	}
	before := r.readList(t)
	if out, err := r.s.ChangeTodo(t.Context(), modelChange("not_now", "")); err != nil || out.List.Question != nil || r.readList(t) != before {
		t.Errorf("not now: %+v %v", out, err)
	}
	// A keep sent without question answers nothing.
	r.clock.add(24 * time.Hour)
	l = r.list(t)
	if out, _ := r.s.ChangeTodo(t.Context(), modelChangeOf(l, 2, "keep", false)); out.List.Question == nil {
		t.Error("a plain keep answered the question")
	}
}
