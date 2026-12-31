package chats

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

var (
	pythonName = regexp.MustCompile(`^python(?:[23](?:\.\d+)?)?$`)
	// A literal mention, never evidence that this file was read or changed.
	pythonFile = regexp.MustCompile(`\b(?:Path|open)\(\s*(?:"([\w./ -]{1,60}\.\w{1,10})"|'([\w./ -]{1,60}\.\w{1,10})')\s*[,)]`)
)

func isPython(name string) bool { return pythonName.MatchString(path.Base(name)) }

// A here-document supplies the program only when Python takes its code
// from stdin. With -c, -m or a filename it would be data instead.
func pythonInput(args []string, redirects []*syntax.Redirect) string {
	if len(redirects) != 1 || !isPython(args[0]) {
		return ""
	}
	r := redirects[0]
	if r.N != nil || r.Hdoc == nil || (r.Op != syntax.Hdoc && r.Op != syntax.DashHdoc) {
		return ""
	}
	rest := pythonArgs(args[1:])
	if len(rest) > 0 && rest[0] != "-" {
		return ""
	}
	// Lit refuses substitutions, including those in an unquoted block.
	return r.Hdoc.Lit()
}

func pythonArgs(args []string) []string {
	for len(args) > 0 {
		switch args[0] {
		case "-u", "-B", "-I", "-O", "-E", "-S":
			args = args[1:]
		default:
			return args
		}
	}
	return args
}

func pythonLabel(args []string, body, description string) string {
	args = pythonArgs(args)
	if body != "" {
		return inlinePython(body, description)
	}
	if len(args) == 0 {
		return ""
	}
	switch {
	case args[0] == "-c" && len(args) > 1:
		return inlinePython(args[1], description)
	case args[0] == "-m" && len(args) > 1 && commandWord.MatchString(args[1]):
		if args[1] == "pytest" && len(args) > 2 && plainTarget(args[2]) {
			return "pytest " + args[2]
		}
		return "python -m " + args[1]
	case plainTarget(args[0]):
		return "Python " + args[0]
	default:
		return ""
	}
}

func inlinePython(body, description string) string {
	n := 1 + strings.Count(strings.TrimSuffix(body, "\n"), "\n")
	count := fmt.Sprintf("%d lines", n)
	if n == 1 {
		count = "1 line"
	}
	first, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
	label := "Python"
	switch {
	case description != "":
		label += ": " + description
	case strings.HasPrefix(first, "# "):
		label += " " + labelText(first, 64)
	default:
		if match := pythonFile.FindStringSubmatch(body); match != nil {
			label += " mentions " + match[1] + match[2]
		}
	}
	return label + ", " + count
}
