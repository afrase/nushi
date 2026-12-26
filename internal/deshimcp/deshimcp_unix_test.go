//go:build unix

package deshimcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/deshi"
	"github.com/afrase/nushi/internal/features/mcp"
	"github.com/afrase/nushi/internal/features/trust"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// garden is a project with deshi's servers, as the API has them.
type garden struct {
	*mcp.Service

	t      *testing.T
	card   *trust.Service
	folder string
	opened []string // the pages the user was shown
	browse func(ctx context.Context, page string) error
}

type kept struct{ keys []string }

func (k *kept) TrustedFolders() ([]string, error) { return k.keys, nil }

func (k *kept) TrustFolder(key string) error {
	k.keys = append(k.keys, key)
	return nil
}

func newGarden(t *testing.T) *garden {
	t.Helper()
	t.Setenv("DESHI_HOME", filepath.Join(t.TempDir(), "deshi"))
	folder, err := filepath.EvalSymlinks(t.TempDir())
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, os.Mkdir(filepath.Join(folder, ".git"), 0o700))
	host := &deshi.Host{}
	host.UseEnv(os.Environ)
	g := &garden{t: t, folder: folder, card: trust.New(map[string]trust.Agent{"deshi": deshi.Trust{Host: host}}, &kept{})}
	host.UseTrust(g.card)
	g.browse = func(ctx context.Context, page string) error { // a browser whose user says yes
		r, err := http.NewRequestWithContext(ctx, http.MethodGet, page, http.NoBody)
		if err != nil {
			return err
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			return err
		}
		return resp.Body.Close()
	}
	d := Deshi{Host: host, Open: func(ctx context.Context, page string) error {
		g.opened = append(g.opened, page)
		return g.browse(ctx, page)
	}}
	g.Service = mcp.New("deshi", d, func(string, func(string) bool) { t.Error("a chat was told to reload") })
	return g
}

func (g *garden) yours() string { return filepath.Join(os.Getenv("DESHI_HOME"), "mcp.json") }

func (g *garden) projects() string { return filepath.Join(g.folder, ".mcp.json") }

func (g *garden) accept() {
	g.t.Helper()
	_, key, err := g.card.Check("deshi", g.folder)
	testcheck.NoErr(g.t, err)
	testcheck.NoErr(g.t, g.card.Trust("deshi", g.folder, key))
}

// list is each server by scope and name, and what else the page is told.
func (g *garden) list(check bool) (map[string]model.MCPServer, error) {
	g.t.Helper()
	all, partly, err := g.List(g.t.Context(), g.folder, check)
	testcheck.NoErr(g.t, err)
	out := map[string]model.MCPServer{}
	for _, s := range all {
		out[s.Scope+" "+s.Name] = s
	}
	return out, partly
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	testcheck.NoErr(t, err)
	return string(b)
}

