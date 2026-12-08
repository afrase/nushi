package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// cutLines are what the budget changed, a line each: units it shrank or
// left out, and rounds the deadline stopped.
func cutLines(p *plan, results []*result) []string {
	var lines []string
	for _, u := range p.cuts() {
		lines = append(lines, fmt.Sprintf("%s (%s): %s", u.dir, u.what(), u.cut))
	}
	for _, res := range results {
		if res.notRun > 0 {
			lines = append(lines, fmt.Sprintf("%s (%s): %d of %d rounds not run, past the deadline", res.u.dir, res.u.what(), res.notRun, len(res.u.rounds)))
		}
	}
	return lines
}

// verdict prints each failure, what the budget cut, and the verdict last;
// it says whether everything passed.
func verdict(w io.Writer, p *plan, results []*result, elapsed time.Duration, annotate bool) bool {
	failed, runs := 0, 0
	var names []string
	for _, res := range results {
		runs += res.tests
		f := res.failed
		if f == nil {
			continue
		}
		failed++
		names = append(names, res.u.dir)
		tests := "the package (no test failed by name: its build, its TestMain or a timeout)"
		if len(f.Tests) > 0 {
			tests = strings.Join(f.Tests, ", ")
		}
		if f.Round == 0 {
			_, _ = fmt.Fprintf(w, "\nFAIL: the tests don't build; again: %s\n", f.Command)
		} else {
			_, _ = fmt.Fprintf(w, "\nFAIL %s: %s, in round %d of %d (seed %d)\n  run it again: %s\n", f.Package, tests, f.Round, len(res.u.rounds), f.Seed, f.Command)
		}
		for line := range strings.SplitSeq(f.Output, "\n") {
			_, _ = fmt.Fprintf(w, "  | %s\n", line)
		}
		if f.Log != "" {
			_, _ = fmt.Fprintf(w, "  whole output: %s\n", f.Log)
		}
		if annotate {
			_, _ = fmt.Fprintf(w, "::error title=stress: %s::%s failed in round %d (seed %d). Run it again: %s\n", f.Package, tests, f.Round, f.Seed, f.Command)
		}
	}
	cuts := cutLines(p, results)
	if len(cuts) > 0 {
		_, _ = fmt.Fprintln(w)
	}
	for _, c := range cuts {
		_, _ = fmt.Fprintf(w, "OVER BUDGET: %s\n", c)
		if annotate {
			_, _ = fmt.Fprintf(w, "::warning title=stress: over budget::%s\n", c)
		}
	}
	took := elapsed.Round(time.Second)
	if failed > 0 {
		_, _ = fmt.Fprintf(w, "stress: FAILED: %d of %s (%s); %d test runs, %s\n", failed, countPackages(len(results)), strings.Join(names, ", "), runs, took)
		return false
	}
	cut := ""
	if len(cuts) > 0 {
		cut = fmt.Sprintf(", %d cut for the budget (above)", len(cuts))
	}
	_, _ = fmt.Fprintf(w, "stress: ok: %s, %d test runs, %s (predicted %s)%s\n", countPackages(len(results)), runs, took, p.predicted().Round(time.Second), cut)
	return true
}

// summary writes the run as Markdown, for a CI job's summary.
func summary(w io.Writer, from string, p *plan, results []*result, elapsed time.Duration) {
	var b strings.Builder
	b.WriteString("### Go stress\n\n")
	fmt.Fprintf(&b, "%s: %s, -race -shuffle=on, %d workers; %s (predicted %s).\n\n",
		from, countPackages(len(results)), p.workers, elapsed.Round(time.Second), p.predicted().Round(time.Second))
	if len(results) == 0 {
		b.WriteString("Nothing to stress: no Go test, code or fixture the change touches builds here.\n")
	} else {
		b.WriteString("| Package | Runs | What | Why | Test runs | Round time | Result |\n|---|---|---|---|---|---|---|\n")
	}
	for _, res := range results {
		u := res.u
		state := "ok"
		switch {
		case res.failed != nil:
			state = fmt.Sprintf("**FAILED** in round %d", res.failed.Round)
		case res.notRun > 0:
			state = fmt.Sprintf("**%d rounds not run**", res.notRun)
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %d | %s | %s |\n", u.dir, u.runs(), cell(u.what()), cell(u.reasons()),
			res.tests, res.elapsed.Round(time.Second), state)
	}
	if cuts := cutLines(p, results); len(cuts) > 0 {
		b.WriteString("\n**Over budget**: these ran less than planned, or not at all.\n\n")
		for _, c := range cuts {
			fmt.Fprintf(&b, "- %s\n", c)
		}
	}
	for _, res := range results {
		f := res.failed
		switch {
		case f == nil:
			continue
		case f.Round == 0:
			b.WriteString("\n#### The tests don't build\n\nBuild them again from the repository's root:\n\n")
		default:
			fmt.Fprintf(&b, "\n#### `%s` failed: %s\n\nSeed %d, round %d. Run it again from the repository's root:\n\n",
				f.Package, cell(strings.Join(f.Tests, ", ")), f.Seed, f.Round)
		}
		fmt.Fprintf(&b, "````sh\n%s\n````\n\n<details><summary>Output</summary>\n\n````\n%s\n````\n\n</details>\n", f.Command, f.Output)
	}
	if len(p.notes) > 0 {
		b.WriteString("\n<details><summary>Not planned</summary>\n\n")
		for _, n := range p.notes {
			fmt.Fprintf(&b, "- %s\n", n)
		}
		b.WriteString("\n</details>\n")
	}
	_, _ = io.WriteString(w, b.String())
}

// cell keeps a table cell on its line.
func cell(s string) string {
	if s == "" {
		return "-"
	}
	return strings.NewReplacer("|", `\|`, "\n", " ").Replace(s)
}

// writeReport writes the failures as JSON, for the nightly job's issues.
func writeReport(file string, results []*result) error {
	failures := []*failure{}
	for _, res := range results {
		if res.failed != nil {
			failures = append(failures, res.failed)
		}
	}
	data, _ := json.MarshalIndent(struct {
		Failures []*failure `json:"failures"`
	}{failures}, "", "  ")
	if err := os.WriteFile(file, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("writing the report: %w", err)
	}
	return nil
}
