package usersettings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// A file with comments and a trailing comma reads; a key Nushi doesn't
// know and a value of the wrong type are problems on their lines, left
// out of the values, the rest used.
func TestParse(t *testing.T) {
	text := Parse([]byte(`// Only what I changed.
{
  "appearance.theme": "tokyo-night",
  /* mine */ "terminal.fontSize": 13,
  "chats.fooBar": 1,
  "terminal.fontSize": 40,
  "vim.enable": true,
}
`))
	if text.Broken || text.Missing || text.Sum == "" {
		t.Fatalf("read as %+v", text)
	}
	want := map[string]json.RawMessage{"appearance.theme": json.RawMessage(`"tokyo-night"`), "vim.enable": json.RawMessage(`true`)}
	if !reflect.DeepEqual(text.Values, want) {
		t.Errorf("values %s", testcheck.JSON(t, text.Values))
	}
	wantProblems := []Problem{
		{Line: 5, Key: "chats.fooBar", Kind: Unknown, Reason: "Nushi doesn't know chats.fooBar; kept as written"},
		{Line: 6, Key: "terminal.fontSize", Kind: Invalid, Reason: "terminal.fontSize is there twice, also on line 4; this one is used"},
		{Line: 6, Key: "terminal.fontSize", Kind: Invalid, Reason: "terminal.fontSize is a number from 10 to 20; its default is used"},
		{Line: 7, Kind: Warning, Reason: trailing},
	}
	if !reflect.DeepEqual(text.Problems, wantProblems) {
		t.Errorf("problems\n%+v\nwant\n%+v", text.Problems, wantProblems)
	}
}

const trailing = "A comma after the last item, which JSON doesn't allow; it's read as if it weren't there"

// A trailing comma, at any depth, is read and warned of on its line, as
// VS Code warns of it.
func TestParseTrailingCommas(t *testing.T) {
	text := Parse([]byte("{\n  \"github.reviewBots.logins\": [\n    \"review-bot\",\n    \"lint-bot\", // mine\n  ],\n  \"github.replyCardAsks\": {\"check\": \"Fix it.\",}\n}\n"))
	want := []Problem{{Line: 4, Kind: Warning, Reason: trailing}, {Line: 6, Kind: Warning, Reason: trailing}}
	if text.Broken || len(text.Values) != 2 || !reflect.DeepEqual(text.Problems, want) {
		t.Errorf("%+v", text)
	}
}

// A file that doesn't read has no values and one problem: its line and
// what's wrong, in plain words.
func TestParseSyntaxErrors(t *testing.T) {
	for _, c := range []struct {
		text string
		line int
		why  string
	}{
		{"{\n  \"vim.enable\": true\n  \"appearance.theme\": \"x\"\n}", 3, "A comma is missing"},
		{"{\n  \"vim.enable\": true,\n", 3, "The file ends before what it opened is closed"},
		{"{\n  vim.enable: true\n}", 2, "vim.enable isn't JSON: a key or a string goes in double quotes"},
		{"{\n  \"vim.enable\": true,\n  ,\n}", 3, "\",\" isn't expected here"},
		{"[true]", 1, "The settings go in an object, between { and }"},
		{"{} {}", 1, "Something follows the closing }"},
	} {
		text := Parse([]byte(c.text))
		if !text.Broken || len(text.Values) != 0 || text.Line() != c.line || len(text.Problems) != 1 || text.Problems[0].Reason != c.why {
			t.Errorf("%q: %+v, want line %d: %s", c.text, text, c.line, c.why)
		}
	}
}

// Read as VS Code reads it: an empty file, blanks or comments alone are
// every setting at its default, not broken; a byte order mark and a
// comment closing the file without a line break are fine.
func TestParseAsVSCodeReads(t *testing.T) {
	for _, c := range []struct {
		name, text string
		values     int
	}{
		{"empty", "", 0},
		{"blanks", "  \n\n", 0},
		{"comments alone", "// mine\n/* later */\n", 0},
		{"a comment ending the file", "{\"vim.enable\": true} // end", 1},
		{"a byte order mark", "\ufeff{\n  \"vim.enable\": true\n}\n", 1},
	} {
		text := Parse([]byte(c.text))
		if text.Broken || text.Missing || len(text.Values) != c.values || len(text.Problems) != 0 {
			t.Errorf("%s: %+v", c.name, text)
		}
	}
}

// An edit of such a file writes its key into it: after the comments in
// one with no value, a byte order mark kept.
func TestEditAsVSCodeReads(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"empty", "", "{\n  \"vim.enable\": true\n}\n"},
		{"comments alone", "// mine\n", "// mine\n{\n  \"vim.enable\": true\n}\n"},
		{"a comment ending the file", "{\n  \"terminal.fontSize\": 13\n} // end", "{\n  \"terminal.fontSize\": 13,\n  \"vim.enable\": true\n} // end"},
		{"comments alone, no line break", "// mine", "// mine\n{\n  \"vim.enable\": true\n}\n"},
		{"a byte order mark", "\ufeff{\n  \"terminal.fontSize\": 13\n}\n", "\ufeff{\n  \"terminal.fontSize\": 13,\n  \"vim.enable\": true\n}\n"},
	} {
		path := filepath.Join(t.TempDir(), "settings.json")
		testcheck.Write(t, path, c.in)
		if err := Edit(path, []Change{change("vim.enable", "true")}); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if b, _ := os.ReadFile(path); string(b) != c.want {
			t.Errorf("%s: %q, want %q", c.name, b, c.want)
		}
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	testcheck.Write(t, path, "// mine")
	if err := Edit(path, nil); err != nil || read(t, path) != "// mine" {
		t.Errorf("an edit of nothing wrote: %v %q", err, read(t, path))
	}
}