// Every state there is, before and after the project is trusted.
func TestTheStatesOfServers(t *testing.T) {
	g := newGarden(t)
	shed := newShed(t)
	testcheck.Write(t, g.yours(), `{"mcpServers": {
		"rake": `+program(t, "serves")+`,
		"pond": `+program(t, "ends")+`,
		"shed": {"url": "`+shed.url+`/mcp"},
		"gate": {"url": "`+shed.url+`/mcp", "headers": {"X-Api-Key": "rusty-1234"}},
		"mole": {"command": "mole", "enabled": false},
		"odd": {"command": 7}}}`)
	testcheck.Write(t, g.projects(), `{"mcpServers": {"rake": `+program(t, "serves")+`, "oak": `+program(t, "serves")+`}}`)
	shed.noPage.Store(true)

	before, partly := g.list(true)
	if partly != nil {
		t.Error(partly)
	}
	want := map[string]string{"user rake": "connected", "user pond": "failed", "user shed": "needs_auth", "user gate": "needs_auth",
		"user mole": "disabled", "user odd": "failed", "project rake": "", "project oak": ""}
	for at, state := range want {
		s := before[at]
		if s.State != state || s.Shadowed || s.Untrusted != strings.HasPrefix(at, "project") {
			t.Errorf("%s is %q (%s), want %q: %+v", at, s.State, s.Detail, state, s)
		}
	}
	if len(before) != len(want) {
		t.Errorf("%d servers, want %d", len(before), len(want))
	}
	if d := before["user pond"].Detail; !strings.HasPrefix(d, "Did not start: ") || !strings.Contains(d, "no beds in this meadow") {
		t.Errorf("why the pond failed: %q", d)
	}
	if d := before["user shed"].Detail; d != "" {
		t.Errorf("a plain sign-in: %q", d)
	}
	if d := before["user gate"].Detail; !strings.Contains(d, "Check the key first") || strings.Contains(d, "rusty") {
		t.Errorf("a refused key: %q", d)
	}
	if s := before["user mole"]; !s.Off || s.Source != g.yours() {
		t.Errorf("one that is off: %+v", s)
	}
	if ok, known := g.TrustsFolder(g.folder); ok || !known {
		t.Errorf("trusted %v, known %v", ok, known)
	}

	g.accept()
	after, _ := g.list(true)
	if s := after["user rake"]; !s.Shadowed || s.State != "" {
		t.Errorf("yours of the same name: %+v", s)
	}
	for _, at := range []string{"project rake", "project oak"} {
		if s := after[at]; s.State != "connected" || s.Untrusted || s.Source != g.projects() {
			t.Errorf("%s: %+v", at, s)
		}
	}
	if ok, known := g.TrustsFolder(g.folder); !ok || !known {
		t.Errorf("once accepted: trusted %v, known %v", ok, known)
	}
}

// A project's server that can't be used says why, also if yours of its name is used
// in its place.
func TestABrokenServerBesideYours(t *testing.T) {
	g := newGarden(t)
	testcheck.Write(t, g.yours(), `{"mcpServers": {"rake": `+program(t, "serves")+`, "hoe": {"command": "hoe", "enabled": false}}}`)
	testcheck.Write(t, g.projects(), `{"mcpServers": {"rake": {"type": "sse", "url": "https://rake.test"}, "oak": `+program(t, "serves")+`, "elm": {"type": "sse", "url": "https://elm.test"},
		"hoe": {"type": "sse", "url": "https://hoe.test", "enabled": false}}}`)
	all, _ := g.list(true)
	if s := all["project rake"]; s.State != "" || !s.Untrusted {
		t.Errorf("before the project is trusted: %+v", s)
	}
	g.accept()
	all, _ = g.list(true)
	for _, name := range []string{"rake", "elm"} {
		if s := all["project "+name]; s.State != "failed" || !strings.HasPrefix(s.Detail, `Can't be used: it is of the type "sse"`) {
			t.Errorf("%s: %+v", name, s)
		}
	}
	if s := all["user rake"]; s.State != "connected" || s.Shadowed {
		t.Errorf("yours: %+v", s)
	}
	if s := all["project hoe"]; s.State != "disabled" {
		t.Errorf("one that is off: %+v", s)
	}
}

// The page is told the kind that the library takes an entry for, so an edit that
// changes nothing of it can be saved.
func TestTheKindOfAnEntry(t *testing.T) {
	g := newGarden(t)
	for config, kind := range map[string]string{
		`{"command":"rake","url":null}`:                              "",
		`{"command":"rake","type":null,"url":""}`:                    "",
		`{"command":"rake","url":"https://rake.test/mcp"}`:           "stdio",
		`{"command":null,"type":null,"url":"https://rake.test/mcp"}`: "http",
		`{"type":"streamable-http","url":"https://rake.test/mcp"}`:   "streamable-http",
	} {
		for scope, path := range map[string]string{"user": g.yours(), "project": g.projects()} {
			testcheck.Write(t, path, `{"mcpServers":{"rake":`+config+`}}`)
			all, _ := g.list(false)
			shown := all[scope+" rake"].Config
			var is struct{ Type string }
			testcheck.NoErr(t, json.Unmarshal([]byte(shown), &is))
			if is.Type != kind {
				t.Errorf("%s, %s: the page sees %s", scope, config, shown)
			}
			if err := g.Edit(t.Context(), g.folder, scope, "rake", shown); err != nil {
				t.Errorf("%s, %s: %v", scope, config, err)
			}
		}
	}
}

