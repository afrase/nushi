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
		"cat <<'END'\nfoo; bar | baz\nEND\ngo test ./...":          "cat; go test",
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
	if got, _ := InspectCall(&it); got != "cd; git status" {
		t.Errorf("summary = %q", got)
	}
	it.Kind = model.Permission
	if got, _ := InspectCall(&it); got != "" {
		t.Error("summarized a permission")
	}
}
