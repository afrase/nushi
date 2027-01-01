package chats

import (
	"slices"

	"mvdan.cc/sh/v3/syntax"
)

// Each rule sees the original AST node. args is a convenience for simple
// literal calls, never an expansion of variables, redirects or substitutions.
type commandNode struct {
	stmt        *syntax.Stmt
	args        []string
	description string
}

// Reads and searches group with adjacent steps. Other steps stand alone.
type commandStep struct {
	files     []string
	search    string
	label     string
	join      string
	directory bool
}

// First match wins. A rule returns nil if it cannot account for the whole
// statement. Only the outer sequence may fall back to an outline.
func describeStatement(stmt *syntax.Stmt, description string) []commandStep {
	if stmt.Background || stmt.Negated {
		return nil
	}
	n := commandNode{stmt: stmt, description: description}
	if len(stmt.Redirs) == 0 {
		n.args = literalCall(stmt)
	}
	for _, rule := range [...]func(commandNode) []commandStep{
		andRule,
		pipeRule,
		pythonRule,
		readRule,
		listFilesRule,
		searchRule,
		taskRule,
	} {
		if steps := rule(n); len(steps) != 0 {
			return steps
		}
	}
	return nil
}

func literalCall(stmt *syntax.Stmt) []string {
	c, ok := stmt.Cmd.(*syntax.CallExpr)
	if !ok || len(c.Assigns) != 0 || len(c.Args) == 0 {
		return nil
	}
	args := literalArgs(c.Args)
	if slices.Contains(args, "") {
		return nil
	}
	return args
}

func andRule(n commandNode) []commandStep {
	b, ok := n.stmt.Cmd.(*syntax.BinaryCmd)
	if !ok || b.Op != syntax.AndStmt || len(n.stmt.Redirs) != 0 {
		return nil
	}
	left := describeStatement(b.X, n.description)
	if len(left) == 0 {
		return nil
	}
	right := describeStatement(b.Y, n.description)
	if len(right) == 0 {
		return nil
	}
	right[0].join = " && "
	return append(left, right...)
}

// Only omit filters that select lines from stdin. A piped search counts as
// another search, but cannot name an additional input file.
func pipeRule(n commandNode) []commandStep {
	b, ok := n.stmt.Cmd.(*syntax.BinaryCmd)
	if !ok || b.Op != syntax.Pipe || len(n.stmt.Redirs) != 0 {
		return nil
	}
	if b.Y.Background || b.Y.Negated || len(b.Y.Redirs) != 0 {
		return nil
	}
	a := literalCall(b.Y)
	if len(a) == 0 {
		return nil
	}
	switch a[0] {
	case "head", "tail":
		if len(afterLimit(a[1:])) == 0 {
			return describeStatement(b.X, n.description)
		}
	case "sed":
		if len(a) == 3 && printOnly(a[1:]) {
			return describeStatement(b.X, n.description)
		}
	case "rg", "grep":
		words := searchOperands(a[1:])
		label := searchWords(words)
		if len(words) != 1 || label == "" {
			return nil
		}
		if left := describeStatement(b.X, n.description); len(left) > 0 {
			return append(left, commandStep{search: label})
		}
	}
	return nil
}

func pythonRule(n commandNode) []commandStep {
	a := n.args
	var body string
	if len(n.stmt.Redirs) != 0 {
		a = literalCall(n.stmt)
		if len(a) == 0 {
			return nil
		}
		body = pythonInput(a, n.stmt.Redirs)
		if body == "" {
			return nil
		}
	}
	if len(a) == 0 || !isPython(a[0]) {
		return nil
	}
	return namedStep(pythonLabel(a[1:], body, n.description))
}

func listFilesRule(n commandNode) []commandStep {
	a := n.args
	if len(a) < 2 || a[0] != "rg" || a[1] != "--files" {
		return nil
	}
	if len(a) == 3 && plainTarget(a[2]) {
		return namedStep("List files in " + a[2])
	}
	if len(a) == 2 {
		return namedStep("List files")
	}
	return nil
}

func taskRule(n commandNode) []commandStep {
	if len(n.args) == 2 && n.args[0] == "cd" {
		return []commandStep{{label: "cd", directory: true}}
	}
	return namedStep(taskLabel(n.args))
}

func namedStep(label string) []commandStep {
	if label == "" {
		return nil
	}
	return []commandStep{{label: label}}
}
