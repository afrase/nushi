package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/afrase/nushi/internal/atomicfile"
)

// timesPath is the table of measured times, from the repository root.
const timesPath = "tools/stress/times.tsv"

// timesHeader opens the table, saying what it is.
const timesHeader = `# Seconds for one run, with -race, of each package's tests (*) and of each
# test that takes half a second or more, measured with every package
# running at once (go test -race -json ./...), as CI's Linux job runs them:
# that job's package times match this Mac's within 2 percent in total.
# tools/stress plans counts and rounds with it; only the plan's sizes
# depend on it. make stress-timings rewrites it.
`

// slowTest is the least time a test is listed for; the rest weigh
// defaultTest each.
const (
	slowTest    = 0.5
	defaultTest = 0.1
)

// times are the table: seconds per package folder, and per test.
type times struct {
	pkg  map[string]float64
	test map[string]map[string]float64
}

// readTimes reads the table at file. A missing table weighs every package
// at defaultPackage: the plan only sizes worse.
func readTimes(file string) (times, error) {
	t := times{pkg: map[string]float64{}, test: map[string]map[string]float64{}}
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return t, fmt.Errorf("reading the times: %w", err)
	}
	lines := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; lines.Scan(); n++ {
		line := lines.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		var secs float64
		if len(fields) == 3 {
			secs, err = strconv.ParseFloat(fields[2], 64)
		}
		if len(fields) != 3 || err != nil || secs < 0 {
			return t, fmt.Errorf("%s:%d isn't <package>\\t<test or *>\\t<seconds>: %q", file, n, line)
		}
		t.set(fields[0], fields[1], secs)
	}
	return t, nil
}

func (t times) set(pkg, test string, secs float64) {
	if test == "*" {
		t.pkg[pkg] = secs
		return
	}
	if t.test[pkg] == nil {
		t.test[pkg] = map[string]float64{}
	}
	t.test[pkg][test] = secs
}

// defaultPackage weighs a package the table doesn't name, when it names
// none: about the median of the suite's packages.
const defaultPackage = 2.0

// pkgSeconds is a package's whole run; one the table lacks (a new one)
// weighs the table's median.
func (t times) pkgSeconds(dir string) float64 {
	if s, ok := t.pkg[dir]; ok {
		return s
	}
	if len(t.pkg) == 0 {
		return defaultPackage
	}
	all := slices.Sorted(maps.Values(t.pkg))
	return all[(len(all)-1)/2]
}

// testsSeconds is one run of tests in dir, no more than the whole
// package's.
func (t times) testsSeconds(dir string, tests []string) float64 {
	var sum float64
	for _, name := range tests {
		if s, ok := t.test[dir][name]; ok {
			sum += s
		} else {
			sum += defaultTest
		}
	}
	return min(sum, max(t.pkgSeconds(dir), defaultTest))
}

// event is a line of go test -json.
type event struct {
	Action  string
	Package string
	Test    string
	Output  string
	Elapsed float64
}

// writeTimes rewrites the table from go test -json reports: each package's
// time and each slow test's, at their mean over the reports. module is
// cut from the import paths, leaving folders.
func writeTimes(file, module string, reports []io.Reader) error {
	sums := map[[2]string][2]float64{}
	for _, r := range reports {
		lines := bufio.NewScanner(r)
		lines.Buffer(make([]byte, 0, 1<<20), 16<<20)
		for lines.Scan() {
			var e event
			if json.Unmarshal(lines.Bytes(), &e) != nil || (e.Action != "pass" && e.Action != "fail") || strings.Contains(e.Test, "/") {
				continue
			}
			dir := strings.TrimPrefix(strings.TrimPrefix(e.Package, module), "/")
			test := e.Test
			if test == "" {
				test = "*"
			}
			k := [2]string{dir, test}
			s := sums[k]
			sums[k] = [2]float64{s[0] + e.Elapsed, s[1] + 1}
		}
		if err := lines.Err(); err != nil {
			return fmt.Errorf("reading a report: %w", err)
		}
	}
	if len(sums) == 0 {
		return errors.New("no package's time in the reports (go test -json)")
	}
	var b strings.Builder
	b.WriteString(timesHeader)
	for _, k := range slices.SortedFunc(maps.Keys(sums), func(a, b [2]string) int {
		if c := strings.Compare(a[0], b[0]); c != 0 {
			return c
		}
		// The package's own line first.
		return strings.Compare(strings.ReplaceAll(a[1], "*", ""), strings.ReplaceAll(b[1], "*", ""))
	}) {
		mean := sums[k][0] / sums[k][1]
		if k[1] != "*" && mean < slowTest {
			continue
		}
		fmt.Fprintf(&b, "%s\t%s\t%.2f\n", k[0], k[1], mean)
	}
	if err := atomicfile.Replace(file, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", file, err)
	}
	return nil
}