// What a person wrote in the project's file stays readable for the next one.
func TestAnEditKeepsTheSignsOfACommand(t *testing.T) {
	g := newGarden(t)
	testcheck.Write(t, g.projects(), `{"mcpServers":{"pond":{"command":"sh","args":["-c","cd pond && fish <in 2>&1"],"env":{"A&B":"x<y"}}}}`)
	all, _ := g.list(false)
	edit := strings.Replace(all["project pond"].Config, `"command"`, `"timeout":5000,"command"`, 1)
	if err := g.Edit(t.Context(), g.folder, "project", "pond", strings.Replace(edit, "••••", "x<y", 1)); err != nil {
		t.Fatal(err)
	}
	if file := read(t, g.projects()); !strings.Contains(file, `"cd pond && fish <in 2>&1"`) || !strings.Contains(file, `"A&B": "x<y"`) || !strings.Contains(file, "5000") {
		t.Errorf("the file has\n%s", file)
	}
}

// A broken file is told beside the servers of the other one.
func TestABrokenFileIsToldBesideTheRest(t *testing.T) {
	g := newGarden(t)
	testcheck.Write(t, g.yours(), `{"mcpServers": {"mole": {"command": "mole"}}}`)
	testcheck.Write(t, g.projects(), `{"mcpServers": {`)
	all, partly := g.list(false)
	if len(all) != 1 || partly == nil || !strings.Contains(partly.Error(), g.projects()) {
		t.Errorf("%v, and the page is told %v", all, partly)
	}
	testcheck.NoErr(t, g.Edit(t.Context(), g.folder, "user", "mole", `{"command":"vole"}`))
	if err := g.Add(t.Context(), g.folder, "project", "oak", `{"command":"oak"}`); err == nil {
		t.Error("a broken file was written over")
	}
}

// An edit puts back what the page only saw masked, keeps what Nushi doesn't
// know, and leaves the order of the file.
func TestAnEditChangesOnlyWhatItSays(t *testing.T) {
	g := newGarden(t)
	entry := `{"url":"https://rain.test/mcp","x-note":{"z":1,"a":2},"headers":{"X-Rain":"wet-1234","Accept-Language":"en"},"oauth":{"clientId":"me","clientSecret":"deep-1234"},"timeout":9}`
	for scope, path := range map[string]string{"user": g.yours(), "project": g.projects()} {
		testcheck.Write(t, path, `{"$schema":"kept","mcpServers":{"rain":`+entry+`}}`)
		all, _ := g.list(false)
		shown := all[scope+" rain"].Config
		if strings.Contains(shown, "1234") || !strings.Contains(shown, `"type":"http"`) {
			t.Errorf("%s: the page sees %s", scope, shown)
		}
		testcheck.NoErr(t, g.Edit(t.Context(), g.folder, scope, "rain", shown))
		var compact strings.Builder
		var file struct {
			Schema  string `json:"$schema"`
			Servers struct {
				Rain json.RawMessage `json:"rain"`
			} `json:"mcpServers"`
		}
		testcheck.NoErr(t, json.Unmarshal([]byte(read(t, path)), &file))
		for line := range strings.SplitSeq(string(file.Servers.Rain), "\n") {
			compact.WriteString(strings.ReplaceAll(strings.TrimSpace(line), `": `, `":`))
		}
		want := strings.TrimSuffix(entry, "}") + `,"type":"http"}`
		if compact.String() != want || file.Schema != "kept" {
			t.Errorf("%s: the file has %s\nwant %s", scope, compact.String(), want)
		}
		if err := g.Edit(t.Context(), g.folder, scope, "rain", strings.Replace(shown, "rain.test", "hail.test", 1)); err == nil {
			t.Errorf("%s: hidden values went to another address", scope)
		}
	}
}

