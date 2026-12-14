package assistant

import (
	_ "embed"
	"fmt"
	"strings"
)

// The long rules of To do and of focus chats are files of the home's
// rules/ folder, which the agent reads when it works on the list: in
// AGENTS.md they would take bytes from memory's share of its cap
// (maxAgents), so Nushi's part only points at them. Nushi writes them
// whole with each AGENTS.md, so an edit by hand is lost at the next
// one, and the git store never commits them (excluded).

// rulesDir is the home's folder of the rules files.
const rulesDir = "rules"

// todoRules is how the agent keeps TODO.md: its format, adding, ticking,
// Today's three and notes.
//
//go:embed rules/todo.md
var todoRules string

// focusRules is how a focus chat works on its one item.
//
//go:embed rules/focus.md
var focusRules string

// ruleFiles are the rules files as the home has them: their names there
// and what Nushi writes.
var ruleFiles = []homeFile{
	{name: rulesDir + "/todo.md", data: []byte(todoRules)},
	{name: rulesDir + "/focus.md", data: []byte(focusRules)},
}

// writeRulesLocked writes the rules files whole. Under the home lock.
func (s *Service) writeRulesLocked() error {
	for _, f := range ruleFiles {
		if err := s.writeHomeLocked(f.name, f.data); err != nil {
			return fmt.Errorf("writing %s: %w", f.name, err)
		}
	}
	return nil
}

// withRules is Nushi's part as Settings shows it: the part, then each
// rules file under its name.
func withRules(part string) string {
	var b strings.Builder
	b.WriteString(part)
	for _, f := range ruleFiles {
		b.WriteString("\n" + f.name + ", read when the agent needs it:\n\n" + string(f.data))
	}
	return b.String()
}
