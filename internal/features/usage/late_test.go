package usage

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// An answer that was on its way as another login was told, or a sign-out,
// is of the login before, even from the same process: nothing of it is
// taken. The next one is.
func TestAnAnswerFromTheLoginBefore(t *testing.T) {
	by := func(login string, state model.LimitsState, whole bool, ls ...model.Limit) model.LimitsReport {
		return model.LimitsReport{Agent: "codex", State: state, Login: login, Since: noon.Add(-time.Hour), Whole: whole, Limits: ls}
	}
	five := func(used int) model.Limit { return limit("primary", "", used, time.Hour) }
	baker, miller, out := by("baker", model.LimitsRead, true, five(15)), by("miller", model.LimitsRead, false, five(3)), by("", model.LimitsSignedOut, true)
	alone := baker
	alone.Since = noon
	for _, tc := range []struct {
		name         string
		told, answer model.LimitsReport
		taken        bool
		state        model.LimitsState
		rows         string
	}{
		{"signed out", out, baker, false, model.LimitsSignedOut, ""},
		{"signed out between Codex's two reads", out, by("baker", model.LimitsNone, true), false, model.LimitsSignedOut, ""},
		{"signed out, a process of its own answers", out, alone, false, model.LimitsSignedOut, ""},
		{"another login", miller, baker, false, model.LimitsRead, "primary  3% -1s"},
		{"another login, the answer doesn't say whose it is", miller, by("", model.LimitsRead, true, five(15)), false, model.LimitsRead, "primary  3% -1s"},
		{"signed in", miller, out, false, model.LimitsRead, "primary  3% -1s"},
		{"another login, whose answer it is", miller, by("miller", model.LimitsRead, true, five(4)), true, model.LimitsRead, "primary  4% -2s"},
	} {
		for _, known := range []bool{false, true} { // the baker's, from before
			a := &account{}
			if known {
				a.take(baker, noon.Add(-time.Minute), noon.Add(-time.Minute))
			}
			a.take(tc.told, noon.Add(time.Second), noon.Add(time.Second))
			if got := a.take(tc.answer, noon, noon.Add(2*time.Second)); got != tc.taken || a.state != tc.state || told(a.rows) != tc.rows {
				t.Errorf("%s: taken %v, state %v, rows %s", tc.name, got, a.state, told(a.rows))
			}
			if !a.take(baker, noon.Add(3*time.Second), noon.Add(4*time.Second)) || a.state != model.LimitsRead || told(a.rows) != "primary  15% -4s" {
				t.Errorf("%s, then the baker's again: state %v, rows %s", tc.name, a.state, told(a.rows))
			}
		}
	}
}

// What was on its way as the login changed, an answer or a failure, says
// nothing of the one there is now: that is asked at the next look, once.
// A window told meanwhile, by the same login, is kept beside the answer's.
func TestWhatIsToldDuringAnAsk(t *testing.T) {
	week := model.LimitsReport{State: model.LimitsRead, Login: "baker", Limits: []model.Limit{limit("secondary", "rejected", 100, 0)}}
	miller := model.LimitsReport{State: model.LimitsRead, Login: "miller", Limits: []model.Limit{limit("primary", "", 3, 0)}}
	for _, tc := range []struct {
		name   string
		answer answer
		told   model.LimitsReport
		state  model.LimitsState
		rows   string
		again  string // who is asked at the next look
	}{
		{"signed out", uses(15), model.LimitsReport{State: model.LimitsSignedOut}, model.LimitsSignedOut, "", "chat"},
		{"signed out, so it fails", fails, model.LimitsReport{State: model.LimitsSignedOut}, model.LimitsSignedOut, "", "chat"},
		{"another login", uses(15), miller, model.LimitsRead, "primary 3%", "chat"},
		{"another login, the last one's fails", fails, miller, model.LimitsRead, "primary 3%", "chat"},
		{"another login, whose answer it is", usesOf("miller", 4, time.Hour), miller, model.LimitsRead, "primary 4%", ""},
		{"a window", uses(15), week, model.LimitsRead, "primary 15% secondary 100%", ""},
	} {
		synctest.Test(t, func(t *testing.T) {
			store := &memStore{}
			b := newBakery(t, store)
			began := time.Now()
			b.answers(func(ctx context.Context) (model.LimitsReport, error) {
				time.Sleep(2 * time.Second)
				r, err := tc.answer(ctx)
				r.Since = began // the same process
				return r, err
			}, nil)
			b.s.AccountLimits()
			time.Sleep(time.Second)
			told := tc.told
			told.Agent, told.Since = "codex", began
			b.s.Limits(told)
			time.Sleep(2 * time.Second)
			synctest.Wait()
			if asked, events := b.since(); asked != "chat" || events != 2 { // what was told, and the answer's
				t.Errorf("%s: asked %q, %d events", tc.name, asked, events)
			}
			var rows []string
			for _, l := range store.limits["codex"] {
				rows = append(rows, fmt.Sprintf("%s %.0f%%", l.Kind, 100**l.Utilization))
			}
			if at, _ := b.look(); at.State != tc.state || len(at.Limits) != len(rows) || strings.Join(rows, " ") != tc.rows {
				t.Errorf("%s: %s, kept %s", tc.name, testcheck.JSON(t, at), rows)
			}
			time.Sleep(3 * time.Second)
			b.look()
			if asked, _ := b.since(); asked != tc.again {
				t.Errorf("%s: asked again %q, want %q", tc.name, asked, tc.again)
			}
		})
	}
}
