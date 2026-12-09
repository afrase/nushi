package jsonsettings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// key sets the top-level key k, dots and all, to v; "" cuts it.
func key(k, v string) func(map[string]json.RawMessage) error {
	return func(m map[string]json.RawMessage) error {
		if v == "" {
			delete(m, k)
		} else {
			m[k] = json.RawMessage(v)
		}
		return nil
	}
}

// A file with comments and trailing commas is read, and a key is set,
// added or cut in its text alone: every comment, the order and a
// trailing comma stay.
func TestEditCommented(t *testing.T) {
	const mine = "// Nushi settings: only what I changed.\n{\n  \"appearance.theme\": \"tokyo-night\",\n  // easier on my eyes\n  \"fonts.code\": \"Iosevka\", /* for now */\n  \"terminal.fontSize\": 13,\n}\n"
	for _, c := range []struct{ name, in, key, value, want string }{
		{
			"a value replaced",
			mine, "terminal.fontSize", "14",
			strings.Replace(mine, "13", "14", 1),
		},
		{
			"a key added after the last, the trailing comma kept",
			mine, "chats.enterStartsNewLine", "true",
			strings.Replace(mine, "13,\n}", "13,\n  \"chats.enterStartsNewLine\": true,\n}", 1),
		},
		{
			"a key cut with its comma, the comment before it kept",
			mine, "fonts.code", "",
			"// Nushi settings: only what I changed.\n{\n  \"appearance.theme\": \"tokyo-night\",\n  // easier on my eyes\n  /* for now */\n  \"terminal.fontSize\": 13,\n}\n",
		},
		{
			"the last key cut, its trailing comma too",
			mine, "terminal.fontSize", "",
			"// Nushi settings: only what I changed.\n{\n  \"appearance.theme\": \"tokyo-night\",\n  // easier on my eyes\n  \"fonts.code\": \"Iosevka\", /* for now */\n}\n",
		},
		{
			"an empty file of comments' object gets its first key",
			"// mine\n{\n}\n", "vim.enable", "true",
			"// mine\n{\n  \"vim.enable\": true\n}\n",
		},
		{
			"an unknown key stays as written",
			"{\n  \"chats.fooBar\": [1,2,],\n  \"vim.enable\": false\n}\n", "vim.enable", "true",
			"{\n  \"chats.fooBar\": [1,2,],\n  \"vim.enable\": true\n}\n",
		},
		{
			"no final line break stays none",
			"{\n  \"vim.enable\": false\n  // tail\n}", "vim.enable", "true",
			"{\n  \"vim.enable\": true\n  // tail\n}",
		},
		{
			"no final line break stays none, in CRLF lines",
			"{\r\n\t\"vim.enable\": false,\r\n\t// tail\r\n}", "vim.enable", "",
			"{\r\n\t// tail\r\n}",
		},
		{
			"a line comment ending the file stays its last line",
			"{\"vim.enable\": false} // mine", "vim.enable", "true",
			"{\"vim.enable\": true} // mine",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			testcheck.Write(t, path, c.in)
			if _, err := EditCommented(path, key(c.key, c.value)); err != nil {
				t.Fatal(err)
			}
			if b, _ := os.ReadFile(path); string(b) != c.want {
				t.Errorf("wrote\n%s\nwant\n%s", b, c.want)
			}
		})
	}
}

// A new file is written whole, private, and indented.
func TestEditCommentedNewFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "User", "settings.json")
	created, err := EditCommented(path, key("terminal.fontSize", "13"))
	if err != nil || !created {
		t.Fatal(created, err)
	}
	if b, _ := os.ReadFile(path); string(b) != "{\n  \"terminal.fontSize\": 13\n}\n" {
		t.Errorf("wrote %q", b)
	}
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("a new file is %o", fi.Mode().Perm())
	}
}

// A file that doesn't read, even with comments allowed, is refused and
// left as it was; so is a read-only one.
func TestEditCommentedRefuses(t *testing.T) {
	for _, c := range []struct{ name, in, reason string }{
		{"a missing comma", "{\n  \"a\": 1\n  \"b\": 2\n}", "reading"},
		{"an open comment", "{ /* \"a\": 1 }", "reading"},
		{"not an object", "[1, // one\n]", "reading"},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			testcheck.Write(t, path, c.in)
			_, err := EditCommented(path, key("a", "5"))
			if err == nil || !strings.Contains(err.Error(), c.reason) {
				t.Errorf("err %v, want %q", err, c.reason)
			}
			if b, _ := os.ReadFile(path); string(b) != c.in {
				t.Errorf("the file became %q", b)
			}
		})
	}
	if runtime.GOOS == "windows" {
		return
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	testcheck.Write(t, path, "// mine\n{}\n")
	testcheck.NoErr(t, os.Chmod(path, 0o400))
	if _, err := EditCommented(path, key("a", "5")); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Errorf("a read-only file: %v", err)
	}
}

// A linked file (from dotfiles) is changed where the link leads, the
// link left a link.
func TestEditCommentedFollowsALink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "nushi.json")
	link := filepath.Join(dir, "User", "settings.json")
	testcheck.Write(t, target, "{\n  // shared\n  \"vim.enable\": false\n}\n")
	testcheck.Link(t, target, link)
	if _, err := EditCommented(link, key("vim.enable", "true")); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link became a file: %v", err)
	}
	if b, _ := os.ReadFile(target); string(b) != "{\n  // shared\n  \"vim.enable\": true\n}\n" {
		t.Errorf("the target holds %q", b)
	}
}

// Edit, for agents' files, still refuses a comment: an agent that
// writes strict JSON might not read one back.
func TestEditStillRefusesComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	testcheck.Write(t, path, "{\n  // mine\n  \"a\": 1\n}")
	if _, err := Edit(path, key("a", "2")); err == nil {
		t.Error("Edit took a comment")
	}
}

// Commented makes a text hujson reads as VS Code reads it: the byte
// order mark off, the last line ended, and an empty object after a text
// with no value; any other text, broken or not, keeps its bytes.
func TestCommented(t *testing.T) {
	for _, c := range []struct {
		in, want string
		bom      bool
	}{
		{"", "{\n}\n", false},
		{" \n", " \n{\n}\n", false},
		{"// mine", "// mine\n{\n}\n", false},
		{"/* a */ // b\n", "/* a */ // b\n{\n}\n", false},
		{"{} // end", "{} // end\n", false},
		{"\ufeff{}\n", "{}\n", true},
		{"{\n  \"a\": 1,\n}\n", "{\n  \"a\": 1,\n}\n", false},
		{"{\n  \"a\": 1\n", "{\n  \"a\": 1\n", false},
		{"/* open", "/* open\n", false},
	} {
		got, bom := Commented([]byte(c.in))
		if string(got) != c.want || bom != c.bom {
			t.Errorf("%q: %q %v, want %q %v", c.in, got, bom, c.want, c.bom)
		}
	}
}
