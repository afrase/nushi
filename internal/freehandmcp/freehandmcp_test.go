package freehandmcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/features/mcp"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A config.json as Freehand writes it (indent 1), other keys around
// mcp_servers; the token is made up, joined so no scanner takes it whole.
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

// The words `freehand mcp add` gets, exactly: values in the `--x=` form,
// options before the `--` after which Freehand takes the command whole.
func TestAddArgs(t *testing.T) {
	for _, tc := range []struct {
		config     string
		args, hide []string
	}{
		{
			`{"command":"npx","args":["-y","@example/fs-mcp","--","--root=/srv"],"env":{"ROOT":"-x","API_TOKEN":"a=b"},"persistent":true}`,
			[]string{"mcp", "add", "fs", "--env=API_TOKEN=a=b", "--env=ROOT=-x", "--persistent", "--", "npx", "-y", "@example/fs-mcp", "--", "--root=/srv"},
			[]string{"a=b", "-x"},
		},
		{`{"command":"fs-mcp"}`, []string{"mcp", "add", "fs", "--", "fs-mcp"}, nil},
		{`{"command":"fs-mcp","persistent":false,"type":"stdio","cwd":null}`, []string{"mcp", "add", "fs", "--", "fs-mcp"}, nil},
		{
			`{"type":"http","url":"https://docs.example.com/mcp?x=1","headers":{"X-Team":"core","Authorization":"Bearer t"}}`,
			[]string{"mcp", "add", "fs", "--url=https://docs.example.com/mcp?x=1", "--header=Authorization=Bearer t", "--header=X-Team=core"},
			[]string{"Bearer t", "core"},
		},
	} {
		args, hide, err := addArgs("fs", tc.config)
		testcheck.NoErr(t, err)
		if !slices.Equal(args, tc.args) || !slices.Equal(hide, tc.hide) {
			t.Errorf("%s:\n got %q %q\nwant %q %q", tc.config, args, hide, tc.args, tc.hide)
		}
	}
}

// What `freehand mcp add` can't carry, or would take otherwise than
// meant, is refused before it runs.
func TestAddArgsRefuses(t *testing.T) {
	for _, config := range []string{
		`[]`,
		`{"type":"sse","url":"https://x.example.com/sse"}`,
		`{"type":"ws","url":"https://x.example.com"}`,
		`{"command":"x","cwd":"/srv"}`,
		`{"command":"x","enabled":true}`,
		`{"command":"x","url":"https://x.example.com"}`,
		`{"env":{"A":"b"}}`,
		`{"type":"http","command":"x"}`,
		`{"command":" "}`,
		`{"url":"file:///etc/passwd"}`,
		`{"url":"https://x.example.com","env":{"A":"b"}}`,
		`{"url":"https://x.example.com","persistent":true}`,
		`{"command":"x","headers":{"A":"b"}}`,
		`{"command":"x","args":[1]}`,
		`{"command":"x","env":{"A":1}}`,
		`{"command":"x","env":{"A=B":"c"}}`,
		`{"command":"x","env":{"":"c"}}`,
		`{"command":"x","env":{"A":"b\u0000"}}`,
		`{"command":"x","args":["a\u0000"]}`,
		`{"url":"https://x.example.com","headers":{"A":"b\r\nX-Other: c"}}`,
		`{"url":"https://x.example.com","headers":{"A: b":"c"}}`,
	} {
		if args, _, err := addArgs("fs", config); err == nil {
			t.Errorf("%s gave %q", config, args)
		}
	}
}

// A refused change, a name Freehand's add doesn't take or one already
// there, never runs freehand.
func TestRefusedChangesRunNothing(t *testing.T) {
	home(t, config)
	ran := false
	f := Freehand{Run: func() (model.AgentRun, error) { ran = true; return model.AgentRun{CLI: "/nonexistent/freehand"}, nil }}
	ctx := context.Background()
	for name, err := range map[string]error{
		"project scope": f.Add(ctx, "/", "project", "x", `{"command":"x"}`),
		"leading _":     f.Add(ctx, "/", "user", "_x", `{"command":"x"}`),
		"there":         f.Add(ctx, "/", "user", "fs", `{"command":"x"}`),
		"cwd":           f.Add(ctx, "/", "user", "x", `{"command":"x","cwd":"/srv"}`),
		"not there":     f.Replace(ctx, "/", "user", "x", `{"command":"x"}`),
		"remove scope":  f.Remove(ctx, "/", "local", "fs"),
		"switch":        f.SetOn(ctx, "/", "user", "fs", false),
		"login":         f.Login(ctx, "/", "docs"),
		"logout":        f.Logout(ctx, "/", "docs"),
	} {
		if err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
	if ran {
		t.Error("ran freehand for a refused change")
	}
	if !reflect.DeepEqual(Freehand{}.Shape(), model.MCPShape{Scopes: []string{"user"}, NoSignIn: true}) || (Freehand{}).ChecksInFolder() {
		t.Error("not yours alone without sign-in, checked outside the folder")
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
