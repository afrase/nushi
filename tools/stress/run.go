package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// excerptLines is how much of a failure's output the terminal, the job's
// summary and an issue show; the whole is in its log.
const excerptLines = 60

// A failure is a round that failed: what, how to run it again, and what
// it said.
type failure struct {
	Package string   `json:"package"`
	Tests   []string `json:"tests"` // the top-level tests that failed, none for a build or a whole binary
	Seed    int64    `json:"seed"`
	Count   int      `json:"count"`
	Round   int      `json:"round"`
	Command string   `json:"command"`
	Output  string   `json:"output"`
	Log     string   `json:"log"`
}

// A result is what a unit's rounds did.
type result struct {
	u       *unit
	ran     int // rounds run
	notRun  int // rounds not started: past the deadline
	tests   int // test runs seen
	elapsed time.Duration
	failed  *failure
}

// runner runs a plan's rounds.
type runner struct {
	root     string    // the repository's root
	logs     string    // where a failed round's whole output goes
	seed     int64     // the first round's shuffle seed; the rest count up
	deadline time.Time // no round starts after it
	out      io.Writer
	mu       sync.Mutex // out's
}

// build compiles every unit's tests, with -race, before the clock starts:
// a cold build is not a test's time. -exec=true runs nothing. A build
// that fails is a failure of its own.
func (r *runner) build(ctx context.Context, p *plan) *result {
	args := []string{"test", "-race", "-count=1", "-run=^$", "-exec=true"}
	for _, u := range p.units {
		if !u.left {
			args = append(args, "./"+u.dir)
		}
	}
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = r.root
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	o := output{pkg: strings.Split(strings.TrimSpace(fmt.Sprintf("%s\n%v", out, err)), "\n")}
	u := &unit{dir: "(the build)", kind: whole}
	return &result{u: u, failed: &failure{Package: u.dir, Command: command(r.root, args), Output: o.excerpt()}}
}

// execute runs the units on p.workers at once, costliest first, each's
// rounds one after another; a unit stops at its first failed round.
func (r *runner) execute(ctx context.Context, p *plan) []*result {
	var units []*unit
	for _, u := range p.units {
		if !u.left {
			units = append(units, u)
		}
	}
	seeds := map[*unit]int64{}
	next := r.seed
	for _, u := range units {
		seeds[u] = next
		next += int64(len(u.rounds))
	}
	slices.SortStableFunc(units, func(a, b *unit) int { return cmp.Compare(b.seconds(), a.seconds()) })
	work := make(chan *unit)
	results := make([]*result, 0, len(units))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range max(p.workers, 1) {
		wg.Go(func() {
			for u := range work {
				res := r.unit(ctx, u, seeds[u])
				mu.Lock()
				results = append(results, res)
				mu.Unlock()
				r.say(res)
			}
		})
	}
	for _, u := range units {
		work <- u
	}
	close(work)
	wg.Wait()
	slices.SortStableFunc(results, func(a, b *result) int { return cmp.Compare(a.u.dir, b.u.dir) })
	return results
}

// unit runs one unit's rounds.
func (r *runner) unit(ctx context.Context, u *unit, seed int64) *result {
	res := &result{u: u}
	start := time.Now()
	for i, count := range u.rounds {
		if ctx.Err() != nil || (!r.deadline.IsZero() && time.Now().After(r.deadline)) {
			res.notRun = len(u.rounds) - i
			break
		}
		tests, f := r.round(ctx, u, i+1, count, seed+int64(i))
		res.ran++
		res.tests += tests
		if f != nil {
			res.failed = f
			break
		}
	}
	res.elapsed = time.Since(start)
	return res
}

// say prints a unit's line as it ends.
func (r *runner) say(res *result) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u := res.u
	state := "ok  "
	switch {
	case res.failed != nil:
		state = "FAIL"
	case res.notRun > 0:
		state = "CUT "
	}
	_, _ = fmt.Fprintf(r.out, "%s %-32s %s: %d test runs in %d of %d rounds, %s\n", state, u.dir, u.what(),
		res.tests, res.ran, len(u.rounds), res.elapsed.Round(100*time.Millisecond))
}

