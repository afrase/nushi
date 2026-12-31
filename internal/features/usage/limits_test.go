package usage

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// noon is the now of these tests, on no day of note.
var noon = time.Date(2027, 3, 8, 12, 0, 0, 0, time.UTC)

// limit is a window of an account's limit: used is its percentage, below 0
// for none told, and resets when it does, counted from noon (0: not told).
func limit(kind, status string, used int, resets time.Duration) model.Limit {
	l := model.Limit{Kind: kind, Status: status}
	if used >= 0 {
		l.Utilization = new(float64(used) / 100)
	}
	if resets != 0 {
		l.ResetsAt = noon.Add(resets)
	}
	return l
}

// of is l as a window of the account's limit id, by its name.
func of(id string, l model.Limit) model.Limit {
	l.ID, l.Name = id, strings.ToUpper(id)
	return l
}

// seen is ls as they were told ago before noon.
func seen(ago time.Duration, ls ...model.Limit) []model.Limit {
	for i := range ls {
		ls[i].Seen = noon.Add(-ago)
	}
	return ls
}

// told is what a test compares of rows: each one's limit, window, status and
// figure, and how long before noon it was seen.
func told(rows []model.Limit) string {
	var out []string
	for _, l := range rows {
		used := "?"
		if l.Utilization != nil {
			used = fmt.Sprintf("%.0f%%", 100**l.Utilization)
		}
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s %s %s %s", l.ID, l.Kind, l.Status, used))+" "+noon.Sub(l.Seen).String())
	}
	return strings.Join(out, ", ")
}

func read(whole bool, ls ...model.Limit) model.LimitsReport {
	return model.LimitsReport{Agent: "claude", State: model.LimitsRead, Login: "baker", Since: noon.Add(-time.Hour), Whole: whole, Limits: ls}
}

