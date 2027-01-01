package chats

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"mvdan.cc/sh/v3/syntax"
)

// commandSummary describes the recorded syntax, not which branches ran.
// Prefer the agent’s purpose for a sequence. An outline is the last resort
// for statements we can’t describe from the recorded arguments.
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

// Keep an unfamiliar pipeline or conditional intact without throwing away
// recognizable statements on either side of it.
func activityLabel(file *syntax.File, description string) string {
	var steps []commandStep
	matched := false
	for _, stmt := range file.Stmts {
		if group := describeStatement(stmt, description); len(group) > 0 {
			group[0].join = "; "
			steps = append(steps, group...)
			matched = matched || !group[0].directory || len(group) > 1
			continue
		}
		if len(file.Stmts) == 1 {
			return ""
		}
		var b shellOutline
		b.statement(stmt)
		steps = append(steps, commandStep{label: b.label(), join: "; "})
	}
	if !matched {
		return ""
	}
	if len(steps) > 1 && steps[0].directory {
		steps = steps[1:]
	}
	// A description belongs to the whole job, not one step in the middle.
	if description != "" && len(steps) > 1 {
		return description
	}
	return activityChain(steps)
}

func activityChain(steps []commandStep) string {
	var label strings.Builder
	var reads exploration
	for _, step := range steps {
		if step.label == "" {
			reads.add(step)
			continue
		}
		if group := reads.label(); group != "" {
			appendActivity(&label, ", ", group)
			reads = exploration{}
			step.join = ", "
		}
		appendActivity(&label, step.join, step.label)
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
