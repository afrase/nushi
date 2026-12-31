package chats

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"mvdan.cc/sh/v3/syntax"
)

// commandSummary describes the recorded syntax, not which branches ran.
// Only condense a chain if every part is accounted for. The outline still
// covers loops, unfamiliar tools and conditional commands.
func commandSummary(file *syntax.File, description string) string {
	description = labelText(description, 64)
	if file != nil {
		if label := activityLabel(file, description); label != "" {
			return label
		}
	}
	if description != "" {
		return scriptLabel + ": " + description
	}
	return outline(file)
}

type activityCall struct {
	args []string
	join string
	body string // literal Python on standard input, if any
}

// Keep the left side of an output limit, but not of a pipe into an
// arbitrary command. In particular `rg x | head file` also names a file.
func collectActivity(calls *[]activityCall, stmt *syntax.Stmt, join string) bool {
	if stmt.Background || stmt.Negated {
		return false
	}
	switch c := stmt.Cmd.(type) {
	case *syntax.BinaryCmd:
		if len(stmt.Redirs) != 0 {
			return false
		}
		switch c.Op {
		case syntax.AndStmt:
			return collectActivity(calls, c.X, join) && collectActivity(calls, c.Y, " && ")
		case syntax.OrStmt, syntax.PipeAll:
			return false
		case syntax.Pipe:
			return limitOutput(c.Y) && collectActivity(calls, c.X, join)
		}
	case *syntax.CallExpr:
		args := literalArgs(c.Args)
		if len(c.Assigns) != 0 || len(args) == 0 || slices.Contains(args, "") {
			return false
		}
		call := activityCall{args: args, join: join}
		if len(stmt.Redirs) != 0 {
			call.body = pythonInput(args, stmt.Redirs)
			if call.body == "" {
				return false
			}
		}
		*calls = append(*calls, call)
		return true
	}
	return false
}

func limitOutput(stmt *syntax.Stmt) bool {
	c, ok := stmt.Cmd.(*syntax.CallExpr)
	if !ok || len(c.Assigns) != 0 || stmt.Background || stmt.Negated || len(stmt.Redirs) != 0 {
		return false
	}
	a := literalArgs(c.Args)
	return len(a) > 0 && (a[0] == "head" || a[0] == "tail") && len(afterLimit(a[1:])) == 0
}

func activityLabel(file *syntax.File, description string) string {
	var calls []activityCall
	for _, stmt := range file.Stmts {
		if !collectActivity(&calls, stmt, "; ") {
			return ""
		}
	}
	if len(calls) > 1 && calls[0].args[0] == "cd" && len(calls[0].args) == 2 {
		calls = calls[1:]
	}
	// A description belongs to the whole script, not one step of a chain.
	if len(calls) != 1 {
		description = ""
	}
	return activityChain(calls, description)
}

func activityChain(calls []activityCall, description string) string {
	var label strings.Builder
	var reads exploration
	for _, c := range calls {
		if reads.add(c.args) {
			continue
		}
		task := c.task(description)
		if task == "" {
			return ""
		}
		if group := reads.label(); group != "" {
			appendActivity(&label, ", ", group)
			reads = exploration{}
			c.join = ", "
		}
		appendActivity(&label, c.join, task)
	}
	appendActivity(&label, ", ", reads.label())
	return labelText(label.String(), 96)
}

func appendActivity(b *strings.Builder, join, part string) {
	if part == "" {
		return
	}
	if b.Len() > 0 {
		b.WriteString(join)
	}
	b.WriteString(part)
}

func (c activityCall) task(description string) string {
	a := c.args
	if isPython(a[0]) {
		return pythonLabel(a[1:], c.body, description)
	}
	if len(a) >= 2 && a[0] == "rg" && a[1] == "--files" {
		if len(a) == 3 && plainTarget(a[2]) {
			return "List files in " + a[2]
		}
		if len(a) == 2 {
			return "List files"
		}
	}
	return taskLabel(a)
}

// Don't promote arbitrary arguments to the row. Keep familiar tasks and
// their literal test targets, not a commit message or an option value.
func taskLabel(a []string) string {
	if len(a) < 2 || !commandWord.MatchString(a[1]) {
		return ""
	}
	label := a[0] + " " + a[1]
	switch a[0] {
	case "git", "go", "gh", "make", "flutter", "dart", "npm", "pnpm", "yarn", "cargo":
	default:
		return ""
	}
	if len(a) == 2 {
		return label
	}
	switch label {
	case "git diff", "git status":
		if slices.Contains([]string{"--stat", "--short", "-s", "--name-only", "--cached"}, a[2]) {
			return label + " " + a[2]
		}
	case "go test", "flutter test", "dart test", "dart analyze", "cargo test":
		for _, arg := range a[2:] {
			if commandWord.MatchString(arg) {
				return label + " " + arg
			}
			if arg != "--no-pub" && arg != "-v" && !strings.Contains(arg, "=") {
				break
			}
		}
	case "npm run", "pnpm run", "yarn run":
		if commandWord.MatchString(a[2]) {
			return label + " " + a[2]
		}
	default:
		if a[0] == "gh" && commandWord.MatchString(a[2]) {
			return label + " " + a[2]
		}
	}
	return label
}

// One printable line, cut on a character boundary. This is only for the
// label; the command itself keeps its quoting, whitespace and line breaks.
func labelText(s string, limit int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) || unicode.IsSpace(r) }), " ")
	runes := []rune(s)
	if len(runes) > limit {
		return string(runes[:limit-1]) + "…"
	}
	return s
}

var (
	lineCount = regexp.MustCompile(`^-n?\d+$`)
	numberArg = regexp.MustCompile(`^\d+$`)
)

func afterLimit(args []string) []string {
	switch {
	case len(args) > 0 && lineCount.MatchString(args[0]):
		return args[1:]
	case len(args) > 1 && args[0] == "-n" && numberArg.MatchString(args[1]):
		return args[2:]
	}
	return args
}
