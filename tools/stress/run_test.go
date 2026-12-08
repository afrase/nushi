package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
)

// A round's go test -json, as a race and a failure print it.
const events = `{"Action":"start","Package":"example.com/s/x"}
{"Action":"output","Package":"example.com/s/x","Output":"-test.shuffle 42\n"}
{"Action":"run","Package":"example.com/s/x","Test":"TestOK"}
{"Action":"output","Package":"example.com/s/x","Test":"TestOK","Output":"=== RUN   TestOK\n"}
{"Action":"pass","Package":"example.com/s/x","Test":"TestOK","Elapsed":0.01}
{"Action":"run","Package":"example.com/s/x","Test":"TestRace"}
{"Action":"output","Package":"example.com/s/x","Test":"TestRace","Output":"=== RUN   TestRace\n"}
{"Action":"output","Package":"example.com/s/x","Test":"TestRace","Output":"WARNING: DATA RACE\n"}
{"Action":"output","Package":"example.com/s/x","Test":"TestRace/sub","Output":"    sub_test.go:9: in the subtest\n"}
{"Action":"fail","Package":"example.com/s/x","Test":"TestRace/sub","Elapsed":0}
{"Action":"output","Package":"example.com/s/x","Test":"TestRace","Output":"    testing.go:1617: race detected during execution of test\n"}
{"Action":"output","Package":"example.com/s/x","Test":"TestRace","Output":"--- FAIL: TestRace (0.00s)\n"}
{"Action":"fail","Package":"example.com/s/x","Test":"TestRace","Elapsed":0.02}
not json: a line go test printed itself
{"Action":"output","Package":"example.com/s/x","Output":"FAIL\n"}
{"Action":"fail","Package":"example.com/s/x","Elapsed":0.5}
`