// A report takes the place of what it names, and a whole one of everything;
// but what is known of a window stays when the report can be the older of
// the two, as what is used of a window only grows.
func TestReportsMerge(t *testing.T) {
	const h = time.Hour
	for _, tc := range []struct {
		name  string
		kept  []model.Limit
		r     model.LimitsReport
		asked time.Duration // before noon
		want  string
	}{
		{"a partial one leaves the rest", seen(h, limit("five_hour", "", 40, h), limit("seven_day", "", 30, 50*h)),
			read(false, limit("five_hour", "allowed", 45, h)), 0, "five_hour allowed 45% 0s, seven_day  30% 1h0m0s"},
		{"a whole one replaces all", seen(h, limit("five_hour", "", 40, h), limit("seven_day_opus", "", 30, 50*h)),
			read(true, limit("five_hour", "", 45, h)), 0, "five_hour  45% 0s"},
		{"a whole one can lower a figure", seen(10*time.Minute, limit("five_hour", "", 80, h)),
			read(true, limit("five_hour", "", 5, h)), 0, "five_hour  5% 0s"},
		{"a new window", seen(h, limit("five_hour", "rejected", 100, -time.Second)),
			read(false, limit("five_hour", "allowed", 1, 5*h)), 0, "five_hour allowed 1% 0s"},
		{"reached while the answer was on its way", seen(time.Second, limit("five_hour", "rejected", -1, h)),
			read(true, limit("five_hour", "", 97, h)), 2 * time.Second, "five_hour rejected ? 1s"},
		{"reached before the ask", seen(3*time.Second, limit("five_hour", "rejected", -1, h)),
			read(true, limit("five_hour", "", 97, h)), 2 * time.Second, "five_hour  97% 0s"},
		{"an older figure told again", seen(time.Minute, limit("primary", "", 60, h)),
			read(false, limit("primary", "", 55, h+time.Second)), 0, "primary  60% 1m0s"},
		{"an older window told again", seen(time.Minute, limit("primary", "", 3, 5*h)),
			read(false, limit("primary", "", 99, -time.Minute)), 0, "primary  3% 1m0s"},
		{"no figure doesn't hide one", seen(time.Minute, limit("five_hour", "", 47, h)),
			read(false, limit("five_hour", "allowed", -1, 0)), 0, "five_hour  47% 1m0s"},
		{"nor in a whole one", seen(h, limit("five_hour", "", 47, h)),
			read(true, limit("five_hour", "", -1, 0)), 0, "five_hour  47% 1h0m0s"},
		{"a warning without a figure does", seen(time.Minute, limit("five_hour", "", 47, h)),
			read(false, limit("five_hour", "allowed_warning", -1, h)), 0, "five_hour allowed_warning ? 0s"},
		{"an early warning holds", seen(h, limit("seven_day", "allowed_warning", 50, 50*h)),
			read(true, limit("seven_day", "", 52, 50*h)), 0, "seven_day allowed_warning 52% 0s"},
		{"until the provider takes it back", seen(h, limit("seven_day", "allowed_warning", 50, 50*h)),
			read(false, limit("seven_day", "allowed", 52, 50*h)), 0, "seven_day allowed 52% 0s"},
		{"a limit as a whole", seen(h, limit("primary", "", 40, h)),
			read(false, limit("", "rejected", -1, 0)), 0, "rejected ? 0s, primary  40% 1h0m0s"},
		{"which a figure alone doesn't end", seen(h, limit("", "rejected", -1, 0)),
			read(false, limit("primary", "", 40, h)), 0, "rejected ? 1h0m0s, primary  40% 0s"},
		{"but the agent's word does", seen(h, limit("", "rejected", -1, 0), of("rye", limit("", "rejected", -1, 0))),
			read(false, limit("five_hour", "allowed", 40, h)), 0, "five_hour allowed 40% 0s, rye  rejected ? 1h0m0s"},
		{"and a whole one", seen(h, limit("", "rejected", -1, 0)),
			read(true, limit("primary", "", 40, h)), 0, "primary  40% 0s"},
		{"a window told while the answer was on its way", seen(time.Second, limit("seven_day", "rejected", 100, h)),
			read(true, limit("five_hour", "", 10, h)), 2 * time.Second, "five_hour  10% 0s, seven_day rejected 100% 1s"},
		{"which the next answer ends", seen(3*time.Second, limit("seven_day", "rejected", 100, h)),
			read(true, limit("five_hour", "", 10, h)), 2 * time.Second, "five_hour  10% 0s"},
		{"a limit as a whole told meanwhile", seen(time.Second, limit("", "rejected", -1, 0)),
			read(true, limit("primary", "allowed", 40, h)), 2 * time.Second, "rejected ? 1s, primary allowed 40% 0s"},
		{"allowed, of no window, is no limit", nil, read(false, limit("", "allowed", -1, 0)), 0, ""},
		{"windows of one kind", nil,
			read(true, of("sourdough", limit("model_scoped", "", 2, h)), of("rye", limit("model_scoped", "", 1, h)), limit("seven_day", "", 3, h), limit("seven_day", "", 4, h)), 0,
			"seven_day  3% 0s, rye model_scoped  1% 0s, sourdough model_scoped  2% 0s"},
	} {
		if got := told(merged(tc.kept, tc.r, noon.Add(-tc.asked), noon)); got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
	// An answer can come from the agent's own cache: Age is how old it can be.
	cached := read(true, limit("five_hour", "", 97, h))
	cached.Age = time.Minute
	kept := append(seen(30*time.Second, limit("five_hour", "rejected", 100, h), limit("seven_day", "", 30, 50*h)), seen(2*time.Minute, limit("seven_day_opus", "", 20, 50*h))...)
	if got := told(merged(kept, cached, noon, noon)); got != "five_hour rejected 100% 30s, seven_day  30% 30s" {
		t.Errorf("a cached answer: %s", got)
	}
}

// What a partial report leaves out of a limit isn't gone: it stays as it was
// known. A whole one is taken at its word.
func TestWhatAReportLeavesOut(t *testing.T) {
	kept := of("rye", limit("primary", "", 40, time.Hour))
	kept.Window = 5 * time.Hour
	bare := model.Limit{ID: "rye", Name: "rye", Kind: "primary", Utilization: new(0.5)} // no name told: the id
	second := model.Limit{ID: "rye", Name: "rye", Kind: "secondary", Utilization: new(0.1)}
	row := func(l model.Limit, name string, window time.Duration, resets time.Time) model.Limit {
		l.Agent, l.Name, l.Window, l.ResetsAt, l.Seen = "claude", name, window, resets, noon
		return l
	}
	for _, tc := range []struct {
		name  string
		whole bool
		now   time.Time
		want  []model.Limit
	}{
		{"partial", false, noon, []model.Limit{row(second, "RYE", 0, time.Time{}), row(bare, "RYE", 5*time.Hour, kept.ResetsAt)}},
		{"partial, after the reset", false, kept.ResetsAt, []model.Limit{row(second, "RYE", 0, time.Time{}), row(bare, "RYE", 5*time.Hour, time.Time{})}},
		{"whole", true, noon, []model.Limit{row(bare, "rye", 0, time.Time{}), row(second, "rye", 0, time.Time{})}},
	} {
		got := merged(seen(time.Minute, kept), read(tc.whole, bare, second), tc.now, tc.now)
		for i := range got {
			got[i].Seen = noon
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", tc.name, got, tc.want)
		}
	}
	// Nothing is taken from another limit, nor put in place of what was told.
	opus := model.Limit{Kind: "seven_day_opus", Name: "Opus", Window: 7 * 24 * time.Hour}
	five := model.Limit{Kind: "five_hour", Window: 3 * time.Hour, ResetsAt: noon.Add(3 * time.Hour)}
	older := model.Limit{Kind: "five_hour", Window: 5 * time.Hour}
	if got := completed(five, []model.Limit{opus, kept, older}, noon); got != five {
		t.Errorf("completed %+v, was %+v", got, five)
	}
	if got := completed(model.Limit{ID: "oats", Name: "oats", Kind: "primary"}, []model.Limit{kept}, noon); got != (model.Limit{ID: "oats", Name: "oats", Kind: "primary"}) {
		t.Errorf("a limit not known yet: %+v", got)
	}
}

// The process that started last has the login that counts: another's rows
// go once it speaks, and what a process of an older login says after that
// isn't taken.
func TestLoginsChange(t *testing.T) {
	by := func(login string, started time.Duration, whole bool, used int) model.LimitsReport {
		r := read(whole, limit("five_hour", "", used, time.Hour))
		r.Login, r.Since = login, noon.Add(started)
		return r
	}
	a := &account{rows: seen(time.Hour, limit("five_hour", "", 10, time.Hour), limit("seven_day", "", 20, 50*time.Hour))}
	step := func(name string, r model.LimitsReport, taken, behind bool, want string) {
		t.Helper()
		if got := a.take(r, noon, noon); got != taken || a.behind != behind || told(a.rows) != want {
			t.Errorf("%s: taken %v, behind %v, rows %s; want %v, %v, %s", name, got, a.behind, told(a.rows), taken, behind, want)
		}
	}
	step("kept rows are the first login's told", by("baker", 1, false, 11), true, false, "five_hour  11% 0s, seven_day  20% 1h0m0s")
	step("another login", by("miller", 3, false, 50), true, true, "five_hour  50% 0s")
	step("an older process", by("baker", 2, true, 12), false, true, "five_hour  50% 0s")
	step("all of the new login's", by("miller", 3, true, 51), true, false, "five_hour  51% 0s")
	step("a later process on it", by("miller", 6, false, 52), true, false, "five_hour  52% 0s")
	step("one between them", by("baker", 5, true, 13), false, false, "five_hour  52% 0s")

	out := model.LimitsReport{State: model.LimitsSignedOut, Since: noon.Add(4)}
	step("signed out, an older process says", out, false, false, "five_hour  52% 0s")
	out.Since = noon.Add(7)
	step("signed out", out, true, false, "")
	if a.state != model.LimitsSignedOut {
		t.Errorf("state %v", a.state)
	}
	step("a process from before that", by("miller", 6, true, 53), false, false, "")
	step("signed in again", by("miller", 8, false, 54), true, true, "five_hour  54% 0s")
	if a.state != model.LimitsRead {
		t.Errorf("state %v", a.state)
	}
}

// A chat on an API key doesn't take the rows of the other chats' plan away,
// but only those that still hold are shown then.
func TestALoginWithoutLimits(t *testing.T) {
	a := &account{rows: seen(20*time.Minute, limit("five_hour", "", 10, time.Hour), limit("seven_day", "", 20, -time.Minute)), login: "baker"}
	a.rows[0].Window = 5 * time.Hour
	a.take(model.LimitsReport{State: model.LimitsNone, Login: "key"}, noon, noon)
	if got := told(a.current(noon)); a.state != model.LimitsNone || got != "five_hour  10% 20m0s" {
		t.Errorf("state %v, rows %s", a.state, got)
	}
	if got := a.current(noon.Add(11 * time.Minute)); len(got) != 0 { // a tenth of its window after it was seen
		t.Errorf("a stale row: %s", told(got))
	}
	if len(a.rows) != 2 {
		t.Errorf("kept %s", told(a.rows))
	}
}

// Only what the app would show otherwise is a change.
func TestWhatLooksTheSame(t *testing.T) {
	a := []model.Limit{limit("five_hour", "allowed", 42, time.Hour)}
	b := slices.Clone(a)
	b[0].Status, b[0].Utilization, b[0].ResetsAt, b[0].Seen = "", new(0.4249), b[0].ResetsAt.Add(time.Second), noon
	if !sameOnScreen(a, b) {
		t.Error("42.49% isn't 42%")
	}
	for name, other := range map[string]model.Limit{
		"a percent more": limit("five_hour", "allowed", 43, time.Hour), "a warning": limit("five_hour", "allowed_warning", 42, time.Hour),
		"another reset": limit("five_hour", "allowed", 42, 2*time.Hour), "another window": limit("seven_day", "allowed", 42, time.Hour),
	} {
		if sameOnScreen(a, []model.Limit{other}) {
			t.Error(name + " looks the same")
		}
	}
}
