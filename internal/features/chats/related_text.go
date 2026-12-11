package chats

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// where is what a tool call's path may be relative to: the chat's
// folder, the repository's main folder (an agent in a linked worktree
// makes a sibling from the repository's top, as Nushi's own .worktrees/
// layout has it), and the home folder, for a path with ~/. main and home
// may be "".
type where struct{ folder, main, home string }

// whose is the tool call of the subagent the worktree at path is for, ""
// when none shows: the agent's word first, then the first of the steps to
// name it, in any of the ways a step can, but that a call that had none
// of the path's records before (their calls, before) goes first. of is
// realpath.Of, or the look's own.
func whose(path string, at where, steps []relatedStep, given map[string]string, before []string, of func(string) string) string {
	here := of(path)
	var named []string
	for call, p := range given {
		if of(p) == here {
			named = append(named, call)
		}
	}
	slices.Sort(named) // a forged file can name one worktree twice: the same answer each look
	names := spellings(path, at, of)
	for _, st := range steps {
		if st.names(names) {
			named = append(named, st.call)
		}
	}
	if i := slices.IndexFunc(named, func(call string) bool { return !slices.Contains(before, call) }); i >= 0 {
		return named[i]
	}
	if len(named) > 0 {
		return named[0]
	}
	return ""
}

// spellings are the ways a tool call may name the worktree at path: git's
// path, its real path, the same under the chat's folder as the chat spells
// it, relative to that folder, as Paths are inside it and as a command in
// it would say it, relative to the repository's main folder, as a command
// run there (cd, git -C) would, and with ~/ for the home folder. A
// subagent's steps are read with the same spellings as the chat's own
// agent's commands.
func spellings(path string, at where, of func(string) string) []string {
	resolved := of(path)
	names := []string{path, resolved}
	if rel, err := filepath.Rel(of(at.folder), resolved); err == nil {
		names = append(names, filepath.Join(at.folder, rel), rel)
	}
	if at.main != "" {
		if rel, err := filepath.Rel(of(at.main), resolved); err == nil && rel != "." {
			names = append(names, rel)
		}
	}
	if at.home != "" {
		for _, home := range []string{at.home, of(at.home)} {
			for _, p := range []string{path, resolved} {
				if rel, ok := strings.CutPrefix(p, strings.TrimSuffix(home, "/")+"/"); ok && rel != "" {
					names = append(names, "~/"+rel)
				}
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// names says the step names one of the spellings of a worktree: a file
// in it, or a command with it in it.
func (st relatedStep) names(spelled []string) bool {
	return slices.ContainsFunc(spelled, func(name string) bool {
		return mentions(st.shell, name) || slices.ContainsFunc(st.paths, func(p string) bool {
			return p == name || strings.HasPrefix(p, name+"/")
		})
	})
}

// mentions says text has path in it as a whole path: not the end of a
// longer one, nor the start of a name that goes on (a/b in a/bc), though
// a file under it counts.
func mentions(text, path string) bool {
	for at := 0; path != ""; {
		i := strings.Index(text[at:], path)
		if i < 0 {
			return false
		}
		i += at
		if end := i + len(path); startsPath(text, i) && !namePart(text[end:]) {
			return true
		}
		at = i + 1
	}
	return false
}

// startsPath says a path can start at text[i:]: nothing of a name or a
// folder comes before it, but for a "./".
func startsPath(text string, i int) bool {
	before := strings.TrimSuffix(text[:i], "./")
	if before == "" {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(before)
	return r != '/' && !nameRune(r)
}

// namePart says text goes on with more of a file's name.
func namePart(text string) bool {
	r, n := utf8.DecodeRuneInString(text)
	return n > 0 && nameRune(r)
}

func nameRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.'
}