func TestReadEvents(t *testing.T) {
	out := readEvents(strings.NewReader(events))
	if out.runs != 2 || !slices.Equal(out.failed, []string{"TestRace"}) {
		t.Errorf("runs %d, failed %q", out.runs, out.failed)
	}
	got := out.excerpt()
	for _, want := range []string{"WARNING: DATA RACE", "in the subtest", "--- FAIL: TestRace", "-test.shuffle 42", "not json"} {
		if !strings.Contains(got, want) {
			t.Errorf("excerpt lacks %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"=== RUN", "TestOK"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("excerpt has %q:\n%s", unwanted, got)
		}
	}
	if !strings.Contains(out.text.String(), "=== RUN   TestOK") {
		t.Errorf("the log lacks the passing test:\n%s", out.text.String())
	}
}

func TestExcerptIsCut(t *testing.T) {
	var b strings.Builder
	for range 200 {
		b.WriteString(`{"Action":"output","Package":"p","Test":"TestA","Output":"a line\n"}` + "\n")
	}
	b.WriteString(`{"Action":"fail","Package":"p","Test":"TestA"}` + "\n")
	out := readEvents(strings.NewReader(b.String()))
	lines := strings.Split(out.excerpt(), "\n")
	if len(lines) != excerptLines+1 || !strings.Contains(lines[excerptLines], "140 more lines in the log") {
		t.Errorf("%d lines, last %q", len(lines), lines[len(lines)-1])
	}
}

func TestCommand(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("XDG_CONFIG_HOME", "/repo/internal/testcheck/noconfig")
	got := command("/repo", []string{"test", "-run=^(TestA|TestB)$", "./x"})
	want := "GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 XDG_CONFIG_HOME=$PWD/internal/testcheck/noconfig go test '-run=^(TestA|TestB)$' ./x"
	if got != want {
		t.Errorf("command = %q\nwant      %q", got, want)
	}
	if q := quote("it's"); q != `'it'\''s'` {
		t.Errorf("quote = %s", q)
	}
}

// A real change to a module of its own: a test with a data race and a test
// that needs another's state left alone, each in its package. make stress's
// run finds both, by name and in their packages' whole suites, and the
// command it prints for each fails again.
func TestStressFindsARaceAndAnOrder(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "go.mod"), "module example.com/s\n")
	testcheck.Write(t, filepath.Join(dir, "race", "race.go"), "package race\n\nvar shared int\n")
	testcheck.Write(t, filepath.Join(dir, "order", "order.go"), "package order\n\nvar dirty bool\n")
	testcheck.Git(t, dir, "init", "-q")
	testcheck.Git(t, dir, "add", ".")
	testcheck.Git(t, dir, "commit", "-qm", "base")
	testcheck.Write(t, filepath.Join(dir, "race", "race_test.go"), `package race

import "testing"

func TestRace(t *testing.T) {
	done := make(chan bool)
	go func() { shared++; close(done) }()
	shared++
	<-done
}
`)
	testcheck.Write(t, filepath.Join(dir, "order", "order_test.go"), `package order

import "testing"

func TestDirties(t *testing.T) { dirty = true }

func TestNeedsItClean(t *testing.T) {
	if dirty {
		t.Fatal("dirty from a test before it")
	}
}
`)
	testcheck.Git(t, dir, "add", ".")
	testcheck.Git(t, dir, "commit", "-qm", "tests")
	t.Chdir(dir)

	var stdout, stderr bytes.Buffer
	report := filepath.Join(dir, "report.json")
	code := run(context.Background(), []string{"-base", "HEAD~1", "-seed", "7", "-workers", "2", "-budget", "1m",
		"-report", report, "-logs", filepath.Join(dir, "logs"), "-summary", filepath.Join(dir, "summary.md")}, &stdout, &stderr)
	out := stdout.String()
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s%s", code, out, stderr.String())
	}
	for _, want := range []string{"FAIL order: TestNeedsItClean", "FAIL race: TestRace", "WARNING: DATA RACE", "stress: FAILED: 4 of 4 packages"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if !strings.HasPrefix(strings.TrimSpace(out[strings.LastIndex(strings.TrimSpace(out), "\n")+1:]), "stress: FAILED") {
		t.Errorf("the verdict isn't last:\n%s", out)
	}
	var r struct{ Failures []failure }
	data, err := os.ReadFile(report)
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, json.Unmarshal(data, &r))
	if len(r.Failures) != 4 {
		t.Fatalf("report: %s", data)
	}
	logs := map[string]bool{}
	for _, f := range r.Failures {
		if logs[f.Log] {
			t.Errorf("two failures share the log %s", f.Log)
		}
		logs[f.Log] = true
		if _, err := os.Stat(f.Log); err != nil {
			t.Errorf("%s's log: %v", f.Package, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		replay := exec.CommandContext(ctx, "sh", "-c", f.Command)
		replay.Dir = dir
		again, err := replay.CombinedOutput()
		cancel()
		if err == nil || !strings.Contains(string(again), "FAIL") {
			t.Errorf("%s passed again with %s:\n%s", f.Package, f.Command, again)
		}
	}
	summary, err := os.ReadFile(filepath.Join(dir, "summary.md"))
	testcheck.NoErr(t, err)
	for _, want := range []string{"### Go stress", "| `race` |", "#### `order` failed: TestNeedsItClean", "-shuffle="} {
		if !strings.Contains(string(summary), want) {
			t.Errorf("summary lacks %q:\n%s", want, summary)
		}
	}
}

// Nothing to stress is a pass that says so.
func TestNothingToStress(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "go.mod"), "module example.com/s\n")
	testcheck.Git(t, dir, "init", "-q")
	testcheck.Git(t, dir, "add", ".")
	testcheck.Git(t, dir, "commit", "-qm", "base")
	testcheck.Write(t, filepath.Join(dir, "README.md"), "s\n")
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"-base", "HEAD"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "stress: ok: nothing to stress") {
		t.Errorf("exit %d:\n%s%s", code, stdout.String(), stderr.String())
	}
}

// Tests that don't build fail the run, in the report too, before any round.
func TestABrokenBuild(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "go.mod"), "module example.com/s\n")
	testcheck.Write(t, filepath.Join(dir, "b", "b.go"), "package b\n")
	testcheck.Git(t, dir, "init", "-q")
	testcheck.Git(t, dir, "add", ".")
	testcheck.Git(t, dir, "commit", "-qm", "base")
	testcheck.Write(t, filepath.Join(dir, "b", "b_test.go"), "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) { undefined() }\n")
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	report := filepath.Join(dir, "report.json")
	code := run(context.Background(), []string{"-base", "HEAD", "-report", report}, &stdout, &stderr)
	out := stdout.String()
	if code != 1 || !strings.Contains(out, "FAIL: the tests don't build") || !strings.Contains(out, "undefined") ||
		!strings.Contains(out, "stress: FAILED") {
		t.Errorf("exit %d:\n%s%s", code, out, stderr.String())
	}
	data, err := os.ReadFile(report)
	testcheck.NoErr(t, err)
	if !strings.Contains(string(data), `"package": "(the build)"`) {
		t.Errorf("report: %s", data)
	}
}