// round runs one go test, -json for the runner, and reads what failed.
func (r *runner) round(ctx context.Context, u *unit, n, count int, seed int64) (tests int, f *failure) {
	args := u.args(count, seed)
	cmd := exec.CommandContext(ctx, "go", slices.Insert(slices.Clone(args), 1, "-json")...)
	cmd.Dir = r.root
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 10 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	var out output
	if err == nil {
		out = readEvents(stdout)
		err = cmd.Wait()
	}
	missing, short := u.unrun(&out, count)
	if err == nil && short == "" {
		return out.runs, nil
	}
	out.text.WriteString(stderr.String())
	out.pkg = append(out.pkg, strings.Split(strings.TrimSpace(stderr.String()), "\n")...)
	failed := out.failed
	if err == nil {
		// go test passed, but not every test it was given ran: a -run
		// that matched nothing, or a test this build leaves out.
		out.text.WriteString(short + "\n")
		out.pkg = append(out.pkg, short)
		failed = missing
	}
	f = &failure{
		Package: u.dir, Tests: failed, Seed: seed, Count: count, Round: n,
		Command: command(r.root, args), Output: out.excerpt(),
	}
	if r.logs != "" {
		f.Log = filepath.Join(r.logs, fmt.Sprintf("%s.%s.round%d.log", strings.ReplaceAll(u.dir, "/", "-"), u.kind, n))
		if os.MkdirAll(r.logs, 0o755) == nil {
			_ = os.WriteFile(f.Log, out.text.Bytes(), 0o644)
		}
	}
	return out.runs, f
}

// unrun says what a round that passed should have run and didn't: each
// test by name count times at each -cpu value, or a package at least one
// test. "" when nothing is missing.
func (u *unit) unrun(out *output, count int) (missing []string, short string) {
	if u.kind != byName {
		if out.runs == 0 {
			return nil, "stress: no test ran"
		}
		return nil, ""
	}
	want := count * (strings.Count(u.cpu, ",") + 1)
	var lines []string
	for _, name := range u.tests {
		if n := out.each[name]; n < want {
			missing = append(missing, name)
			lines = append(lines, fmt.Sprintf("%s ran %d of %d times", name, n, want))
		}
	}
	if len(missing) == 0 {
		return nil, ""
	}
	return missing, "stress: the selected tests did not all run: " + strings.Join(lines, ", ")
}

// output is what a round's go test -json said.
type output struct {
	runs   int                 // top-level tests that ended
	each   map[string]int      // each top-level test's runs that ended
	failed []string            // top-level tests that failed
	lines  map[string][]string // each test's output lines, by its name
	pkg    []string            // the package's own lines
	text   bytes.Buffer        // everything, as go test -v prints it
}

// readEvents reads go test -json's events; a line that isn't one is the
// package's.
func readEvents(r io.Reader) output {
	out := output{lines: map[string][]string{}, each: map[string]int{}}
	lines := bufio.NewScanner(r)
	lines.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for lines.Scan() {
		var e event
		if json.Unmarshal(lines.Bytes(), &e) != nil {
			out.text.Write(lines.Bytes())
			out.text.WriteByte('\n')
			out.pkg = append(out.pkg, lines.Text())
			continue
		}
		top, _, _ := strings.Cut(e.Test, "/")
		switch e.Action {
		case "output", "build-output":
			out.text.WriteString(e.Output)
			line := strings.TrimRight(e.Output, "\n")
			if top == "" {
				out.pkg = append(out.pkg, line)
			} else {
				out.lines[top] = append(out.lines[top], line)
			}
		case "pass", "fail", "skip":
			if e.Test != "" && top == e.Test {
				out.runs++
				out.each[top]++
				if e.Action == "fail" && !slices.Contains(out.failed, top) {
					out.failed = append(out.failed, top)
				}
			}
		}
	}
	return out
}

// excerpt is the failed tests' output, then the package's, without go
// test's progress lines, at most excerptLines.
func (o *output) excerpt() string {
	var kept []string
	keep := func(lines []string) {
		for _, l := range lines {
			t := strings.TrimSpace(l)
			if t == "" || strings.HasPrefix(t, "=== ") || t == "PASS" || strings.HasPrefix(t, "--- PASS") {
				continue
			}
			kept = append(kept, l)
		}
	}
	for _, name := range o.failed {
		keep(o.lines[name])
	}
	keep(o.pkg)
	if len(kept) > excerptLines {
		more := len(kept) - excerptLines
		kept = append(kept[:excerptLines], fmt.Sprintf("… %d more lines in the log", more))
	}
	return strings.Join(kept, "\n")
}

// replayEnv are the variables make test-go sets, which the runner was
// given by make: a replay sets them too.
var replayEnv = []string{"GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM", "XDG_CONFIG_HOME"}

// command is a round's go test as a shell line, run from the
// repository's root, the root written $PWD.
func command(root string, args []string) string {
	var parts []string
	for _, name := range replayEnv {
		if v, ok := os.LookupEnv(name); ok {
			if rest, ok := strings.CutPrefix(v, root); ok && root != "" {
				parts = append(parts, name+"=$PWD"+quote(rest))
				continue
			}
			parts = append(parts, name+"="+quote(v))
		}
	}
	parts = append(parts, "go")
	for _, a := range args {
		parts = append(parts, quote(a))
	}
	return strings.Join(parts, " ")
}

// quote quotes s for a POSIX shell when it needs it.
func quote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_=./,:") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
