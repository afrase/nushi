package chats

import (
	"encoding/json"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/afrase/nushi/internal/model"
)

// recordedCommand reads only the masked input the client receives, never
// LongInput. Like commandTextOf in the app, leave argv and cut JSON alone:
// joining words would lose the quoting of the original command.
func recordedCommand(input string) string {
	var args map[string]json.RawMessage
	if json.Unmarshal([]byte(input), &args) == nil {
		for _, key := range []string{"command", "cmd", "CommandLine"} {
			if s := jsonString(args[key]); s != "" {
				return s
			}
		}
	}
	return ""
}

// CommandSummary outlines the syntax, not which branches ran. Only tool
// rows get this shorthand, never a permission prompt or a copy action.
func CommandSummary(it *model.Item) string {
	if it.Kind != model.ToolCall || !isCommand(*it) {
		return ""
	}
	script := recordedCommand(it.Input)
	if script == "" {
		return ""
	}
	return outline(script)
}

const scriptLabel = "Shell script"

func outline(script string) string {
	if len(script) > rawCap {
		return scriptLabel
	}
	// Codex can wrap the script in /bin/zsh -lc '...'. Look through one
	// literal argument only. Keep the wrapper for display and copying.
	if prefix := shellPrefix.FindString(script); prefix != "" {
		arg := strings.TrimSpace(script[len(prefix):])
		if strings.HasPrefix(arg, "'") && strings.HasSuffix(arg, "'") && strings.Count(arg, "'") == 2 {
			script = arg[1 : len(arg)-1]
		}
	}
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(script), "")
	if err != nil {
		return scriptLabel
	}
	var b shellOutline
	b.sequence(file.Stmts)
	if b.unknown || b.Len() == 0 || b.Len() > 80 {
		return scriptLabel
	}
	return b.String()
}

// Stop at unfamiliar syntax rather than presenting a partial list. In
// particular, don't descend into strings, substitutions or here-documents.
type shellOutline struct {
	strings.Builder
	unknown bool
}

func (b *shellOutline) sequence(stmts []*syntax.Stmt) {
	for i, s := range stmts {
		if i > 0 {
			b.WriteString("; ")
		}
		b.statement(s)
		if b.unknown {
			return
		}
	}
}

func (b *shellOutline) statement(s *syntax.Stmt) {
	if b.unknown || b.Len() > 80 || s.Background || s.Negated {
		b.unknown = true
		return
	}
	switch x := s.Cmd.(type) {
	case *syntax.CallExpr:
		b.call(x.Args)
	case *syntax.BinaryCmd:
		b.statement(x.X)
		b.WriteString(" " + x.Op.String() + " ")
		b.statement(x.Y)
	case *syntax.ForClause:
		b.WriteString("for { ")
		b.sequence(x.Do)
		b.WriteString(" }")
	case *syntax.WhileClause:
		if x.Until {
			b.WriteString("until ")
		} else {
			b.WriteString("while ")
		}
		b.sequence(x.Cond)
		b.WriteString(" { ")
		b.sequence(x.Do)
		b.WriteString(" }")
	default:
		b.unknown = true
	}
}

var commandWord = regexp.MustCompile(`^[a-zA-Z0-9_./+][a-zA-Z0-9_./+-]*$`)

func (b *shellOutline) call(args []*syntax.Word) {
	if len(args) == 0 || !commandWord.MatchString(args[0].Lit()) {
		b.unknown = true
		return
	}
	name := args[0].Lit()
	b.WriteString(name)
	if len(args) < 2 {
		return
	}
	// kill -0 checks for a process, it doesn't signal it.
	if name == "kill" && args[1].Lit() == "-0" {
		b.WriteString(" -0")
		return
	}
	// Keep the task or subcommand so builds and tests are distinct.
	switch name {
	case "git", "go", "gh", "make", "flutter", "dart", "npm", "pnpm", "yarn", "cargo":
	default:
		return
	}
	if sub := args[1].Lit(); commandWord.MatchString(sub) {
		b.WriteString(" " + sub)
		script := (name == "npm" || name == "pnpm" || name == "yarn") && sub == "run"
		if (name == "gh" || script) && len(args) > 2 && commandWord.MatchString(args[2].Lit()) {
			b.WriteString(" " + args[2].Lit())
		}
	}
}
