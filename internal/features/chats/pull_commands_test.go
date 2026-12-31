package chats

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

func TestPullActions(t *testing.T) {
	for script, want := range map[string]PullActions{
		`env FLAG=1 git -C "$dir" push && gh pr create`:        {Push: true, Creates: 1},
		`url=$(gh pr create --title 'git push'); gh pr create`: {Creates: 2},
		`/bin/zsh -lc "gh pr merge 18 --delete-branch"`:        {Merge: true, MergeNumber: "18"},
		`gh pr merge --squash`:                                 {Merge: true},
		`gh pr merge 9; gh pr merge 8`:                         {Merge: true, MergeNumber: "9"},
		`gh pr merge '#24'`:                                    {Merge: true, MergeNumber: "24"},
		`printf 'x; gh pr merge 7'`:                            {},
		`example() { git push; gh pr create; }`:                {},
		`git "$verb" push`:                                     {},
		`git status && gh pr create 'unfinished`:               {},
		"cat <<EOF\n$(gh pr create)\nEOF\n# gh pr merge 12":    {},
		strings.Repeat("gh pr create; ", model.MaxPulls+2):     {Creates: model.MaxPulls},
	} {
		raw, err := json.Marshal(map[string]string{"command": script})
		testcheck.NoErr(t, err)
		if got := actionsOf(model.Item{Kind: model.ToolCall, Status: "completed", Input: string(raw)}); got != want {
			t.Errorf("%q: got %+v, want %+v", script, got, want)
		}
	}
	if !actionsOf(model.Item{Kind: model.ToolCall, Status: "completed", MCPTool: "merge_pull_request"}).Merge {
		t.Error("missed MCP merge")
	}
}
