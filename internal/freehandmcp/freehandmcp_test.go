package freehandmcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/features/mcp"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A config.json with other keys around mcp_servers; the token is made up, joined so no scanner takes it whole.
var config = `{
 "model": "gpt-9",
 "projects": {"/work/app": "trusted"},
 "mcp_servers": {
  "fs": {"command": "fs-mcp", "args": ["--root", "/srv"], "env": {"FS_TOKEN": "` + "tok_" + "fs0123456789" + `"}},
  "docs": {"url": "https://docs.example.com/mcp", "headers": {"Authorization": "Bearer ` + "sk_" + "docs0123456789" + `"}},
  "notes": {"command": "notes-mcp", "args": [], "persistent": true},
  "broken": {"args": ["x"]}
 },
 "theme": "dark"
}
`

// home is a temp FREEHAND_HOME holding config.json (none when it's
// empty); it returns the file's path.
func home(t *testing.T, config string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FREEHAND_HOME", dir)
	path := filepath.Join(dir, "config.json")
	if config != "" {
		testcheck.NoErr(t, os.WriteFile(path, []byte(config), 0o600))
	}
	return path
}

func TestServersAreConfigJSONsInTheFormsShape(t *testing.T) {
	path := home(t, config)
	got, err := Freehand{}.Servers("/work/app")
	testcheck.NoErr(t, err)
	want := []model.MCPServer{
		{Name: "broken", Scope: "user", Source: path, Config: `{"args":["x"]}`},
		{Name: "docs", Scope: "user", Source: path, Config: `{"headers":{"Authorization":"Bearer ` + "sk_" + "docs0123456789" + `"},"type":"http","url":"https://docs.example.com/mcp"}`},
		{Name: "fs", Scope: "user", Source: path, Config: `{"args":["--root","/srv"],"command":"fs-mcp","env":{"FS_TOKEN":"` + "tok_" + "fs0123456789" + `"}}`},
		{Name: "notes", Scope: "user", Source: path, Config: `{"command":"notes-mcp","persistent":true}`},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

// What leaves the daemon has the env and header values masked, as the
// other agents' servers have.
func TestListedServersAreMasked(t *testing.T) {
	home(t, config)
	got, _, err := mcp.New("freehand", Freehand{}, nil).List(t.Context(), "/work/app", false)
	testcheck.NoErr(t, err)
	for _, s := range got {
		if strings.Contains(s.Config, "0123456789") {
			t.Errorf("%s shows a secret: %s", s.Name, s.Config)
		}
	}
	if !strings.Contains(got[2].Config, `"FS_TOKEN":"••••"`) {
		t.Errorf("fs: %s", got[2].Config)
	}
}

func TestNoFileIsNoServers(t *testing.T) {
	home(t, "")
	got, err := Freehand{}.Servers("/")
	if err != nil || len(got) != 0 {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestAFileThatIsntJSONIsAnError(t *testing.T) {
	home(t, "{not json")
	if _, err := (Freehand{}).Servers("/"); err == nil {
		t.Error("listed a broken config.json")
	}
	home(t, `{"mcp_servers": ["fs"]}`)
	if _, err := (Freehand{}).Servers("/"); err == nil {
		t.Error("listed mcp_servers that isn't an object")
	}
}

func TestTruthy(t *testing.T) {
	for v, want := range map[string]bool{
		``: false, `null`: false, `false`: false, `0`: false, `0.0`: false, `""`: false, `[]`: false, `{}`: false,
		`true`: true, `1`: true, `"x"`: true, `["x"]`: true, `{"a":1}`: true,
	} {
		if got := truthy(json.RawMessage(v)); got != want {
			t.Errorf("%q: %v", v, got)
		}
	}
}
