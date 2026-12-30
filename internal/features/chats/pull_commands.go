package chats

import (
	"cmp"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/afrase/nushi/internal/model"
)

// Look only at command positions, not at words in arguments. In particular,
// searching the tree for how a PR is opened can print example PR addresses.
// Keep these rules in step with pull_commands.dart (testdata/pull_calls.json).
const commandStart = `(?m)^[ \t]*(?:(?:env|command|[a-z_][a-z0-9_]*=\S*)[ \t]+)*(?:/[^ \t\n]*/)?`

var (
	gitPushRE   = regexp.MustCompile(commandStart + `git(?:[ \t]+(?:-c[ \t]+[^-\s]\S*|-\S+))*[ \t]+push(?:\s|$)`)
	prCreateRE  = regexp.MustCompile(commandStart + `gh[ \t]+pr[ \t]+create(?:\s|$)`)
	pullTool    = regexp.MustCompile(`^(?:[a-z0-9_.-]+(?:_|\.))?(create_pull_request|merge_pull_request)$`)
	shellPrefix = regexp.MustCompile(`^(?:/[^ ]*/)?(?:bash|zsh|sh|fish) -[a-z]*c `)
)

// callText takes a named MCP tool or the actual script, never a search
// pattern, description or MCP argument. A command's title may be just its
// first line (Deshi); the input is JSON, so a newline there looks like a
// letter n immediately before the next command until decoded.
func callText(it model.Item) string {
	if it.MCPTool != "" {
		return strings.ToLower(it.MCPTool)
	}
	if it.ToolKind != "" && it.ToolKind != "execute" && it.ToolKind != "other" {
		return ""
	}
	var input map[string]json.RawMessage
	_ = json.Unmarshal([]byte(it.Input), &input)
	for _, tool := range []string{it.Tool, it.Title, jsonString(input["tool"]), jsonString(input["name"])} {
		if m := pullTool.FindStringSubmatch(strings.ToLower(tool)); m != nil {
			return m[1]
		}
	}
	for _, key := range []string{"command", "cmd", "CommandLine"} {
		if raw := input[key]; raw != nil {
			return commandLines(commandInput(raw))
		}
	}
	if it.ToolKind != "" && it.ToolKind != "execute" {
		return ""
	}
	return commandLines(strings.TrimPrefix(cmp.Or(it.Title, it.Tool), "$ "))
}

func jsonString(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

// commandInput accepts a script or argv. In argv only a shell's -c
// argument is a script: a single argument to rg containing spaces or a
// newline must not become several words or commands.
func commandInput(raw json.RawMessage) string {
	if script := jsonString(raw); script != "" {
		if prefix := shellPrefix.FindString(script); prefix != "" {
			body := strings.TrimPrefix(script, prefix)
			if len(body) >= 2 && (body[0] == '\'' || body[0] == '"') && body[len(body)-1] == body[0] {
				return body[1 : len(body)-1]
			}
		}
		return script
	}
	var args []string
	if json.Unmarshal(raw, &args) != nil {
		return ""
	}
	if len(args) >= 3 && shellPrefix.MatchString(args[0]+" "+args[1]+" ") {
		return args[2]
	}
	for i, arg := range args {
		if strings.ContainsAny(arg, " \t\n;|&()") {
			args[i] = "_"
		}
	}
	return strings.Join(args, " ")
}

// Mask quoted arguments before splitting at command separators. Consume
// here-documents up to their delimiter lines, not the command after them.
// Group 1 keeps the #number in a merge command. Group 2 is a delimiter.
var shellPart = regexp.MustCompile(`(?s)'[^']*(?:'|$)|"(?:[^"\\]|\\.)*(?:"|$)|\\.|` +
	`(#[0-9]*)[^\n]*|<<<|<<-?[ \t]*['"]?([\w.-]+)['"]?|[;|&()\n]`)

func commandLines(script string) string {
	var lines strings.Builder
	var bodies []string
	for {
		m := shellPart.FindStringSubmatchIndex(script)
		if m == nil {
			lines.WriteString(script)
			return strings.ToLower(lines.String())
		}
		lines.WriteString(script[:m[0]])
		part := script[m[0]:m[1]]
		if m[4] >= 0 {
			bodies = append(bodies, script[m[4]:m[5]])
		}
		replacement := "_"
		if m[2] >= 0 {
			replacement = script[m[2]:m[3]]
		}
		script = script[m[1]:]
		switch part {
		case "\n":
			for _, end := range bodies {
				script = afterBody(script, end)
			}
			bodies = nil
			lines.WriteByte('\n')
		case ";", "|", "&", "(", ")":
			lines.WriteByte('\n')
		case "\\\n": // line continuation
		default:
			lines.WriteString(replacement)
		}
	}
}

func afterBody(script, end string) string {
	for script != "" {
		var line string
		line, script, _ = strings.Cut(script, "\n")
		if strings.TrimLeft(line, "\t") == end {
			break
		}
	}
	return script
}
