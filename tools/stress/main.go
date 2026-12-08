// Command stress runs the Go tests a change touches many times, with
// -race and in shuffled orders, so a flaky or racy test is found on the
// change that adds it, not days later on someone else's push. make
// stress runs it before a push and CI's stress job on every pull request
// and push; make stress-all, and the nightly workflow, run every package.
//
// The change is from the merge base of -base (and -head, or HEAD) to the
// working tree, or to -head with -plan. What it selects, package folder
// by package folder, as this system builds them (GOOS, build tags):
//
//   - a test function added or changed in a _test.go file: that test, by
//     name. A test removed runs nothing, and a comment, an import or
//     spacing is no change;
//   - any other declaration in a _test.go file (a helper, a fake, a type,
//     TestMain), a non-test .go file, or a file in a testdata folder or
//     embedded: the package's whole suite;
//   - an end-to-end suite (endToEnd, in changes.go) when a package it
//     imports itself changed its code. No other importer runs.
//
// Counts and rounds come from times.tsv (plan.go says how). The plan is
// sized to -budget of wall time: suites go first, then counts drop, then
// packages are left out, and each cut is printed and in the job's
// summary, never dropped silently; a round that the clock leaves unstarted
// is reported the same way. A failed round prints its seed and the go
// test line that runs it again.
//
// Run it from the repository's root.
package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"go/build"
	"io"
	"math/big"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// options are the command's flags.
type options struct {
	base, head    string
	all, planOnly bool
	count         int
	budget        time.Duration
	workers       int
	seed          int64
	summary       string
	report        string
	logs          string
	timings       bool
}

// run is the command, with its exit code: 1 for a failed test, 2 for a
// wrong use or an error.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var o options
	flags := flag.NewFlagSet("stress", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&o.base, "base", "origin/main", "the change starts at the merge base with `rev`")
	flags.StringVar(&o.head, "head", "", "the change ends at `rev` (with -plan); the working tree when empty")
	flags.BoolVar(&o.all, "all", false, "every package with tests, its whole suite -count times, no budget")
	flags.IntVar(&o.count, "count", 5, "with -all, each test's runs")
	flags.BoolVar(&o.planOnly, "plan", false, "print the plan and run nothing")
	flags.DurationVar(&o.budget, "budget", 5*time.Minute, "the predicted wall time the plan is sized to (0: none)")
	flags.IntVar(&o.workers, "workers", runtime.NumCPU(), "packages run at once")
	flags.Int64Var(&o.seed, "seed", 0, "the first round's shuffle seed (0: a random one)")
	flags.StringVar(&o.summary, "summary", "", "append the run as Markdown to `file` (CI's job summary)")
	flags.StringVar(&o.report, "report", "", "write the failures as JSON to `file`")
	flags.StringVar(&o.logs, "logs", filepath.Join("bin", "stress-logs"), "a failed round's whole output goes in `dir`")
	flags.BoolVar(&o.timings, "timings", false, "rewrite "+timesPath+" from the go test -json reports named after the flags")
	if err := flags.Parse(args); err != nil || (flags.NArg() > 0) != o.timings || o.count < 1 || (o.head != "" && !o.planOnly) {
		_, _ = fmt.Fprintln(stderr, "usage: stress [-base rev] [-plan [-head rev]] [-budget d] [-workers n] [-seed n] [-summary f] [-report f]\n"+
			"       stress -all [-count n] [-plan]\n       stress -timings <go test -json report>...")
		return 2
	}
	module, err := modulePath()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "stress:", err)
		return 2
	}
	if o.timings {
		return rewriteTimes(module, flags.Args(), stderr)
	}
	t, err := readTimes(timesPath)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "stress:", err)
		return 2
	}
	p, from, err := makePlan(ctx, o, module, t)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "stress:", err)
		return 2
	}
	if o.planOnly {
		p.write(stdout, from)
		return 0
	}
	return execute(ctx, o, &p, from, stdout, stderr)
}