// Adding, turning off and removing, in both files. The project's own file never
// has the switch, and the trust it had stays.
func TestChangesOfBothFiles(t *testing.T) {
	g := newGarden(t)
	ctx := t.Context()
	for _, scope := range []string{"user", "project"} {
		testcheck.NoErr(t, g.Add(ctx, g.folder, scope, "oak", `{"command":"oak"}`))
		if err := g.Add(ctx, g.folder, scope, "oak", `{"command":"elm"}`); err == nil || !strings.Contains(err.Error(), "already") {
			t.Errorf("%s: a second of the name: %v", scope, err)
		}
		if err := g.Add(ctx, g.folder, scope, "Nushi", `{"command":"oak"}`); err == nil || !strings.Contains(err.Error(), "taken") {
			t.Errorf("%s: Nushi's own name: %v", scope, err)
		}
		if err := g.Add(ctx, g.folder, scope, "elm", `{"type":"sse","url":"https://elm.test"}`); err == nil {
			t.Errorf("%s: a kind deshi doesn't have was added", scope)
		}
	}
	if ok, _ := g.TrustsFolder(g.folder); !ok {
		t.Error("the user's own server has to be trusted first")
	}
	shared := read(t, g.projects())
	testcheck.NoErr(t, g.SetOn(ctx, g.folder, "project", "oak", false))
	testcheck.NoErr(t, g.SetOn(ctx, g.folder, "user", "oak", false))
	all, _ := g.list(false)
	if !all["project oak"].Off || !all["user oak"].Off || all["project oak"].Untrusted || read(t, g.projects()) != shared {
		t.Errorf("turned off: %+v\nthe project's file: %s", all, read(t, g.projects()))
	}
	testcheck.NoErr(t, g.SetOn(ctx, g.folder, "project", "oak", true))
	if all, _ = g.list(false); all["project oak"].Off {
		t.Error("the project's oak stays off")
	}
	for _, scope := range []string{"user", "project"} {
		testcheck.NoErr(t, g.Remove(ctx, g.folder, scope, "oak"))
		if err := g.Edit(ctx, g.folder, scope, "oak", `{"command":"elm"}`); err == nil {
			t.Errorf("%s: one that is gone was changed", scope)
		}
	}
	if all, _ = g.list(false); len(all) != 0 {
		t.Errorf("left: %v", all)
	}
}

// A sign-in goes through the browser, counts for the check at once, and ends
// with the sign-out.
func TestSigningInAndOut(t *testing.T) {
	g := newGarden(t)
	shed := newShed(t)
	testcheck.NoErr(t, g.Add(t.Context(), g.folder, "user", "shed", `{"type":"http","url":"`+shed.url+`/mcp"}`))
	state := func() string {
		all, _ := g.list(true)
		return all["user shed"].State
	}
	if s := state(); s != "needs_auth" {
		t.Fatalf("before the sign-in: %q", s)
	}
	testcheck.NoErr(t, g.Login(t.Context(), g.folder, "shed"))
	if s := state(); s != "connected" || len(g.opened) != 1 || !strings.HasPrefix(g.opened[0], shed.url+"/authorize") {
		t.Errorf("after it: %q, the browser had %q", s, g.opened)
	}
	testcheck.NoErr(t, g.Logout(t.Context(), g.folder, "shed"))
	if s := state(); s != "needs_auth" {
		t.Errorf("after the sign-out: %q", s)
	}

	fake.LockKeys(t)
	err := g.Login(t.Context(), g.folder, "shed")
	if err == nil || !strings.HasPrefix(err.Error(), "You are signed in to shed until Nushi restarts") {
		t.Errorf("with a locked key store: %v", err)
	}
	if s := state(); s != "connected" {
		t.Errorf("signed in for now: %q", s)
	}
}

// A server that moves from your file to the project's keeps its sign-in, and once
// it is in neither there is none.
func TestAMoveKeepsTheSignIn(t *testing.T) {
	g := newGarden(t)
	shed := newShed(t)
	entry := `{"type":"http","url":"` + shed.url + `/mcp"}`
	testcheck.NoErr(t, g.Add(t.Context(), g.folder, "user", "shed", entry))
	testcheck.NoErr(t, g.Login(t.Context(), g.folder, "shed"))
	testcheck.NoErr(t, g.Add(t.Context(), g.folder, "project", "shed", entry))
	testcheck.NoErr(t, g.Remove(t.Context(), g.folder, "user", "shed"))
	if all, _ := g.list(true); all["project shed"].State != "connected" {
		t.Errorf("moved to the project: %+v", all)
	}
	testcheck.NoErr(t, g.Remove(t.Context(), g.folder, "project", "shed"))
	testcheck.NoErr(t, g.Add(t.Context(), g.folder, "user", "shed", entry))
	if all, _ := g.list(true); all["user shed"].State != "needs_auth" {
		t.Errorf("added again: %+v", all)
	}
}

