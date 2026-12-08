package chats

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// whose is the tool call of the subagent the worktree at path is for, ""
// when none shows: the agent's word first, then the first of the steps to
// name it, in any of the ways a step can, but that a call that had none
// of the path's records before (their calls, before) goes first. of is
// realpath.Of, or the look's own.
func whose(path, folder string, steps []relatedStep, given map[string]string, before []string, of func(string) string) string {
	here := of(path)
	var named []string
	for call, p := range given {
		if of(p) == here {
			named = append(named, call)
		}
	}
	slices.Sort(named) // a forged file can name one worktree twice: the same answer each look
	names := spellings(path, folder, of)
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
// it, and relative to that folder, as Paths are inside it and as a
// command in it would say it.
func spellings(path, folder string, of func(string) string) []string {
	names := []string{path, of(path)}
	if rel, err := filepath.Rel(of(folder), of(path)); err == nil {
		names = append(names, filepath.Join(folder, rel), rel)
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