// makePlan plans every package (-all) or the change, and says which.
func makePlan(ctx context.Context, o options, module string, t times) (plan, string, error) {
	if o.all {
		dirs, err := testPackages(ctx)
		if err != nil {
			return plan{}, "", err
		}
		return planAll(dirs, o.count, t, o.workers), fmt.Sprintf("every package, %d runs each", o.count), nil
	}
	r := repo{root: "."}
	headRev := cmp.Or(o.head, "HEAD")
	out, err := r.git("merge-base", o.base, headRev)
	if err != nil {
		return plan{}, "", fmt.Errorf("no merge base of %s and %s (fetch it?): %w", o.base, headRev, err)
	}
	base := strings.TrimSpace(string(out))
	var paths []string
	var head tree = diskTree{root: "."}
	to := "the working tree"
	if o.head != "" {
		out, err = r.git("diff", "--no-renames", "--name-only", "-z", base, o.head)
		head, to = gitTree{repo: r, rev: o.head}, fmt.Sprintf("%.12s", o.head)
		paths = lines(out)
	} else {
		out, err = r.git("diff", "--no-renames", "--name-only", "-z", base)
		paths = lines(out)
		if err == nil {
			out, err = r.git("ls-files", "--others", "--exclude-standard", "-z")
			paths = append(paths, lines(out)...)
		}
	}
	if err != nil {
		return plan{}, "", err
	}
	slices.Sort(paths)
	ctxt := build.Default
	c := changed(side{gitTree{repo: r, rev: base}, newPackages(gitTree{repo: r, rev: base}, ctxt)},
		side{head, newPackages(head, ctxt)}, slices.Compact(paths), module, endToEnd)
	from := fmt.Sprintf("changes from %.12s (the merge base with %s) to %s, %d paths, built for %s", base, short(o.base), to, len(paths), ctxt.GOOS)
	return planChange(c, t, o.budget, o.workers), from, nil
}

// execute builds and runs the plan and reports it.
func execute(ctx context.Context, o options, p *plan, from string, stdout, stderr io.Writer) int {
	annotate := os.Getenv("GITHUB_ACTIONS") == "true"
	wd, err := os.Getwd()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "stress:", err)
		return 2
	}
	r := &runner{root: wd, logs: o.logs, seed: o.seed, out: stdout}
	if r.seed == 0 {
		n, err := rand.Int(rand.Reader, big.NewInt(1<<40))
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "stress:", err)
			return 2
		}
		r.seed = n.Int64() + 1
	}
	_ = os.RemoveAll(o.logs)
	p.write(stdout, from)
	if p.planned() == 0 {
		_, _ = fmt.Fprintln(stdout, "stress: ok: nothing to stress (no Go test, code or fixture the change touches builds here)")
		return finish(o, p, nil, from, 0, stderr, true)
	}
	if broken := r.build(ctx, p); broken != nil {
		results := []*result{broken}
		verdict(stdout, p, results, 0, annotate)
		return finish(o, p, results, from, 0, stderr, false)
	}
	start := time.Now()
	if !o.all && o.budget > 0 {
		r.deadline = start.Add(o.budget * 3 / 2)
	}
	results := r.execute(ctx, p)
	elapsed := time.Since(start)
	ok := verdict(stdout, p, results, elapsed, annotate)
	return finish(o, p, results, from, elapsed, stderr, ok)
}

// finish writes the summary and the report, and is the exit code.
func finish(o options, p *plan, results []*result, from string, elapsed time.Duration, stderr io.Writer, ok bool) int {
	if o.summary != "" {
		f, err := os.OpenFile(o.summary, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // CI's summary file
		if err == nil {
			summary(f, from, p, results, elapsed)
			err = f.Close()
		}
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "stress: the summary:", err)
			return 2
		}
	}
	if o.report != "" {
		if err := writeReport(o.report, results); err != nil {
			_, _ = fmt.Fprintln(stderr, "stress:", err)
			return 2
		}
	}
	if !ok {
		return 1
	}
	return 0
}

// rewriteTimes is -timings.
func rewriteTimes(module string, files []string, stderr io.Writer) int {
	var readers []io.Reader
	var opened []*os.File
	defer func() {
		for _, f := range opened {
			_ = f.Close()
		}
	}()
	for _, name := range files {
		f, err := os.Open(name)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "stress:", err)
			return 2
		}
		opened = append(opened, f)
		readers = append(readers, f)
	}
	if err := writeTimes(timesPath, module, readers); err != nil {
		_, _ = fmt.Fprintln(stderr, "stress:", err)
		return 2
	}
	return 0
}

// modulePath is go.mod's module path.
func modulePath() (string, error) {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		return "", fmt.Errorf("run it from the repository's root: %w", err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if m, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(m), `"`), nil
		}
	}
	return "", errors.New("go.mod names no module")
}

// testPackages are the folders of every package with tests built here.
func testPackages(ctx context.Context) ([]string, error) {
	cmd := exec.CommandContext(ctx, "go", "list", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.Dir}}{{end}}", "./...")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	var dirs []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		rel, err := filepath.Rel(wd, line)
		if err != nil {
			return nil, err
		}
		dirs = append(dirs, filepath.ToSlash(rel))
	}
	return dirs, nil
}

// short is a revision as a person reads it: a commit's id cut to 12.
func short(rev string) string {
	if len(rev) == 40 && strings.Trim(rev, "0123456789abcdef") == "" {
		return rev[:12]
	}
	return rev
}
