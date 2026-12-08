package main

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// kind is why a unit runs.
type kind int

const (
	byName kind = iota // tests the change added or changed, by name
	whole              // a package whose code, helpers or fixtures changed
	suite              // an end-to-end suite over a changed package
)

func (k kind) String() string {
	return [...]string{"tests", "package", "suite"}[k]
}

// The counts, from times measured with -race and every package running at
// once (times.tsv; 2026-12-08: features/chats 74 s, e2e 44 s, the median
// package under 2 s, a test by name nearly always under a second):
//
//   - a test by name runs 20 times at each of -cpu 1 and 4: new tests
//     are where flakes come from (21 of 44 failed within a week of
//     landing), and one alone costs seconds;
//   - a whole package aims at 150 s, 6 to 10 runs: 10 for most, 6 for
//     the slowest (features/chats, e2e), between for the few in between.
//     Its rounds run side by side, so 6 of chats fit the 5 minutes on
//     CI's 4 workers; over a budget, a package drops to 3 runs before it
//     is left out;
//   - each round, a go test run with its own shuffle seed, aims at 120 s,
//     so under make test-go's -timeout 5m it has room for a host 2.5
//     times slower; there are 3 rounds at least, so three orders.
const (
	namedCount    = 20
	namedMin      = 5
	namedCPU      = "1,4"
	wholeMax      = 10
	wholeMin      = 6
	wholeLeast    = 3
	packageTarget = 150.0
	roundTarget   = 120.0
	minRounds     = 3
	// startup is a round's cost before its first test: go test's checks
	// and a cached binary's start.
	startup = 2.0
)

// A unit is one package's runs, split into rounds: each a go test with a
// shuffle seed of its own. Every round goes to the worker pool alone, so
// a unit's rounds run side by side, with others' and with each other.
type unit struct {
	dir    string
	kind   kind
	tests  []string // byName's tests
	why    []string
	cpu    string  // -cpu, or "" for the host's
	each   float64 // seconds for one run of what it selects, at one -cpu value
	rounds []int   // each round's -count
	cut    string  // how the budget changed it
	left   bool    // left out for the budget
}

// count is the runs of each test, at each -cpu value.
func (u *unit) count() int {
	n := 0
	for _, r := range u.rounds {
		n += r
	}
	return n
}

// iteration is one run of what it selects at every -cpu value.
func (u *unit) iteration() float64 {
	if u.cpu == "" {
		return u.each
	}
	return u.each * float64(strings.Count(u.cpu, ",")+1)
}

// setCount splits count runs into rounds: as few as keep each under
// roundTarget, three at least.
func (u *unit) setCount(count int) {
	perRound := max(1, int(roundTarget/max(u.iteration(), 0.01)))
	r := min(max((count+perRound-1)/perRound, min(minRounds, count)), count)
	u.rounds = make([]int, r)
	for i := range u.rounds {
		u.rounds[i] = count / r
		if i < count%r {
			u.rounds[i]++
		}
	}
}

// seconds is the unit's predicted time.
func (u *unit) seconds() float64 {
	if u.left {
		return 0
	}
	return float64(len(u.rounds))*startup + float64(u.count())*u.iteration()
}

// args are the go test arguments of a round, as a person would run it.
func (u *unit) args(count int, seed int64) []string {
	a := []string{"test", "-race", "-timeout=5m", "-failfast", "-shuffle=" + strconv.FormatInt(seed, 10), "-count=" + strconv.Itoa(count)}
	if u.cpu != "" {
		a = append(a, "-cpu="+u.cpu)
	}
	if u.kind == byName {
		a = append(a, "-run=^("+strings.Join(u.tests, "|")+")$")
	}
	return append(a, "./"+u.dir)
}

// A plan is every unit, sized to a budget of wall time on its workers.
type plan struct {
	units   []*unit
	budget  time.Duration // 0 for none
	workers int
	notes   []string
}

