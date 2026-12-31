package usersettings

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// Every entry of the list is whole: a dotted id in lower camel case,
// once; a known type, whose default it takes; a description; the program
// that uses it; and its key in that program's old file, once.
func TestListEntriesAreWhole(t *testing.T) {
	id := regexp.MustCompile(`^[a-z][a-zA-Z0-9]*(\.[a-z][a-zA-Z0-9]*)+$`)
	ids, olds := map[string]bool{}, map[string]bool{}
	if len(List()) == 0 {
		t.Fatal("no settings")
	}
	for _, s := range List() {
		if !id.MatchString(s.ID) || ids[s.ID] {
			t.Errorf("%q: an id is dotted, lower camel case, and once", s.ID)
		}
		ids[s.ID] = true
		if why := s.Check(s.Default); why != "" {
			t.Errorf("%s: its default: %s", s.ID, why)
		}
		if s.Description == "" || !strings.HasSuffix(s.Description, ".") || s.Row == "" {
			t.Errorf("%s: a description in a sentence, and its row", s.ID)
		}
		for _, v := range s.Values {
			// A list's values are its items'.
			if s.Type == StringList || s.Type == StringListMap {
				q, _ := json.Marshal(v)
				v = "[" + string(q) + "]"
				if s.Type == StringListMap {
					v = `{"a": ` + v + "}"
				}
			}
			if s.Type != Enum && s.Check(json.RawMessage(v)) != "" {
				t.Errorf("%s: its value %s isn't one it takes", s.ID, v)
			}
		}
		if s.Program != App && s.Program != Daemon {
			t.Errorf("%s: program %q", s.ID, s.Program)
		}
		if s.OldFile != "" && s.Program != Daemon {
			t.Errorf("%s: only the daemon's services keep a file of their own", s.ID)
		}
		if old := s.Program + " " + s.OldFile + " " + s.Old; s.Old == "" {
			if !strings.HasPrefix(s.ID, "deshi.") && s.ID != GenerateTitles && s.ID != TitleModel { // newer than the old files
				t.Errorf("%s: its key in the old file", s.ID)
			}
		} else if olds[old] {
			t.Errorf("%s: its old key %q is once", s.ID, s.Old)
		} else {
			olds[old] = true
		}
		if got, ok := Lookup(s.ID); !ok || got.ID != s.ID {
			t.Errorf("%s: Lookup", s.ID)
		}
	}
}