func TestShort(t *testing.T) {
	if got := short("67f5b045887cccb62c2ae00fdb4a9386432c162c"); got != "67f5b045887c" {
		t.Errorf("short = %q", got)
	}
	if got := short("origin/main"); got != "origin/main" {
		t.Errorf("short = %q", got)
	}
}

// A test file git doesn't track yet is new: each of its tests runs by
// name, beside its package.
func TestAnUntrackedTestRunsByName(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "go.mod"), "module example.com/s\n")
	testcheck.Write(t, filepath.Join(dir, "p", "p.go"), "package p\n")
	testcheck.Git(t, dir, "init", "-q")
	testcheck.Git(t, dir, "add", ".")
	testcheck.Git(t, dir, "commit", "-qm", "base")
	testcheck.Write(t, filepath.Join(dir, "p", "new_test.go"), "package p\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {}\n\nfunc TestTwo(t *testing.T) {}\n")
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"-base", "HEAD", "-plan"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d:\n%s%s", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{"p                                package all its tests", "p                                tests   TestOne, TestTwo;"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("plan lacks %q:\n%s", want, stdout.String())
		}
	}
}

// A round that passes without running what it was given fails: a test by
// name that -race leaves out, or a package whose every test it does.
func TestARoundThatRunsTooLittleFails(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "go.mod"), "module example.com/s\n")
	testcheck.Write(t, filepath.Join(dir, "p", "p_test.go"), "package p\n\nimport \"testing\"\n\nfunc TestRuns(t *testing.T) {}\n")
	testcheck.Write(t, filepath.Join(dir, "p", "norace_test.go"), "//go:build !race\n\npackage p\n\nimport \"testing\"\n\nfunc TestNoRace(t *testing.T) {}\n")
	testcheck.Write(t, filepath.Join(dir, "q", "q.go"), "package q\n")
	testcheck.Write(t, filepath.Join(dir, "q", "q_test.go"), "//go:build !race\n\npackage q\n\nimport \"testing\"\n\nfunc TestQ(t *testing.T) {}\n")
	r := &runner{root: dir, out: io.Discard}
	ctx := context.Background()
	named := &unit{dir: "p", kind: byName, tests: []string{"TestNoRace", "TestRuns"}, cpu: namedCPU}
	runs, f := r.round(ctx, named, 1, 2, 1)
	if f == nil || !slices.Equal(f.Tests, []string{"TestNoRace"}) || !strings.Contains(f.Output, "TestNoRace ran 0 of 4 times") || runs != 4 {
		t.Errorf("by name: %d runs, %+v", runs, f)
	}
	if _, f := r.round(ctx, &unit{dir: "p", kind: byName, tests: []string{"TestRuns"}, cpu: namedCPU}, 1, 2, 1); f != nil {
		t.Errorf("a test that ran: %+v", f)
	}
	if _, f := r.round(ctx, &unit{dir: "q", kind: whole}, 1, 1, 1); f == nil || !strings.Contains(f.Output, "no test ran") {
		t.Errorf("a package with no test run: %+v", f)
	}
}

// A unit's rounds run side by side: here each round's test waits until
// the other's process has started too.
func TestAUnitsRoundsRunTogether(t *testing.T) {
	dir := t.TempDir()
	meet := t.TempDir()
	t.Setenv("STRESS_MEET", meet)
	testcheck.Write(t, filepath.Join(dir, "go.mod"), "module example.com/s\n")
	testcheck.Write(t, filepath.Join(dir, "p", "p_test.go"), `package p

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestMeet(t *testing.T) {
	dir := os.Getenv("STRESS_MEET")
	if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(os.Getpid())), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if found, _ := os.ReadDir(dir); len(found) >= 2 {
			return
		}
	}
	t.Fatal("the other round never started")
}
`)
	var out bytes.Buffer
	r := &runner{root: dir, seed: 1, out: &out}
	u := &unit{dir: "p", kind: whole, rounds: []int{1, 1}, each: 1}
	results := r.execute(context.Background(), &plan{units: []*unit{u}, workers: 2})
	if len(results) != 1 || results[0].failed != nil || results[0].ran != 2 || results[0].tests != 2 {
		t.Fatalf("%+v\n%s", results[0], out.String())
	}
}
