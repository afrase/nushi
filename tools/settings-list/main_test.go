package main

import (
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/usersettings"
)

// Each setting is written whole, its strings as Dart reads them: a
// quote, a backslash and a dollar escaped, so no text becomes code.
func TestDart(t *testing.T) {
	if got := str(`it's $x \ ok`); got != `'it\'s \$x \\ ok'` {
		t.Errorf("str: %s", got)
	}
	out, err := dart(usersettings.List())
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(out), "  SettingInfo(\n"); n != len(usersettings.List()) {
		t.Errorf("%d settings written, %d listed", n, len(usersettings.List()))
	}
	for _, want := range []string{"    id: 'terminal.fontSize',\n", "    defaultJson: '12.5',\n", "    minimum: 10,\n", "    defaultJson: '[\"github-actions\"]',\n"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("no %q", want)
		}
	}
}