// planChange sizes what a change selects.
func planChange(c change, t times, budget time.Duration, workers int) plan {
	p := plan{budget: budget, workers: workers, notes: c.notes}
	for _, dir := range slices.Sorted(maps.Keys(c.whole)) {
		u := &unit{dir: dir, kind: whole, why: c.whole[dir], each: t.pkgSeconds(dir)}
		u.setCount(wholeCount(u.each))
		p.units = append(p.units, u)
	}
	for _, dir := range slices.Sorted(maps.Keys(c.named)) {
		tests := c.named[dir]
		u := &unit{dir: dir, kind: byName, tests: tests, cpu: namedCPU, each: t.testsSeconds(dir, tests),
			why: []string{"added or changed by the diff"}}
		u.setCount(namedCount)
		p.units = append(p.units, u)
	}
	for _, dir := range slices.Sorted(maps.Keys(c.suites)) {
		u := &unit{dir: dir, kind: suite, why: []string{"imports " + c.suites[dir]}, each: t.pkgSeconds(dir)}
		u.setCount(wholeCount(u.each))
		p.units = append(p.units, u)
	}
	slices.SortStableFunc(p.units, func(a, b *unit) int { return cmp.Compare(a.dir, b.dir) })
	p.fit()
	return p
}

// planAll runs every package's whole suite count times, with no budget.
func planAll(dirs []string, count int, t times, workers int) plan {
	p := plan{workers: workers}
	for _, dir := range dirs {
		u := &unit{dir: dir, kind: whole, why: []string{"every package"}, each: t.pkgSeconds(dir)}
		u.setCount(count)
		p.units = append(p.units, u)
	}
	return p
}

// wholeCount is a whole package's runs: packageTarget's worth, in bounds.
func wholeCount(secs float64) int {
	return min(max(int(packageTarget/max(secs, 0.01)), wholeMin), wholeMax)
}

// A round is one go test of a unit: its n-th, of count runs, with its
// own shuffle seed.
type round struct {
	u     *unit
	n     int
	count int
	seed  int64
}

// seconds is the round's predicted time.
func (r round) seconds() float64 {
	return startup + float64(r.count)*r.u.iteration()
}

// rounds are every round the plan runs, in the order they start: tests
// by name first, a change's newest and the plan's last to cut, so the
// deadline never passes them over, then the costliest first, so the
// cheap ones fill in around them. Each unit's seeds count up from seed,
// in the plan's order.
func (p *plan) rounds(seed int64) []round {
	var rs []round
	for _, u := range p.units {
		if u.left {
			continue
		}
		for i, count := range u.rounds {
			rs = append(rs, round{u: u, n: i + 1, count: count, seed: seed + int64(i)})
		}
		seed += int64(len(u.rounds))
	}
	slices.SortStableFunc(rs, func(a, b round) int {
		named := func(r round) int {
			if r.u.kind == byName {
				return 0
			}
			return 1
		}
		return cmp.Or(cmp.Compare(named(a), named(b)), cmp.Compare(b.seconds(), a.seconds()))
	})
	return rs
}

// predicted is the plan's wall time: its rounds in their order, each to
// the worker free first.
func (p *plan) predicted() time.Duration {
	load := make([]float64, max(p.workers, 1))
	for _, r := range p.rounds(0) {
		load[slices.Index(load, slices.Min(load))] += r.seconds()
	}
	return time.Duration(slices.Max(load) * float64(time.Second))
}

// fits says whether the plan is within its budget.
func (p *plan) fits() bool {
	return p.budget == 0 || p.predicted() <= p.budget
}

