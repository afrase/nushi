package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// where says a sibling's parts, as the list names them.
func (s sibling) where() string {
	var out []string
	for _, p := range s.parts {
		out = append(out, strings.Join(append([]string{p.path}, p.names...), " "))
	}
	return strings.Join(out, "; ")
}

// touchedLine says what a sibling's touches were.
func touchedLine(label string, touches []touch) string {
	var at []string
	for _, t := range touches {
		s := t.file
		if len(t.names) > 0 {
			s += " (" + strings.Join(t.names, ", ") + ")"
		}
		at = append(at, s+" in "+t.commit[:min(12, len(t.commit))])
	}
	slices.Sort(at)
	return label + ": " + strings.Join(slices.Compact(at), "; ")
}

// report prints the verdict, last, and says whether it passed. Every
// line starts with "twins:" or spacing, so nothing a commit says can
// read as a CI runner's command.
func report(w io.Writer, res result, rot []string, from, head string) bool {
	p := func(format string, args ...any) { _, _ = fmt.Fprintf(w, format+"\n", args...) }
	for _, f := range res.findings {
		switch {
		case !f.partial():
			p("twins: %s: every sibling touched", f.g.name)
		case f.answer != nil:
			p("twins: %s: %.12s says: %s", f.g.name, f.answer.commit, cut(f.answer.said, 200))
		}
	}
	for _, f := range res.stopped() {
		var touched, others []string
		for _, s := range f.g.siblings {
			if t := f.touched[s.label]; t != nil {
				touched = append(touched, touchedLine(s.label, t))
			}
		}
		for _, s := range f.untouched() {
			others = append(others, s.label)
		}
		p("twins: %s: the change touches some copies of this and not the others.", f.g.name)
		p("    What they share: %s", f.g.rule)
		p("    Why a group: %s", strings.Join(f.g.seen, "; "))
		p("    Touched:")
		for _, t := range touched {
			p("      %s", t)
		}
		p("    Not touched:")
		for _, s := range f.untouched() {
			p("      %s: %s", s.label, s.where())
		}
		p("    Look at each, fix it there too if the fix applies, then add this line to a commit message of the change:")
		p("      Twins: %s: <what was done for %s, in a few words>", f.g.name, strings.Join(others, " and "))
	}
	for _, d := range res.drops {
		if d.answer != nil {
			p("twins: %s: taken out of the list (%s); %.12s says: %s", d.group, strings.Join(d.what, "; "), d.answer.commit, cut(d.answer.said, 200))
		}
	}
	for _, d := range res.unanswered() {
		p("twins: %s: the change takes this out of %s:", d.group, listFile)
		for _, w := range d.what {
			p("      %s", w)
		}
		p("    A list edit beside a fix could switch the check off for it. Say why it goes in a commit message of the change:")
		p("      Twins: %s: <why it goes, in a few words>", d.group)
	}
	for _, problem := range res.problems {
		p("twins: a Twins line: %s", problem)
	}
	for _, problem := range rot {
		p("twins: %s names what isn't there: %s (update the list in the same change)", listFile, problem)
	}
	stopped := len(res.stopped()) + len(res.unanswered())
	switch {
	case stopped+len(res.problems)+len(rot) == 0:
		p("twins: ok: %d commits from %.12s to %.12s, %d groups touched", res.commits, from, head, len(res.findings))
		return true
	default:
		p("twins: failed: %d groups need a Twins line, %d Twins lines are wrong, %d list entries are gone (%s; docs/agents/conventions.md's Twins)",
			stopped, len(res.problems), len(rot), listFile)
		return false
	}
}

// writeSummary appends the verdict to CI's job summary. What commits say
// goes in only as code, cut and without backticks.
func writeSummary(name string, res result, rot []string, from, head string) error {
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // CI's summary file
	if err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### Twins\n\n%d commits from `%.12s` to `%.12s`. ", res.commits, from, head)
	switch {
	case res.ok() && len(rot) == 0 && len(res.findings) == 0 && len(res.drops) == 0:
		b.WriteString("No twin group touched.\n")
	case res.ok() && len(rot) == 0:
		b.WriteString("Every group touched is answered for.\n")
	default:
		b.WriteString("**Failed**: the job's log says what to add.\n")
	}
	if len(res.findings) > 0 {
		b.WriteString("\n| Group | Touched | Not touched | Answer |\n|---|---|---|---|\n")
		for _, x := range res.findings {
			var touched, others []string
			for _, s := range x.g.siblings {
				if x.touched[s.label] != nil {
					touched = append(touched, s.label)
				}
			}
			for _, s := range x.untouched() {
				others = append(others, s.label)
			}
			answer := "every sibling touched"
			switch {
			case x.partial() && x.answer != nil:
				answer = fmt.Sprintf("`%.12s`: %#q", x.answer.commit, strings.ReplaceAll(cut(x.answer.said, 160), "`", "'"))
			case x.partial():
				answer = "**no Twins line**"
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", x.g.name, strings.Join(touched, ", "), strings.Join(others, ", "), strings.ReplaceAll(answer, "|", "/"))
		}
	}
	for _, d := range res.drops {
		answer := "**no Twins line**"
		if d.answer != nil {
			answer = fmt.Sprintf("`%.12s`: %#q", d.answer.commit, strings.ReplaceAll(cut(d.answer.said, 160), "`", "'"))
		}
		fmt.Fprintf(&b, "\n- %s: taken out of the list: %s; %s", d.group, strings.ReplaceAll(strings.Join(d.what, "; "), "`", "'"), answer)
	}
	for _, p := range res.problems {
		fmt.Fprintf(&b, "\n- Twins line: `%s`", strings.ReplaceAll(cut(p, 200), "`", "'"))
	}
	for _, p := range rot {
		fmt.Fprintf(&b, "\n- The list names what isn't there: %s", p)
	}
	b.WriteString("\n")
	_, err = f.WriteString(b.String())
	return errors.Join(err, f.Close())
}
