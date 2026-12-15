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
		if old := s.Program + " " + s.OldFile + " " + s.Old; s.Old == "" || olds[old] {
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