// A value is checked against its setting's type and bounds, in words
// that name the setting.
func TestCheck(t *testing.T) {
	for _, c := range []struct {
		id, value, why string
	}{
		{"appearance.chatFullWidth", `true`, ""},
		{"appearance.chatFullWidth", `"true"`, "appearance.chatFullWidth is true or false"},
		{"appearance.chatFullWidth", `null`, "appearance.chatFullWidth is true or false"},
		{"appearance.mode", `"dark"`, ""},
		{"appearance.mode", `"dim"`, `appearance.mode is one of "system", "light" or "dark"`},
		{"terminal.fontSize", `13`, ""},
		{"terminal.fontSize", `40`, "terminal.fontSize is a number from 10 to 20"},
		{"terminal.fontSize", `"13"`, "terminal.fontSize is a number from 10 to 20"},
		{"chats.sleepAfterMinutes", `60`, ""},
		{"chats.sleepAfterMinutes", `525600`, ""},
		{"chats.sleepAfterMinutes", `1.5`, "chats.sleepAfterMinutes is a whole number from 0 to 525600"},
		{"chats.sleepAfterMinutes", `-1`, "chats.sleepAfterMinutes is a whole number from 0 to 525600"},
		{"chats.sleepAfterMinutes", `200000000`, "chats.sleepAfterMinutes is a whole number from 0 to 525600"},
		{"chats.sleepAfterMinutes", `3e10`, "chats.sleepAfterMinutes is a whole number from 0 to 525600"},
		{"history.deleteCopiesAfterDays", `36500`, ""},
		{"remote.relay", `"wss://relay.example.com"`, ""},
		{"remote.relay", `"ws://localhost:8443/"`, ""},
		{"remote.relay", `null`, ""},
		{"remote.relay", `"https://relay.example.com"`, "remote.relay is a ws:// or wss:// URL or null"},
		{"remote.relay", `"relay.example.com"`, "remote.relay is a ws:// or wss:// URL or null"},
		{"remote.relay", `""`, "remote.relay is one line of text, without blanks around it"},
		{"deshi.instructions", `"Bake at noon.\nNever before."`, ""},
		{"deshi.instructions", `"` + strings.Repeat("ü", 8001) + `"`, "deshi.instructions is at most 8000 characters"},
		{"deshi.instructions", `"For {{.ProjectName}}: {{if .InGit}}Check changes.{{end}}"`, ""},
		{"deshi.instructions", `"{{if .InGit}}ok{{else}}{{.Missing}}{{end}}"`, "deshi.instructions cannot be used: Go template, line 1: unknown field"},
		{"deshi.prompt", `"Start here.\n{{if .InGit}}"`, "deshi.prompt cannot be used: Go template, line 2: check the syntax between {{ and }}"},
		{"deshi.prompt", `null`, ""},
		{"deshi.prompt", `"You bake in {folder}.\n"`, ""},
		{"deshi.prompt", `"` + strings.Repeat("ü", 32001) + `"`, "deshi.prompt is at most 32000 characters"},
		{"files.tabSize", `8`, ""},
		{"files.tabSize", `8.0`, ""},
		{"files.tabSize", `3`, "files.tabSize is one of 2, 4 or 8"},
		{"files.tabSize", `"4"`, "files.tabSize is a whole number"},
		{"files.treePosition", `"left"`, ""},
		{"files.treePosition", `"top"`, `files.treePosition is one of "automatic", "left" or "right"`},
		{"history.deleteCopiesAfterDays", `200000`, "history.deleteCopiesAfterDays is a whole number from 0 to 36500"},
		{"fonts.code", `null`, ""},
		{"fonts.code", `"Fira Code"`, ""},
		{"fonts.code", `" Fira"`, "fonts.code is one line of text, without blanks around it"},
		{"fonts.code", `"` + strings.Repeat("a", 101) + `"`, "fonts.code is at most 100 characters"},
		{"fonts.code", `7`, "fonts.code is a string or null"},
		{"fonts.code", "\"Fira \xc3\"", "fonts.code isn't valid UTF-8 text"},
		{"github.replyCardAsks", "{\"thread\": \"caf\xe9\"}", "github.replyCardAsks isn't valid UTF-8 text"},
		{"github.reviewBots.logins", `["review-bot", "lint-bot"]`, ""},
		{"github.reviewBots.logins", `"review-bot"`, "github.reviewBots.logins is a list of strings"},
		{"github.reviewBots.logins", `["a", null]`, "github.reviewBots.logins is a list of strings"},
		{"github.reviewBots.logins", `["a\nb"]`, "github.reviewBots.logins is a list of strings, each one line of text, without blanks around it"},
		{"github.replyCardAsks", `{"thread": "Fix it\nand say so."}`, ""},
		{"github.replyCardAsks", `{"other": "x"}`, `github.replyCardAsks has other, which isn't one of "thread", "changes", "finding", "check" or "comment"`},
		{"github.replyCardAsks", `{"thread": 1}`, "github.replyCardAsks is an object of strings"},
		{"github.replyCardAsks", `[]`, "github.replyCardAsks is an object of strings"},
		{"github.replyCardAsks", `{`, "github.replyCardAsks isn't a JSON value"},
		{"sidebar.rowShows", `["time", "status", "model"]`, ""},
		{"sidebar.rowShows", `["status", "color"]`, `sidebar.rowShows is a list of strings, each one of "status", "agent", "branch", "project", "time" or "model"`},
		{"sidebar.groupBy", `"folder"`, `sidebar.groupBy is one of "project", "date", "status", "agent", "worktree" or "none"`},
		{"github.inbox.updatedWithinDays", `365`, ""},
		{"github.inbox.updatedWithinDays", `7`, "github.inbox.updatedWithinDays is one of 30, 90, 365 or 0"},
		{"github.inbox.hidden", `{"github.com": ["octo/tools", "acme"]}`, ""},
		{"github.inbox.hidden", `{"github.com": "octo/tools"}`, "github.inbox.hidden is an object of lists of strings"},
		{"github.inbox.owners", `{"github.com": [""]}`, "github.inbox.owners is an object of lists of strings, each one line of text, without blanks around it"},
		{"sidebar.projectSorts", `{"/home/dev/garden": ["name", "ascending"], "": ["updated"]}`, ""},
		{"sidebar.projectSorts", `{"/home/dev/garden": ["by size"]}`, `sidebar.projectSorts is an object of lists of strings, each one of "manual", "updated", "created", "name" or "ascending"`},
		{"jira.lists.assignee", `{"garden.example.net sprint": ["person", "acct-7", "Rowan Hale"]}`, ""},
		{"jira.lists.assignee", `{"garden.example.net sprint": "me"}`, "jira.lists.assignee is an object of lists of strings"},
		{"usage.range", `"year"`, `usage.range is one of "week", "month", "quarter" or "all"`},
		// The keys: only their shape is checked here. A name this daemon
		// doesn't know is a newer app's shortcut, kept; whether a key can
		// be read or clashes, only the app can tell.
		{"keyboard.shortcuts", `{"newChat": "Shift+Cmd+K", "pin": ""}`, ""},
		{"keyboard.shortcuts", `{"aLaterShortcut": "Cmd+J", "newChat": "not a key"}`, ""},
		{"keyboard.shortcuts", `{"pin": false}`, "keyboard.shortcuts is an object of strings"},
		{"keyboard.shortcuts", `["Cmd+J"]`, "keyboard.shortcuts is an object of strings"},
		{"keyboard.shortcuts", `{"pin": "` + strings.Repeat("a", 101) + `"}`, "keyboard.shortcuts is an object of strings, each at most 100 characters"},
		{"vim.bindings", `{"down": ["n"], "top": ["g", "g"], "stop": ["Ctrl+G"], "up": []}`, ""},
		{"vim.bindings", `{"down": [" "]}`, ""},
		{"vim.bindings", `{"down": "n"}`, "vim.bindings is an object of lists of strings"},
		{"vim.bindings", `{"down": ["n", 1]}`, "vim.bindings is an object of lists of strings"},
	} {
		s, ok := Lookup(c.id)
		if !ok {
			t.Fatalf("no %s", c.id)
		}
		if why := s.Check(json.RawMessage(c.value)); why != c.why {
			t.Errorf("%s = %s: %q, want %q", c.id, c.value, why, c.why)
		}
	}
}