// A string saved in another encoding (Latin-1's é) is a value the
// setting can't take: its default is used, and the values stay valid
// UTF-8, which the API's messages need.
func TestParseTextNotUTF8(t *testing.T) {
	text := Parse([]byte("{\n  \"fonts.code\": \"Caf\xe9 Mono\",\n  \"vim.enable\": true\n}\n"))
	if text.Broken || len(text.Values) != 1 || string(text.Values["vim.enable"]) != "true" {
		t.Fatalf("values %+v", text)
	}
	want := []Problem{{Line: 2, Key: "fonts.code", Kind: Invalid, Reason: "fonts.code isn't valid UTF-8 text; its default is used"}}
	if !reflect.DeepEqual(text.Problems, want) {
		t.Errorf("problems %+v", text.Problems)
	}
}

// A move's value its setting can't take (IfMissing) is left out, and the
// rest of the move is made; a row's is refused, and nothing is written.
func TestEditLeavesOutABadMovedValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	long := json.RawMessage(`"` + strings.Repeat("x", 101) + `"`)
	if err := Edit(path, []Change{{ID: "fonts.code", Value: long}, change("vim.enable", "true")}); err == nil {
		t.Fatal("a row's value out of bounds was taken")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("written: %v", err)
	}
	testcheck.NoErr(t, Edit(path, []Change{{ID: "fonts.code", Value: long, IfMissing: true}, {ID: "vim.enable", Value: json.RawMessage(`true`), IfMissing: true}}))
	if got := read(t, path); got != "{\n  \"vim.enable\": true\n}\n" {
		t.Errorf("moved: %q", got)
	}
}

func change(id, value string) Change {
	c := Change{ID: id}
	if value != "" {
		c.Value = json.RawMessage(value)
	}
	return c
}

// A change edits the key alone; a value equal to the default is a reset,
// which takes the key out with its comma; the comments stay.
func TestEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "User", "settings.json")
	testcheck.NoErr(t, Edit(path, []Change{change("terminal.fontSize", "14"), change("vim.enable", "false")}))
	if b, _ := os.ReadFile(path); string(b) != "{\n  \"terminal.fontSize\": 14\n}\n" {
		t.Fatalf("a new file: %q (a default isn't written)", b)
	}
	testcheck.Write(t, path, "// mine\n{\n  \"terminal.fontSize\": 14, // bigger\n  \"chats.fooBar\": 1,\n}\n")
	testcheck.NoErr(t, Edit(path, []Change{change("vim.enable", "true")}))
	testcheck.NoErr(t, Edit(path, []Change{change("terminal.fontSize", "12.5")}))
	if b, _ := os.ReadFile(path); string(b) != "// mine\n{\n  // bigger\n  \"chats.fooBar\": 1,\n  \"vim.enable\": true,\n}\n" {
		t.Errorf("edited: %q", b)
	}
}

// A change only where a key is missing leaves one written by hand, even
// one Nushi can't use.
func TestEditIfMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	testcheck.Write(t, path, "{\n  \"terminal.fontSize\": \"big\"\n}\n")
	testcheck.NoErr(t, Edit(path, []Change{
		{ID: "terminal.fontSize", Value: json.RawMessage(`14`), IfMissing: true},
		{ID: "vim.enable", Value: json.RawMessage(`true`), IfMissing: true},
	}))
	if b, _ := os.ReadFile(path); string(b) != "{\n  \"terminal.fontSize\": \"big\",\n  \"vim.enable\": true\n}\n" {
		t.Errorf("edited: %q", b)
	}
}

// A broken file, an unknown setting and a value it can't take are
// refused, the file left as it was.
func TestEditRefuses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	const broken = "{\n  \"vim.enable\": true\n  \"terminal.fontSize\": 13\n}\n"
	testcheck.Write(t, path, broken)
	err := Edit(path, []Change{change("vim.enable", "false")})
	var b BrokenError
	if !errors.As(err, &b) || b.Line != 3 || err.Error() != "settings.json has an error on line 3, so it wasn't changed" {
		t.Errorf("a broken file: %v", err)
	}
	testcheck.Write(t, path, "{}\n")
	for _, c := range []struct {
		change Change
		why    string
	}{
		{change("chats.fooBar", "1"), "Nushi doesn't know chats.fooBar"},
		{change("terminal.fontSize", "40"), "terminal.fontSize is a number from 10 to 20"},
	} {
		if err := Edit(path, []Change{change("vim.enable", "true"), c.change}); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%v: %v", c.change, err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != "{}\n" {
		t.Errorf("written: %q", got)
	}
}
