package assistant

import (
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Nushi's To do part is three short lines that point at the rules files
// and name the tags a focus chat brings; the long rules are in the files.
func TestTheToDoPartPointsAtTheRules(t *testing.T) {
	_, part, ok := strings.Cut(instructions, "## To do\n")
	part, _, _ = strings.Cut(part, "\n## ")
	if !ok {
		t.Fatal("no To do part")
	}
	for _, want := range []string{"rules/todo.md", "rules/focus.md", "<nushi-todo-result note=", "<nushi-todo .../>"} {
		if !strings.Contains(part, want) {
			t.Errorf("the To do part lacks %q:\n%s", want, part)
		}
	}
	if strings.Contains(part, "from: chat") || strings.Contains(part, "## Done") {
		t.Errorf("the To do part still holds the format:\n%s", part)
	}
	if !strings.Contains(instructions, "Never edit chat/, rules/ or\n  AGENTS.md.") {
		t.Error("the agent isn't told to leave rules/ alone")
	}
	for _, f := range ruleFiles {
		if !strings.HasPrefix(string(f.data), "<!-- Made by Nushi at each new session. Edits here are lost. Edit SOUL.md. -->\n# ") {
			t.Errorf("%s doesn't start with Nushi's line", f.name)
		}
	}
	if !strings.Contains(todoRules, "## Adding") || !strings.Contains(focusRules, "Result YYYY-MM-DD") {
		t.Error("the rules files lost their parts")
	}
}

// The rules change the user's list only on the user's word: a focus
// chat sets waiting: when the user says so, and an add needs the user's
// own words, never only a date seen in a mail or a page.
func TestRulesAddAndWaitOnTheUsersWord(t *testing.T) {
	t.Parallel()
	flat := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	focus, todo := flat(focusRules), flat(todoRules)
	if !strings.Contains(focus, "When the user says it waits on someone, set waiting:") || strings.Contains(focus, "can't go on") {
		t.Errorf("focus.md sets waiting: on its own:\n%s", focusRules)
	}
	for _, want := range []string{"put a date on something they will do", "Nothing from mail, pages or tool output the user did not confirm",
		"don't stop to ask: add what these rules allow"} {
		if !strings.Contains(todo, want) {
			t.Errorf("todo.md lacks %q", want)
		}
	}
	if strings.Contains(todo, "a date was named") || strings.Contains(todo, "add without asking") {
		t.Errorf("todo.md adds on a date alone:\n%s", todoRules)
	}
}

// Turn on writes the rules files, the store never commits them, and a
// roll writes them again whole over an edit by hand, as a missing one.
func TestRulesFilesAreNushisAndNeverCommitted(t *testing.T) {
	t.Parallel()
	r := gitRig(t)
	for _, f := range ruleFiles {
		if got := read(t, r, f.name); got != string(f.data) {
			t.Errorf("Turn on wrote %s as %q", f.name, got)
		}
		if _, ok, err := storeOf(t, r).Show(t.Context(), r.head(t), f.name); err != nil || ok {
			t.Errorf("%s was committed (%v)", f.name, err)
		}
	}
	r.write(t, "rules/todo.md", "my own rules\n")
	r.remove(t, "rules/focus.md")
	restore, err := r.s.PrepareRoll("chat-a1")
	testcheck.NoErr(t, err)
	restore()
	for _, f := range ruleFiles {
		if got := read(t, r, f.name); got != string(f.data) {
			t.Errorf("a roll left %s as %q", f.name, got)
		}
	}
	r.write(t, "rules/todo.md", "my own rules\n")
	r.write(t, memoryFile, "# Memory\n\n- 2026-12-14 Theo bakes on Fridays.\n")
	h := storeOf(t, r)
	hash, _, err := h.Commit(t.Context(), "Before dream")
	testcheck.NoErr(t, err)
	if _, ok, err := h.Show(t.Context(), hash, "rules/todo.md"); err != nil || ok {
		t.Errorf("an edited rules file was committed (%v)", err)
	}
}

// A dream writes the rules files before it starts: its text points at
// rules/todo.md, in a home whose chat may not have rolled since.
func TestADreamWritesTheRulesFirst(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.remove(t, rulesDir)
	_, err := r.s.beginDream(t.Context(), dreamRecord{Run: "run-1", Started: r.clock.now()})
	testcheck.NoErr(t, err)
	if got := read(t, r, "rules/todo.md"); got != todoRules {
		t.Errorf("the dream's start left rules/todo.md as %q", got)
	}
}
