// Command twins checks that a fix names its twins: code copied on
// purpose (an agent's bridge, a config format's writer, a system's file,
// a rule kept in both Go and Dart) is listed in twins.txt in groups, and
// a change that touches some siblings of a group and not the others
// says, in a commit message, what was done for the others:
//
//	Twins: <group>: <what was done, in a few words>
//
// The change is a range, as CI's other jobs read one: a pull request's
// whole branch (from its merge base with -base), a push's own commits
// (-base is the push's before). Each commit is read against its first
// parent; merge commits are never judged and need no line. A sibling
// counts as touched when its code changed: comments, spacing and line
// breaks don't count (a Go file's syntax tree is compared, positions and
// comments aside; Dart, Makefiles and other files by text, without
// comment lines and spacing), nor do a rename that keeps the code, tests,
// fixtures and generated files. A range that touches every sibling of a
// group needs no line. A Twins line may sit in any commit of the range;
// one that names no group, or says fewer than three words, fails.
//
// A change that takes a group, a sibling, a file or a declaration out of
// the list needs a Twins line for that group too, so a list edit can't
// switch the check off for the code beside it; a Twins line may name a
// group the change removed. Otherwise the change is judged by the head's
// list, and every file and declaration it names must be at the head, so
// it can't rot silently. It exits 1 when a line is missing or wrong, or
// the list names what isn't there, and 2 when it can't run.
//
// -history N, or commits as arguments, judges each commit alone with the
// working tree's list and reports which would stop: a measurement, never
// a gate (it exits 0).
//
// Run it from the repository's root: make twins.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// options are the command's flags.
type options struct {
	base, head string
	summary    string
	history    int
	list       string
}

// run is the command, with its exit code.
func run(args []string, stdout, stderr io.Writer) int {
	var o options
	flags := flag.NewFlagSet("twins", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&o.base, "base", "origin/main", "the change starts at the merge base with `rev`")
	flags.StringVar(&o.head, "head", "HEAD", "the change ends at `rev`")
	flags.StringVar(&o.summary, "summary", "", "append the verdict as Markdown to `file` (CI's job summary)")
	flags.IntVar(&o.history, "history", 0, "judge each of the last `n` commits of -head alone, as a measurement")
	flags.StringVar(&o.list, "list", listFile, "with -history, the list to judge by")
	if err := flags.Parse(args); err != nil || o.history < 0 {
		_, _ = fmt.Fprintln(stderr, "usage: twins [-base rev] [-head rev] [-summary file]\n       twins -history n [-head rev] [-list file]\n       twins [-list file] commit...")
		return 2
	}
	r := &repo{root: "."}
	defer r.close()
	if o.history > 0 || flags.NArg() > 0 {
		return measure(r, o, flags.Args(), stdout, stderr)
	}
	return check(r, o, stdout, stderr)
}

// check judges the change from the merge base of -base and -head to
// -head.
func check(r *repo, o options, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		_, _ = fmt.Fprintln(stderr, "twins:", err)
		return 2
	}
	head, err := r.rev(o.head)
	if err != nil {
		return fail(err)
	}
	base, err := r.rev(o.base)
	if err != nil {
		return fail(err)
	}
	out, err := r.git("merge-base", base, head)
	if err != nil {
		return fail(fmt.Errorf("no merge base of %s and %s (fetch more history?)", o.base, o.head))
	}
	from := strings.TrimSpace(string(out))
	groups, data, err := readList(r, head)
	if err != nil {
		_, _ = fmt.Fprintln(stdout, "twins:", err)
		return 1
	}
	baseGroups, baseData, err := readList(r, from)
	if err != nil {
		// The change's tool can't read the base's list: a change to the
		// list's form. What the change drops from it goes unjudged; the
		// change to the tool is in the change for anyone to see.
		_, _ = fmt.Fprintf(stdout, "twins: the base's list doesn't read with this tool, so what the change takes out of it isn't judged: %v\n", err)
		baseGroups, baseData = nil, nil
	}
	if data == nil && baseData == nil {
		_, _ = fmt.Fprintf(stdout, "twins: ok: %.12s has no %s\n", head, listFile)
		return 0
	}
	files, err := r.files(head)
	if err != nil {
		return fail(err)
	}
	rot, err := validate(groups, files, func(name string) ([]byte, error) { return r.show(head, name) })
	if err != nil {
		return fail(err)
	}
	commits, err := r.commits(from, head)
	if err != nil {
		return fail(err)
	}
	known := slices.Concat(groups, slices.DeleteFunc(slices.Clone(baseGroups), func(g *group) bool { return named(groups, g.name) != nil }))
	res, err := judge(r, groups, known, commits)
	if err != nil {
		return fail(err)
	}
	res.drops = dropped(baseGroups, groups, res.moved)
	for _, d := range res.drops {
		d.answer = res.answer(d.group)
	}
	ok := report(stdout, res, rot, from, head)
	if o.summary != "" {
		if err := writeSummary(o.summary, res, rot, from, head); err != nil {
			return fail(err)
		}
	}
	if !ok {
		return 1
	}
	return 0
}

// readList is the list at rev, read, and its text: nil when rev has
// none.
func readList(r *repo, rev string) ([]*group, []byte, error) {
	data, err := r.show(rev, listFile)
	if err != nil || data == nil {
		return nil, nil, err
	}
	groups, err := parseList(data)
	return groups, data, err
}

// measure judges each commit alone against the list in -list, and says
// which would stop.
func measure(r *repo, o options, revs []string, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		_, _ = fmt.Fprintln(stderr, "twins:", err)
		return 2
	}
	data, err := os.ReadFile(o.list)
	if err != nil {
		return fail(err)
	}
	groups, err := parseList(data)
	if err != nil {
		return fail(err)
	}
	if o.history > 0 {
		out, err := r.git("rev-list", "--no-merges", fmt.Sprintf("--max-count=%d", o.history), "--end-of-options", o.head)
		if err != nil {
			return fail(err)
		}
		revs = append(revs, strings.Fields(string(out))...)
	}
	stopped, judged := 0, 0
	for _, rev := range revs {
		c, err := r.one(rev)
		if err != nil {
			return fail(err)
		}
		if c.merge() {
			_, _ = fmt.Fprintf(stdout, "twins: %.12s: a merge, never judged\n", c.id)
			continue
		}
		judged++
		res, err := judge(r, groups, groups, []commit{c})
		if err != nil {
			return fail(err)
		}
		if res.ok() {
			continue
		}
		stopped++
		var why []string
		for _, f := range res.stopped() {
			why = append(why, f.g.name)
		}
		why = append(why, res.problems...)
		subject, _, _ := strings.Cut(c.message, "\n")
		_, _ = fmt.Fprintf(stdout, "twins: would stop %.12s %s\n    %s\n", c.id, cut(subject, 72), strings.Join(why, "; "))
	}
	_, _ = fmt.Fprintf(stdout, "twins: %d of %d commits would stop\n", stopped, judged)
	return 0
}
