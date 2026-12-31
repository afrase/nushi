package chats

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

func TestPythonActivity(t *testing.T) {
	for script, want := range map[string]string{
		"cd garden && python3 - <<'PY'\nfrom pathlib import Path\np = Path(\"data/seed.json\")\nprint(p)\nPY": "Python mentions data/seed.json, 3 lines",
		"python <<'END'\n# Count seeds\n\nprint(5)\nEND":                                                      "Python # Count seeds, 3 lines",
		"python3 - <<PY\nprint(42)\nPY":                                                                       "Python, 1 line",
		"python3 - <<'PY'\nprint('git push')\nPY\ngit status":                                                 "Python, 1 line; git status",
		"python3 - <<'PY'\nimport os\nopen(os.environ['SEEDS'])\nPY":                                          "Python, 2 lines",
		"python3 - <<PY\n$body\nPY":                                                                           "python3",
		"python3 worker.py <<'END'\n# not Python\nEND":                                                        "python3",
		`python3 -c 'print(42)'`:                                                                              "Python, 1 line",
		`python3 -c "open('notes.txt', 'w')"`:                                                                 "Python mentions notes.txt, 1 line",
		`python3 -c 'open("notes.txt" + suffix)'`:                                                             "Python, 1 line",
		`python3 -c "$body"`:                                                                                  "python3",
		`python3 -m pytest tests/test_seed.py -q`:                                                             "pytest tests/test_seed.py",
		`python -m json.tool`:                                                                                 "python -m json.tool",
		`env/bin/python3.12 -u scripts/check.py`:                                                              "Python scripts/check.py",
		`python3 -c 'print(42)' > numbers`:                                                                    "python3",
	} {
		if got := commandSummary(parseShell(script), ""); got != want {
			t.Errorf("%q: got %q, want %q", script, got, want)
		}
	}
}

func TestActivityHints(t *testing.T) {
	const body = "python3 - <<'PY'\n# Test the orchard\nprint('git push')\nPY"
	item := model.Item{Kind: model.ToolCall, ToolKind: "execute", Title: "python3", Status: "completed"}
	for _, key := range []string{"command", "cmd", "CommandLine"} {
		item.Input = testcheck.JSON(t, map[string]string{key: body, "description": "Count\npears"})
		if got, actions := InspectCall(&item); got != "Python: Count pears, 2 lines" || actions != (PullActions{}) || recordedCommand(item.Input) != body {
			t.Errorf("%s: %q, %+v", key, got, actions)
		}
	}
	item.Input = `{"command":"if test -f pears; then cat pears; fi"}`
	item.CommandDescription = "List pears"
	if got, _ := InspectCall(&item); got != "Shell script: List pears" {
		t.Error(got)
	}
	item.Input = `{"command":"git status"}`
	if got, _ := InspectCall(&item); got != "git status" {
		t.Error(got)
	}
	item.Input = `{"command":"cat` // Neither a cut command nor a permission gets an inferred label.
	item.LongInput = `{"command":"git push"}`
	if got, _ := InspectCall(&item); got != "" {
		t.Error(got)
	}
	item.Input = `{"command":"python -c 'print(1)'"}`
	item.CommandDescription = strings.Repeat("é", 100)
	if got, _ := InspectCall(&item); !utf8.ValidString(got) || utf8.RuneCountInString(got) > 96 || !strings.HasSuffix(got, "…, 1 line") {
		t.Error(got)
	}
	item.Kind = model.Permission
	if got, _ := InspectCall(&item); got != "" {
		t.Error(got)
	}
}