// A list may name the items it takes, and an object may hold a list by
// each of its keys, whatever they are.
func TestCheckLists(t *testing.T) {
	parts := Setting{ID: "list.parts", Type: StringList, Values: []string{"status", "time"}}
	byHost := Setting{ID: "list.byHost", Type: StringListMap, MaxLength: 5, OneLine: true}
	for _, c := range []struct {
		s          Setting
		value, why string
	}{
		{parts, `[]`, ""},
		{parts, `["time", "status"]`, ""},
		{parts, `["status", "branch"]`, `list.parts is a list of strings, each one of "status" or "time"`},
		{parts, `["status", 1]`, "list.parts is a list of strings"},
		{parts, `{"status": true}`, "list.parts is a list of strings"},
		{byHost, `{}`, ""},
		{byHost, `{"github.com": ["octo", "acme"], "git.example.com": []}`, ""},
		{byHost, `{"github.com": "octo"}`, "list.byHost is an object of lists of strings"},
		{byHost, `{"github.com": null}`, "list.byHost is an object of lists of strings"},
		{byHost, `{"github.com": ["octo", null]}`, "list.byHost is an object of lists of strings"},
		{byHost, `[["octo"]]`, "list.byHost is an object of lists of strings"},
		{byHost, `null`, "list.byHost is an object of lists of strings"},
		{byHost, `{"github.com": ["octocat"]}`, "list.byHost is an object of lists of strings, each at most 5 characters"},
		{byHost, `{"github.com": [" octo"]}`, "list.byHost is an object of lists of strings, each one line of text, without blanks around it"},
	} {
		if why := c.s.Check(json.RawMessage(c.value)); why != c.why {
			t.Errorf("%s = %s: %q, want %q", c.s.ID, c.value, why, c.why)
		}
	}
}

// A value is its default however it's written; another isn't.
func TestIsDefault(t *testing.T) {
	size, _ := Lookup("terminal.fontSize")
	logins, _ := Lookup("github.reviewBots.logins")
	if !size.IsDefault(json.RawMessage(`12.50`)) || size.IsDefault(json.RawMessage(`13`)) {
		t.Error("terminal.fontSize")
	}
	if !logins.IsDefault(json.RawMessage(`[ "github-actions" ]`)) || logins.IsDefault(json.RawMessage(`[]`)) {
		t.Error("github.reviewBots.logins")
	}
}