// fit brings an over-budget plan within it, saying on each unit what it
// cost: the suites go first, then every unit drops to its least count,
// costliest first, then whole packages are left out, then tests by name;
// then what the cuts turned out not to need comes back, tests by name
// first.
func (p *plan) fit() {
	if p.fits() {
		return
	}
	planned := map[*unit]int{}
	for _, u := range p.units {
		planned[u] = u.count()
	}
	byCost := func(k ...kind) []*unit {
		var us []*unit
		for _, u := range p.units {
			if !u.left && slices.Contains(k, u.kind) {
				us = append(us, u)
			}
		}
		slices.SortStableFunc(us, func(a, b *unit) int { return cmp.Compare(b.seconds(), a.seconds()) })
		return us
	}
	leave := func(u *unit) {
		u.left, u.cut = true, "left out for the budget"
	}
	for _, u := range byCost(suite) {
		if !p.fits() {
			leave(u)
		}
	}
	for _, u := range byCost(whole, byName) {
		if p.fits() {
			break
		}
		least := wholeLeast
		if u.kind == byName {
			least = namedMin
		}
		if was := u.count(); was > least {
			u.setCount(least)
			u.cut = fmt.Sprintf("%d runs, not %d, for the budget", least, was)
		}
	}
	for _, u := range slices.Concat(byCost(whole), byCost(byName)) {
		if !p.fits() {
			leave(u)
		}
	}
	back := slices.Clone(p.units)
	slices.SortStableFunc(back, func(a, b *unit) int {
		return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.seconds(), b.seconds()))
	})
	for _, u := range back {
		if u.cut == "" || (u.left && u.kind != suite) {
			continue
		}
		was, left := u.count(), u.left
		u.left = false
		u.setCount(planned[u])
		if p.fits() {
			u.cut = ""
			continue
		}
		u.left = left
		u.setCount(was)
	}
}

// cuts are the units the budget changed.
func (p *plan) cuts() []*unit {
	var us []*unit
	for _, u := range p.units {
		if u.cut != "" {
			us = append(us, u)
		}
	}
	return us
}

// shownTests is how many of a unit's tests its line names.
const shownTests = 4

// what is a unit's selection, short.
func (u *unit) what() string {
	if u.kind != byName {
		return "all its tests"
	}
	if len(u.tests) > shownTests {
		return fmt.Sprintf("%s and %d more", strings.Join(u.tests[:shownTests], ", "), len(u.tests)-shownTests)
	}
	return strings.Join(u.tests, ", ")
}

// runs says how many times, and in how many rounds.
func (u *unit) runs() string {
	cpu := ""
	if u.cpu != "" {
		cpu = " at -cpu " + u.cpu
	}
	return fmt.Sprintf("%d runs%s in %d rounds", u.count(), cpu, len(u.rounds))
}

// write prints the plan, a line a unit, then what was cut and what
// selected nothing.
func (p *plan) write(w io.Writer, from string) {
	budget := "no budget"
	if p.budget > 0 {
		budget = "budget " + p.budget.String()
	}
	_, _ = fmt.Fprintf(w, "stress plan: %s, %d workers, %s\n", from, p.workers, budget)
	for _, u := range p.units {
		if u.left {
			continue
		}
		_, _ = fmt.Fprintf(w, "  %-32s %-7s %s; %s, ~%s of rounds (%s)\n", u.dir, u.kind, u.what(), u.runs(),
			seconds(u.seconds()), u.reasons())
	}
	_, _ = fmt.Fprintf(w, "predicted: ~%s on %d workers, %s\n", p.predicted().Round(time.Second), p.workers, countPackages(p.planned()))
	for _, u := range p.cuts() {
		_, _ = fmt.Fprintf(w, "OVER BUDGET: %s (%s): %s\n", u.dir, u.what(), u.cut)
	}
	for _, n := range p.notes {
		_, _ = fmt.Fprintf(w, "not planned: %s\n", n)
	}
}

// planned is how many units run.
func (p *plan) planned() int {
	n := 0
	for _, u := range p.units {
		if !u.left {
			n++
		}
	}
	return n
}

// seconds is a time in seconds, short.
func seconds(s float64) string {
	return time.Duration(s * float64(time.Second)).Round(time.Second).String()
}

// reasons is why the unit runs, its first three reasons and a count of
// the rest.
func (u *unit) reasons() string {
	if len(u.why) <= 3 {
		return strings.Join(u.why, "; ")
	}
	return fmt.Sprintf("%s; and %d more", strings.Join(u.why[:3], "; "), len(u.why)-3)
}

// countPackages is "n packages", or "1 package".
func countPackages(n int) string {
	if n == 1 {
		return "1 package"
	}
	return fmt.Sprintf("%d packages", n)
}
