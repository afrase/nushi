package chats

import (
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

func TestCommandSummary(t *testing.T) {
	for script, want := range map[string]string{
		`cd client; flutter test --no-pub && dart analyze`:         "cd; flutter test && dart analyze",
		`cd client && npm run build | tail -10`:                    "cd && npm run build | tail",
		`make preview`:                                             "make preview",
		`cd project; git switch topic && git diff | head`:          "cd; git switch && git diff | head",
		`for n in 1 2; do gh pr checks "$n"; done; tail -5 report`: "for { gh pr checks }; tail",
		`while kill -0 42 2>/dev/null; do sleep 1; done`:           "while kill -0 { sleep }",
		`gh run view 42 --jq '.jobs[] | [.name, .status]'`:         "gh run view",
		"cat <<'END'\nfoo; bar | baz\nEND\ngo test ./...":          "cat; go test ./...",
		`/bin/zsh -lc 'git status && git log -3'`:                  "git status && git log",
		`"$task" --verbose`:                                        scriptLabel,
		`echo 'broken`:                                             scriptLabel,
		`echo ok &`:                                                scriptLabel,
		strings.Repeat("date; ", 30):                               scriptLabel,
	} {
		if got := outline(parseShell(script)); got != want {
			t.Errorf("outline(%q) = %q, want %q", script, got, want)
		}
	}
	it := model.Item{Kind: model.ToolCall, ToolKind: "execute", Title: "cd project …", Input: `{"command":"cd project\ngit status"}`}
	if got, _ := InspectCall(&it); got != "git status" {
		t.Errorf("summary = %q", got)
	}
	it.Kind = model.Permission
	if got, _ := InspectCall(&it); got != "" {
		t.Error("summarized a permission")
	}
}

func TestCommandActivity(t *testing.T) {
	for script, want := range map[string]string{
		`cd gallery && sed -n '1,48p' lib/palette.dart && sed -n '50,$p' lib/palette.dart && head -n 12 colors.dart && rg -n 'swatch' lib/ | head -10 && rg -i border test/`: "Read palette.dart and colors.dart, 2 searches",
		`cat lib/map/view.dart lib/list/view.dart`:                                                       "Read lib/map/view.dart and lib/list/view.dart",
		`cat one two; head -12 three; tail -n 5 four`:                                                    "Read one and 3 more files",
		`rg -n -g '*.dart' 'paint border' lib/ | head -n 20`:                                             "Search for paint border in lib/",
		`rg -n 'button' lib/ -g '*.dart'`:                                                                "Search for button in lib/",
		`rg --files src | head`:                                                                          "List files in src",
		`grep -n 'panel' app test`:                                                                       "Search for panel in 2 paths",
		`cd client; git diff --stat && flutter test --no-pub test/icon_test.dart | tail -10`:             "git diff --stat && flutter test test/icon_test.dart",
		`git status --short && cat notes.md && go test -v ./internal/theme`:                              "git status --short, Read notes.md, go test ./internal/theme",
		`cd client && npm run build | tail -10`:                                                          "npm run build",
		`/bin/zsh -lc 'rg -n FontScale src/'`:                                                            "Search for FontScale in src/",
		strings.Repeat("sed -n '1,4p' colors.dart && rg -n blue lib/ | head -20 && ", 10) + "git status": "Read colors.dart, 10 searches, git status",
		`sed -i.bak 's/blue/green/g' a.txt`:                                                              "sed",
		`sed -n '1p;w output' a.txt`:                                                                     "sed",
		`cat a > b`:                                                                                      "cat",
		`rg -n query src/ | head saved.txt`:                                                              "rg | head",
		`rg --pre transform term src/`:                                                                   "rg",
		`cat file && git push || echo retry`:                                                             "cat && git push || echo",
		`cat a && rm a`:                                                                                  "cat && rm",
		`cat "$(other)"`:                                                                                 "cat",
		`rg pat | sh`:                                                                                    "rg | sh",
		`cat *.txt`:                                                                                      "cat",
		"cat <<'END'\nrg example\nEND":                                                                   "cat",
	} {
		if got := commandSummary(parseShell(script), ""); got != want {
			t.Errorf("%q: got %q, want %q", script, got, want)
		}
	}
}

func TestCompoundCommandActivity(t *testing.T) {
	for script, want := range map[string]string{
		`cd garden; cat src/bed.go | head; rg bulbs src; cat src/seed.go | sed -n '5,25p'; rg rows src`:                                                               "Read bed.go and seed.go, 2 searches",
		`cd garden; sed -n '3,7p' src/bed.go; sed -n '18,24p' src/bed.go; sed -n '1,12p' src/seed.go; rg -n 'grow|plant' src | grep -v _test | head -20; rg rows src`: "Read bed.go and seed.go, 3 searches",
		`cd garden; sed -n '1,10p' src/bed.go; sed -n '11,20p' src/seed.go; sed -n '10p' src/water.go; rg sprouts src | head; rg buds src/*.go`:                       "Read bed.go and 2 more files, Search for sprouts in src, rg",
		`cd garden; cat src/bed.go; rg sprouts | custom; head -n 4 src/seed.go`:                                                                                       "Read bed.go, rg | custom, Read seed.go",
		`cat bed.go; cat seed.go | sed -n '1p;w output'`:                                                                                                              "Read bed.go, cat | sed",
		`cat bed.go; cat seed.go | sed -n '1p' other.go`:                                                                                                              "Read bed.go, cat | sed",
		`cat bed.go; rg seeds | grep sprouts other.go`:                                                                                                                "Read bed.go, rg | grep",
		`cat bed.go; rg seeds | grep "$term"`:                                                                                                                         "Read bed.go, rg | grep",
		`cat bed.go; rg seeds | grep sprouts > matches`:                                                                                                               "Read bed.go, rg | grep",
		`cat bed.go; rg seeds && rm seed.go`:                                                                                                                          "Read bed.go, rg && rm",
		`cat bed.go; "$tool" args`:                                                                                                                                    "Read bed.go, Shell script",
		`cat bed.go; sed -i 's/pink/red/' seed.go; cat water.go`:                                                                                                      "Read bed.go, sed, Read water.go",
		`cd garden && cat bed.go | sed -n '1,10p' && rg rows src | grep -n seed`:                                                                                      "Read bed.go, 2 searches",
		`cat bed.go | sed -n '1p;w output'`:                                                                                                                           "cat | sed",
		`cat bed.go | sed -n '1p' > seed.go`:                                                                                                                          "cat | sed",
		`rg rows src | grep -- '$seed'`:                                                                                                                               "2 searches",
		`rg rows src | rg --pre custom bed`:                                                                                                                           "rg | rg",
		`rg rows src | grep seed | sh`:                                                                                                                                "rg | grep | sh",
		`rg rows src |& grep seed`:                                                                                                                                    "rg |& grep",
		`cat bed.go | sed -n '1p' && rm bed.go`:                                                                                                                       "cat | sed && rm",
		`cat bed.go; cat seed.go && rm seed.go; cat water.go`:                                                                                                         "Read bed.go, cat && rm, Read water.go",
		strings.Repeat("date; ", 30):                                                                                                                                  scriptLabel,
	} {
		if got := commandSummary(parseShell(script), ""); got != want {
			t.Errorf("%q: got %q, want %q", script, got, want)
		}
	}
}

func TestCompoundCommandDescription(t *testing.T) {
	it := model.Item{Kind: model.ToolCall, ToolKind: "execute", Title: "Run", Status: "completed",
		Input: `{"command":"cd garden; cat bed.go; rg seeds src", "description":"Check the garden layout"}`}
	if label, _ := InspectCall(&it); label != "Check the garden layout" {
		t.Errorf("compound label = %q", label)
	}
	it.CommandDescription = "Publish\ngarden changes"
	it.Input = `{"command":"git push && gh pr create"}`
	label, actions := InspectCall(&it)
	if label != "Publish garden changes" || !actions.Push || actions.Creates != 1 || recordedCommand(it.Input) != "git push && gh pr create" {
		t.Errorf("label = %q, actions = %+v, recorded = %q", label, actions, recordedCommand(it.Input))
	}
	it.Input = `{"command":"cd garden; go test ./beds"}`
	if label, _ := InspectCall(&it); label != "go test ./beds" {
		t.Errorf("single task label = %q", label)
	}
}