// A name in the words of a refusal is written as the user wrote it.
func TestARefusalKeepsTheName(t *testing.T) {
	g := newGarden(t)
	testcheck.Write(t, g.projects(), `{"mcpServers":{"pump":{"url":"https://pump.test/mcp"}}}`)
	if err := g.Logout(t.Context(), g.folder, "pump"); err == nil || !strings.HasPrefix(err.Error(), "pump is a server of the project") {
		t.Errorf("a server nobody trusted: %v", err)
	}
	if err := g.Logout(t.Context(), g.folder, "mill"); err == nil || !strings.HasPrefix(err.Error(), "There is no server") {
		t.Errorf("no server: %v", err)
	}
}

// Going away ends a sign-in the user never finishes, and no server's words go to
// the log.
func TestASignInEndsWithItsRequest(t *testing.T) {
	g := newGarden(t)
	shed := newShed(t)
	testcheck.NoErr(t, g.Add(t.Context(), g.folder, "user", "shed", `{"type":"http","url":"`+shed.url+`/mcp"}`))
	ctx, leave := context.WithCancel(t.Context())
	g.browse = func(context.Context, string) error { leave(); return nil }
	if err := g.Login(ctx, g.folder, "shed"); err == nil || shed.signed.Load() != 0 {
		t.Errorf("the sign-in went on: %v", err)
	}
	g.browse = func(context.Context, string) error { return errors.New("no browser here") }
	err := g.Login(t.Context(), g.folder, "shed")
	quiet, ok := errors.AsType[interface {
		error
		Logged() string
	}](err)
	if !ok || !strings.HasPrefix(err.Error(), "The sign-in to shed failed") || strings.Contains(quiet.Logged(), "no browser") {
		t.Errorf("without a browser: %v", err)
	}
}

// A server that never answers can't hold the page: the check ends with its
// request, and by itself.
func TestACheckEnds(t *testing.T) {
	g := newGarden(t)
	testcheck.NoErr(t, g.Add(t.Context(), g.folder, "user", "snail", program(t, "hangs")))
	testcheck.NoErr(t, g.Add(t.Context(), g.folder, "user", "mole", `{"command":"mole","enabled":false}`))
	ctx, leave := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer leave()
	if _, why, err := g.List(ctx, g.folder, true); err != nil || why == nil {
		t.Errorf("a request that ended: %v, %v", why, err)
	}
	old := checkFor
	checkFor = 300 * time.Millisecond
	t.Cleanup(func() { checkFor = old })
	all, _ := g.list(true)
	if s := all["user snail"]; s.State != "failed" || s.Detail != "Didn't answer in time" {
		t.Errorf("one that hangs: %+v", s)
	}
	if s := all["user mole"]; s.State != "disabled" {
		t.Errorf("another beside it: %+v", s)
	}
}

func TestKeysKeepTheirOrder(t *testing.T) {
	for _, c := range []struct{ from, to, want string }{
		{`{"b":1,"a":{"y":1,"x":2}}`, `{"a":{"x":3,"y":1,"w":0},"b":2,"c":[1]}`, `{"b":2,"a":{"y":1,"x":3,"w":0},"c":[1]}`},
		{`{"b":1,"a":2}`, `{"a":2}`, `{"a":2}`},
		{`{"a":1}`, `{}`, `{}`},
		{`[1]`, `{"a":1}`, `{"a":1}`},
		{`{"a":1,"a":2}`, `{"a":3}`, `{"a":3}`},
		{`{"a":{"b":1}}`, `{"a":7}`, `{"a":7}`},
	} {
		if got := string(inOrderOf(json.RawMessage(c.from), json.RawMessage(c.to))); got != c.want {
			t.Errorf("%s in the order of %s: %s", c.to, c.from, got)
		}
	}
}
