package model

import "testing"

// Switch refuses with the list's why before it looks for the skill, as a
// settings file that doesn't read can change which skills are listed.
func TestSkillsSwitch(t *testing.T) {
	l := Skills{Skills: []Skill{{Name: "mine", Source: "user"}}}
	if s, err := l.Switch("Codex", "user", "mine"); err != nil || s.Name != "mine" {
		t.Errorf("found: %v, %v", s, err)
	}
	if _, err := l.Switch("Codex", "project", "mine"); err == nil || err.Error() != `Codex has no project skill "mine" here` {
		t.Errorf("missing: %v", err)
	}
	l.NoSwitch = "config.toml doesn't read"
	for _, name := range []string{"mine", "other"} {
		if _, err := l.Switch("Codex", "user", name); err == nil || err.Error() != l.NoSwitch {
			t.Errorf("%s with no switch: %v", name, err)
		}
	}
}
