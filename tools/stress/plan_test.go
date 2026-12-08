package main

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// table is a times table of a slow package, a quick one and a suite.
func table() times {
	t := times{pkg: map[string]float64{}, test: map[string]map[string]float64{}}
	t.set("slow", "*", 75)
	t.set("slow", "TestLong", 6)
	t.set("quick", "*", 1.5)
	t.set("mid", "*", 30)
	t.set("e2e", "*", 44)
	return t
}

// A package whose suite runs whole runs the tests the change added or
// changed by name too: a whole suite's few runs aren't enough for them.
func TestCounts(t *testing.T) {
	c := change{
		whole:  map[string][]string{"slow": {"changed a.go"}, "quick": {"changed b.go"}, "mid": {"changed c.go"}},
		named:  map[string][]string{"other": {"TestA", "TestB"}, "slow": {"TestNew"}},
		suites: map[string]string{"e2e": "quick"},
	}
	p := planChange(c, table(), 0, 4)
	got := map[string]string{}
	for _, u := range p.units {
		got[u.dir+" "+u.kind.String()] = u.runs()
		total := 0.0
		for _, r := range u.rounds {
			if secs := float64(r) * u.iteration(); secs > roundTarget && r > 1 {
				t.Errorf("%s: a round of %d runs takes %.0f s, over %v", u.dir, r, secs, roundTarget)
			}
			total += float64(r)
		}
		if len(u.rounds) < min(minRounds, u.count()) {
			t.Errorf("%s: %d rounds", u.dir, len(u.rounds))
		}
	}
	want := map[string]string{
		"slow package":  "6 runs in 6 rounds",
		"slow tests":    "20 runs at -cpu 1,4 in 3 rounds",
		"mid package":   "6 runs in 3 rounds",
		"quick package": "10 runs in 3 rounds",
		"other tests":   "20 runs at -cpu 1,4 in 3 rounds",
		"e2e suite":     "6 runs in 3 rounds",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plan = %q\nwant %q", got, want)
	}
}

// Over its budget, a plan loses its suites first, then counts, then
// whole packages, then tests by name, the costliest first, and says so.
func TestBudget(t *testing.T) {
	c := change{
		whole:  map[string][]string{"slow": {"x"}, "quick": {"x"}, "mid": {"x"}},
		named:  map[string][]string{"other": {"TestA"}},
		suites: map[string]string{"e2e": "quick"},
	}
	cut := func(budget time.Duration) map[string]string {
		p := planChange(c, table(), budget, 4)
		if !p.fits() {
			t.Errorf("budget %v: predicted %v", budget, p.predicted())
		}
		got := map[string]string{}
		for _, u := range p.cuts() {
			got[u.dir] = u.cut
		}
		return got
	}
	left := "left out for the budget"
	for _, tc := range []struct {
		budget time.Duration
		want   map[string]string
	}{
		{0, map[string]string{}},
		{4 * time.Minute, map[string]string{}},
		{210 * time.Second, map[string]string{"e2e": left}},
		{150 * time.Second, map[string]string{"e2e": left, "slow": "3 runs, not 6, for the budget"}},
		{2 * time.Minute, map[string]string{"e2e": left, "slow": "3 runs, not 6, for the budget", "mid": "3 runs, not 6, for the budget"}},
		// slow can't fit beside mid at its least, three rounds of 75 s
		// side by side: it goes, and mid gets its count back.
		{90 * time.Second, map[string]string{"e2e": left, "slow": left}},
		{30 * time.Second, map[string]string{"e2e": left, "slow": left, "mid": left}},
		{time.Second, map[string]string{"e2e": left, "slow": left, "mid": left, "quick": left, "other": left}},
	} {
		if got := cut(tc.budget); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("budget %v cut %q, want %q", tc.budget, got, tc.want)
		}
	}
}

// The plan is the same each time, and printed with its cuts and notes.
func TestPlanIsDeterministic(t *testing.T) {
	c := change{
		whole: map[string][]string{"slow": {"x"}, "mid": {"y"}},
		named: map[string][]string{"other": {"TestB", "TestA"}},
		notes: []string{"go.mod: a dependency's importers aren't planned"},
	}
	show := func() string {
		p := planChange(c, table(), 2*time.Minute, 2)
		var b bytes.Buffer
		p.write(&b, "changes")
		return b.String()
	}
	first := show()
	for range 5 {
		if again := show(); again != first {
			t.Fatalf("plans differ:\n%s\n%s", first, again)
		}
	}
	for _, want := range []string{"OVER BUDGET: slow", "not planned: go.mod", "predicted: ~"} {
		if !strings.Contains(first, want) {
			t.Errorf("plan lacks %q:\n%s", want, first)
		}
	}
}

func TestArgs(t *testing.T) {
	u := &unit{dir: "internal/x", kind: byName, tests: []string{"TestA", "TestB"}, cpu: namedCPU}
	got := strings.Join(u.args(7, 42), " ")
	want := "test -race -timeout=5m -failfast -shuffle=42 -count=7 -cpu=1,4 -run=^(TestA|TestB)$ ./internal/x"
	if got != want {
		t.Errorf("args = %q\nwant %q", got, want)
	}
	w := &unit{dir: "internal/y", kind: whole}
	if got := strings.Join(w.args(3, 1), " "); got != "test -race -timeout=5m -failfast -shuffle=1 -count=3 ./internal/y" {
		t.Errorf("whole args = %q", got)
	}
}

func TestEveryPackage(t *testing.T) {
	p := planAll([]string{"slow", "quick"}, 5, table(), 4)
	if len(p.units) != 2 || p.units[0].count() != 5 || p.units[1].count() != 5 || p.budget != 0 {
		t.Fatalf("plan = %+v", p.units)
	}
	// 75 s a run: each round one run, under the round's target.
	if got := p.units[0].rounds; !reflect.DeepEqual(got, []int{1, 1, 1, 1, 1}) {
		t.Errorf("slow's rounds = %v", got)
	}
}

func TestTimes(t *testing.T) {
	tt := table()
	if got := tt.pkgSeconds("new"); got != 30 {
		t.Errorf("a new package weighs %v, want the median 30", got)
	}
	if got := tt.testsSeconds("slow", []string{"TestLong", "TestShort"}); got != 6+defaultTest {
		t.Errorf("tests weigh %v", got)
	}
	many := make([]string, 20)
	for i := range many {
		many[i] = fmt.Sprintf("Test%d", i)
	}
	if got := tt.testsSeconds("quick", many); got != 1.5 {
		t.Errorf("tests weigh %v, more than their package", got)
	}
}

// Tests by name start first, however cheap: the deadline is never what
// leaves them unrun.
func TestTestsByNameStartFirst(t *testing.T) {
	c := change{
		whole: map[string][]string{"slow": {"x"}, "mid": {"x"}},
		named: map[string][]string{"other": {"TestA"}, "slow": {"TestNew"}},
	}
	p := planChange(c, table(), 0, 2)
	var kinds []string
	for _, r := range p.rounds(1) {
		kinds = append(kinds, r.u.kind.String())
	}
	want := slices.Concat(slices.Repeat([]string{"tests"}, 6), slices.Repeat([]string{"package"}, 9))
	if !reflect.DeepEqual(kinds, want) {
		t.Errorf("rounds start %q, want %q", kinds, want)
	}
}
