package chats

import (
	"cmp"
	"encoding/json"
	"path"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/afrase/nushi/internal/model"
)

// PullActions describes syntax in a completed tool call, not which
// branches of the script ran. MergeNumber belongs to the first merge.
type PullActions struct {
	Push        bool
	Creates     uint32
	Merge       bool
	MergeNumber string
}

var (
	pullTool   = regexp.MustCompile(`^(?:[a-z0-9_.-]+(?:_|\.))?(create_pull_request|merge_pull_request)$`)
	shellFlag  = regexp.MustCompile(`^-[a-z]*c$`)
	pullNumber = regexp.MustCompile(`^#?(\d+)$`)
	assignment = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*=`)
)

// InspectCall shares the parsed command between the short label and PR
// detection. Never infer actions from a lossy label or permission prompt.
func InspectCall(it *model.Item) (string, PullActions) {
	if it.Kind != model.ToolCall {
		return "", PullActions{}
	}
	completed := it.Status == "completed"
	if it.MCPTool != "" {
		return "", namedPullTool(strings.ToLower(it.MCPTool), completed)
	}
	if it.ToolKind != "" && it.ToolKind != "execute" && it.ToolKind != "other" {
		return "", PullActions{}
	}
	input := commandFields(it.Input)
	for _, tool := range []string{it.Tool, it.Title, jsonString(input["tool"]), jsonString(input["name"])} {
		if m := pullTool.FindStringSubmatch(strings.ToLower(tool)); m != nil {
			return "", namedPullTool(m[1], completed)
		}
	}
	raw := commandField(input)
	script := jsonString(raw)
	show := script != "" && isCommand(*it)
	if !show && !completed {
		return "", PullActions{}
	}
	if raw == nil && it.ToolKind != "other" {
		script = strings.TrimPrefix(cmp.Or(it.Title, it.Tool), "$ ")
	}
	var actions PullActions
	if script == "" {
		// An argv is already split. Never turn a search pattern into a script.
		var args []string
		if len(raw) == 0 || json.Unmarshal(raw, &args) != nil {
			return "", actions
		}
		if !shellCall(args) {
			actions.command(args)
			return "", actions
		}
		script = args[2]
	}
	file := parseShell(script)
	summary := ""
	if show {
		summary = commandSummary(file, cmp.Or(it.CommandDescription, jsonString(input["description"])))
	}
	if completed && file != nil {
		actions.scan(file)
	}
	return summary, actions
}

func namedPullTool(name string, completed bool) PullActions {
	if completed {
		switch name {
		case "create_pull_request":
			return PullActions{Creates: 1}
		case "merge_pull_request":
			return PullActions{Merge: true}
		}
	}
	return PullActions{}
}

func commandFields(input string) map[string]json.RawMessage {
	var args map[string]json.RawMessage
	if input != "" && json.Unmarshal([]byte(input), &args) != nil {
		return nil
	}
	return args
}

func commandField(input map[string]json.RawMessage) json.RawMessage {
	for _, key := range []string{"command", "cmd", "CommandLine"} {
		if raw := input[key]; raw != nil {
			return raw
		}
	}
	return nil
}

func jsonString(raw json.RawMessage) string {
	if len(raw) == 0 || raw[0] != '"' {
		return ""
	}
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

func shellCall(args []string) bool {
	if len(args) < 3 || !shellFlag.MatchString(args[1]) {
		return false
	}
	switch path.Base(args[0]) {
	case "bash", "zsh", "sh", "fish":
		return true
	}
	return false
}

func parseShell(script string) *syntax.File {
	if len(script) > rawCap {
		return nil
	}
	parser := syntax.NewParser(syntax.Variant(syntax.LangBash))
	file, err := parser.Parse(strings.NewReader(script), "")
	if err != nil {
		return nil
	}
	// Look through one literal shell wrapper (for example, Codex's zsh -lc).
	// The recorded command itself stays unchanged for display and copying.
	if len(file.Stmts) != 1 {
		return file
	}
	call, ok := file.Stmts[0].Cmd.(*syntax.CallExpr)
	if !ok || len(call.Args) < 3 {
		return file
	}
	args := literalArgs(call.Args[:3])
	if !shellCall(args) || args[2] == "" {
		return file
	}
	inner, err := parser.Parse(strings.NewReader(args[2]), "")
	if err != nil {
		return nil
	}
	return inner
}

// Keep nonliteral words in place as unknowns. In particular git -C "$dir"
// push still has a directory argument, but git "$verb" push isn't a push.
func literalArgs(words []*syntax.Word) []string {
	args := make([]string, len(words))
	for i, w := range words {
		args[i] = w.Lit()
		if len(w.Parts) != 1 {
			continue
		}
		switch q := w.Parts[0].(type) {
		case *syntax.SglQuoted:
			if !q.Dollar {
				args[i] = q.Value
			}
		case *syntax.DblQuoted:
			if !q.Dollar && len(q.Parts) == 1 {
				if l, ok := q.Parts[0].(*syntax.Lit); ok {
					args[i] = l.Value
				}
			}
		}
	}
	return args
}

func (a *PullActions) scan(file *syntax.File) {
	syntax.Walk(file, func(node syntax.Node) bool {
		switch n := node.(type) {
		case *syntax.FuncDecl, *syntax.Redirect:
			return false // definitions and here-documents are not command sites
		case *syntax.CallExpr:
			a.command(literalArgs(n.Args))
		}
		return true // include command substitutions such as url=$(gh pr create)
	})
}

func (a *PullActions) command(args []string) {
	for len(args) > 0 && (args[0] == "env" || args[0] == "command" || assignment.MatchString(args[0])) {
		args = args[1:]
	}
	if len(args) < 2 {
		return
	}
	switch strings.ToLower(path.Base(args[0])) {
	case "git":
		a.Push = a.Push || gitPush(args[1:])
	case "gh":
		if len(args) < 3 || !strings.EqualFold(args[1], "pr") {
			return
		}
		switch strings.ToLower(args[2]) {
		case "create":
			a.Creates = min(model.MaxPulls, a.Creates+1)
		case "merge":
			if !a.Merge && len(args) > 3 {
				if m := pullNumber.FindStringSubmatch(args[3]); m != nil {
					a.MergeNumber = m[1]
				}
			}
			a.Merge = true
		}
	}
}

func gitPush(args []string) bool {
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch {
		case arg == "-C" || arg == "-c":
			if len(args) == 0 {
				return false
			}
			args = args[1:]
		case !strings.HasPrefix(arg, "-"):
			return strings.EqualFold(arg, "push")
		}
	}
	return false
}
