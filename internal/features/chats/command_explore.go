package chats

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// A read counts files, not ranges. Searches count invocations, not matches.
type exploration struct {
	files    []string
	searches int
	search   string
}

var (
	printRanges = regexp.MustCompile(`^\s*(?:[0-9]+|\$)(?:,(?:[0-9]+|\$))?p(?:\s*;\s*[0-9]+(?:,(?:[0-9]+|\$))?p)*\s*;?\s*$`)
	searchFlags = regexp.MustCompile(`^-[nHiIsSvFwxlLoUuN]+$`)
)

func (e *exploration) add(a []string) bool {
	args := a[1:]
	switch a[0] {
	case "cat":
	case "head", "tail":
		args = afterLimit(args)
	case "sed":
		// Only numeric print ranges. Other programs can edit files,
		// run commands or write output even without -i.
		if len(args) < 3 || args[0] != "-n" || !printRanges.MatchString(args[1]) {
			return false
		}
		args = args[2:]
	case "rg", "grep":
		label := searchLabel(args)
		if label == "" {
			return false
		}
		e.searches++
		e.search = label
		return true
	default:
		return false
	}
	if len(args) == 0 || !plainTargets(args) {
		return false
	}
	for _, file := range args {
		if !slices.Contains(e.files, file) {
			e.files = append(e.files, file)
		}
	}
	return true
}

func plainTargets(args []string) bool {
	for _, arg := range args {
		if !plainTarget(arg) {
			return false
		}
	}
	return true
}

func plainTarget(file string) bool {
	return !strings.HasPrefix(file, "-") && !strings.ContainsAny(file, "*?[{\\\n\r")
}

// Only skip options whose arity is known. Otherwise a glob or a context
// count could be mistaken for the query.
func searchLabel(args []string) string {
	var words []string
	for len(args) > 0 {
		flag := args[0]
		args = args[1:]
		if flag == "--" {
			words = append(words, args...)
			break
		}
		if !strings.HasPrefix(flag, "-") {
			words = append(words, flag)
			continue
		}
		switch {
		case searchFlags.MatchString(flag), flag == "--hidden", flag == "--no-heading", flag == "--fixed-strings":
		case flag == "-g", flag == "--glob", flag == "-t", flag == "--type", flag == "-C", flag == "-A", flag == "-B", flag == "-m":
			if len(args) == 0 {
				return ""
			}
			args = args[1:]
		default:
			return ""
		}
	}
	return searchWords(words)
}

func searchWords(args []string) string {
	if len(args) == 0 || !plainTargets(args[1:]) {
		return ""
	}
	term := labelText(args[0], 48)
	if term == "" {
		return ""
	}
	label := "Search for " + term
	switch len(args) {
	case 1:
		return label
	case 2:
		return label + " in " + args[1]
	default:
		return fmt.Sprintf("%s in %d paths", label, len(args)-1)
	}
}

func (e *exploration) label() string {
	var parts []string
	if len(e.files) > 0 {
		name := path.Base(e.files[0])
		switch {
		case len(e.files) == 2:
			other := path.Base(e.files[1])
			if name == other {
				name, other = e.files[0], e.files[1]
			}
			name += " and " + other
		case len(e.files) > 2:
			name += fmt.Sprintf(" and %d more files", len(e.files)-1)
		}
		parts = append(parts, "Read "+name)
	}
	if e.searches == 1 {
		parts = append(parts, e.search)
	} else if e.searches > 1 {
		parts = append(parts, fmt.Sprintf("%d searches", e.searches))
	}
	return strings.Join(parts, ", ")
}
