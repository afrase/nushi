package otherchats

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/tools"
)

// chat_rename renames the chat it names, or the caller, whose side session
// acts for it, and answers with both titles; nothing counts against the
// request's budget.
func TestChatRename(t *testing.T) {
	for _, tc := range []struct {
		name, args string
		g          tools.Grant
		renamed    string
		want       string
	}{
		{"a chat", `{"id":"review","title":" Cart totals "}`, caller, "review to Cart totals", `{"id":"review","title":"Cart totals","old":"Cart review"}`},
		{"this chat", `{"title":"Spring release"}`, caller, "caller to Spring release", `{"id":"caller","title":"Spring release","old":"Plan the release"}`},
		{"a side session's chat", `{"title":"Spring release"}`, tools.Grant{Chat: "caller", Side: true}, "caller to Spring release",
			`{"id":"caller","title":"Spring release","old":"Plan the release"}`},
		{"from the assistant", `{"id":"old","title":"Footer"}`, tools.Grant{Chat: assistantRecord.ID}, "old to Footer", `{"id":"old","title":"Footer","old":"Fix the footer"}`},
	} {
		s, f := sendSet()
		f.hop = maxHops
		text, err := callAs(t, s, tc.g, renameTool, tc.args)
		if err != nil || text != tc.want || strings.Join(f.renamed, ",") != tc.renamed {
			t.Errorf("%s: %s, %v; renamed %v", tc.name, text, err, f.renamed)
		}
		if len(f.sideAsked) != 0 {
			t.Errorf("%s: took from the budget", tc.name)
		}
	}
}

// The old title an answer gives puts the chat back as it was, one no agent
// may give too: a first prompt as the title, long or on several lines, is
// told cut to a title's size, and that takes the name off. Only a name the
// user gave can be too long to put back, and is told whole.
func TestAnOldTitleCanBePutBack(t *testing.T) {
	prompt := "Fix the menu page.\nThe rye loaf shows twice, " + strings.Repeat("once for each oven, ", 8) + "and the prices are last year's."
	for _, tc := range []struct{ name, title, made, old, back string }{
		{"a short title", "Cart review", "", "Cart review", "Cart review"},
		{"a whole prompt", prompt, "", "Fix the menu page. The rye loaf shows twice, once for each oven, once for each …", ""},
		{"a tab in it", "Bread\tcakes", "", "Bread cakes", ""},
		{"Nushi's own words", "[Nushi] moved", "", "[Nushi] moved", ""},
		{"a generated title", prompt, "Menu page loaves", "Menu page loaves", "Menu page loaves"},
	} {
		s, f := sendSet()
		i := slices.IndexFunc(f.records, func(r model.ChatRecord) bool { return r.ID == "review" })
		f.records[i].Name, f.records[i].Title, f.records[i].GeneratedTitle = "", tc.title, tc.made
		var got renameResult
		call := func(title string) {
			t.Helper()
			args, _ := json.Marshal(map[string]string{"id": "review", "title": title})
			text, err := callAs(t, s, caller, renameTool, string(args))
			if err != nil || json.Unmarshal([]byte(text), &got) != nil {
				t.Fatalf("%s: renamed to %q: %s, %v", tc.name, title, text, err)
			}
		}
		call("Rye labels")
		if got.Old != tc.old || utf8.RuneCountInString(got.Old) > maxTitle {
			t.Errorf("%s: old %q", tc.name, got.Old)
		}
		f.records[i].Name = "Rye labels"
		call(got.Old)
		if want := (renameResult{ID: "review", Title: tc.old, Old: "Rye labels"}); got != want || f.renamed[1] != "review to "+tc.back {
			t.Errorf("%s: put back: %+v, renamed %q", tc.name, got, f.renamed)
		}
	}

	s, f := sendSet()
	i := slices.IndexFunc(f.records, func(r model.ChatRecord) bool { return r.ID == "review" })
	f.records[i].Name = strings.Repeat("Rye labels ", 9) + "for the bakery"
	text, err := callAs(t, s, caller, renameTool, `{"id":"review","title":"Labels"}`)
	if err != nil || !strings.Contains(text, f.records[i].Name) {
		t.Errorf("a long name: %s, %v", text, err)
	}
}

// Every refusal is fixed text, and none renames.
func TestChatRenameRefuses(t *testing.T) {
	for _, tc := range []struct {
		name, args string
		g          tools.Grant
		want       error
	}{
		{"no title", `{"id":"old"}`, caller, errNoTitle},
		{"an empty title", `{"id":"old","title":" "}`, caller, errNoTitle},
		{"two lines", `{"id":"old","title":"Rye\nlabels"}`, caller, errTitle},
		{"a control character", `{"id":"old","title":"Rye\u0007"}`, caller, errTitle},
		{"too long", `{"id":"old","title":"` + strings.Repeat("a", maxTitle+1) + `"}`, caller, errTitle},
		{"Nushi's own tag", `{"id":"old","title":"<nushi-quiet/>"}`, caller, errTitle},
		{"an empty id", `{"id":"","title":"Rye"}`, caller, errRenameArgs},
		{"an id too long", `{"id":"` + strings.Repeat("a", maxID+1) + `","title":"Rye"}`, caller, errRenameArgs},
		{"a key it doesn't take", `{"id":"old","title":"Rye","archive":true}`, caller, errRenameArgs},
		{"no such chat, or a side chat", `{"id":"fork1","title":"Rye"}`, caller, errRenameNoChat},
		{"an archived chat", `{"id":"gone","title":"Rye"}`, caller, errArchived},
		{"the assistant's chat", `{"id":"` + assistantRecord.ID + `","title":"Rye"}`, caller, errRenameAssistant},
		{"the assistant itself", `{"title":"Rye"}`, tools.Grant{Chat: assistantRecord.ID}, errRenameAssistant},
	} {
		s, f := sendSet()
		if _, err := callAs(t, s, tc.g, renameTool, tc.args); err != tc.want { //nolint:errorlint // the very value
			t.Errorf("%s: %v", tc.name, err)
		}
		if len(f.renamed) != 0 {
			t.Errorf("%s: renamed %v", tc.name, f.renamed)
		}
	}
	s, f := sendSet()
	f.renameErr = errors.New("the disk is full")
	if _, err := callAs(t, s, caller, renameTool, `{"title":"Rye"}`); err != errRenameFailed { //nolint:errorlint // the very value
		t.Errorf("a rename that failed: %v", err)
	}
}
