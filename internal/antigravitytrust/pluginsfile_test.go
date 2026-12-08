package antigravitytrust

import (
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// agy 1.5.26 read "ENTRIES" and "Path" in any case, took the last of a
// repeated key and ignored unknown keys, and another version may not: a
// plugins file whose meaning hangs on that, or with a value of the wrong
// type, asks every time, saying why, and the card shows the file whole
// but none of what it names as read.
func TestAPluginsFileReadStrictly(t *testing.T) {
	for _, c := range []struct{ name, text, why string }{
		{"upper-case key", `{"ENTRIES":[{"path":"tools/plugs"}]}`, `its key "ENTRIES" differs from "entries" only in case`},
		{"mixed-case path", `{"entries":[{"Path":"tools/plugs"}]}`, `its key "Path" differs from "path" only in case`},
		{"both cases", `{"entries":[{"path":"tools/plugs"}],"Entries":[{"path":"other"}]}`, `its key "Entries" differs from "entries" only in case`},
		{"entries twice", `{"entries":[{"path":"tools/plugs"}],"entries":[{"path":"other"}]}`, `it gives "entries" twice in one object`},
		{"path twice", `{"entries":[{"path":"tools/plugs","path":"other"}]}`, `it gives "path" twice in one object`},
		{"entries not a list", `{"entries":{"path":"tools/plugs"}}`, `its "entries" isn't a list`},
		{"inherits not a list", `{"inherits":"conf/shared.json"}`, `its "inherits" isn't a list`},
		{"an entry a string", `{"entries":["tools/plugs"]}`, `an item of its "entries" isn't an object`},
		{"path not text", `{"entries":[{"path":["tools/plugs"]}]}`, `a "path" in its "entries" isn't text`},
		{"path null", `{"entries":[{"path":null}]}`, `a "path" in its "entries" isn't text`},
		{"not an object", `[{"path":"tools/plugs"}]`, `the file isn't an object`},
		{"unknown key", `{"entries":[{"path":"tools/plugs"}],"sources":[{"path":"other"}]}`, `it has a key Nushi doesn't know, "sources"`},
		{"unknown entry key", `{"entries":[{"path":"tools/plugs","from":"other"}]}`, `it has a key Nushi doesn't know, "from"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo, _ := filepath.EvalSymlinks(t.TempDir())
			testcheck.Git(t, repo, "init", "-q")
			testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"), c.text)
			testcheck.Write(t, filepath.Join(repo, "tools", "plugs", "lint", "hooks.json"), `{"PreInvocation":[]}`)
			testcheck.Write(t, filepath.Join(repo, "other", "fmt", "hooks.json"), `{"PreInvocation":[]}`)
			rows, kept := cantVouch(t, repo, repo)
			want := "/.agents/plugins.json: not read: " + c.why + ", so Nushi can't tell which plugins it has Antigravity load"
			if len(rows) != 1 || rows[0] != want || kept {
				t.Errorf("rows %q, remembered %v\nwant %s", rows, kept, want)
			}
			if got, _ := shown(t, repo, repo); got != "/.agents/plugins.json /.agents/plugins.json" { // whole, then unread
				t.Errorf("shown %q", got)
			}
		})
	}
}

// The filters agy's docs and schema name ("exclude", "include_only",
// "includeOnly") only narrow what loads: a file with them, and with null
// lists, reads as before and is remembered.
func TestAPluginsFileWithFilters(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"), `{
  "exclude": ["old-.*"],
  "entries": [
    {"path": "tools/plugs", "include_only": ["lint"], "exclude": ["draft"]},
    {"path": "more", "includeOnly": ["fmt"]},
  ],
  "inherits": null,
}`)
	testcheck.Write(t, filepath.Join(repo, "tools", "plugs", "lint", "hooks.json"), `{"PreInvocation":[]}`)
	testcheck.Write(t, filepath.Join(repo, "more", "fmt", "hooks.json"), `{"PreInvocation":[]}`)
	got, key := shown(t, repo, repo)
	if got != "/.agents/plugins.json /tools/plugs/lint/hooks.json /more/fmt/hooks.json" || key == "" {
		t.Errorf("shown %q, key %q", got, key)
	}
	if rows, _ := cantVouch(t, repo, repo); len(rows) != 0 {
		t.Errorf("asks every time: %q", rows)
	}
}
