package freehand

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/freehand/freehandtest"
	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/testcheck"
)

// storeBridge is the bridge on the fake `freehand acp` of store,
// initialized.
func storeBridge(t *testing.T, store *freehandtest.Store) *acptest.Peer {
	t.Helper()
	p := acptest.Connect(t, func(in io.Reader, out io.Writer) {
		Serve(in, out, Config{Home: store.Home, StartChild: func(c acp.Client) (Child, error) {
			return Child{Conn: store.Connect(c)}, nil
		}})
	})
	init, err := p.Initialize(context.Background(), &acp.InitializeRequest{ProtocolVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	if c := init.AgentCapabilities; c == nil || !c.LoadSession || c.SessionCapabilities == nil || c.SessionCapabilities.Fork == nil {
		t.Fatalf("capabilities %+v, want load and fork", c)
	}
	return p
}

// sourceID is the invented session the tests copy.
const sourceID = "20261211-091500-c0ffee"

// inventSession writes a session of Freehand's in home's sessions folder,
// made in folder, with a turn that ran pwd: what a copy takes, what it
// rewrites, and what it leaves out (snapshots, locks, the ACP MCP list, a
// workbench marker, the harness log, a file no Freehand writes).
func inventSession(t *testing.T, home, folder string) string {
	t.Helper()
	dir := filepath.Join(home, "sessions", sourceID)
	out := filepath.Join(dir, "log", "outputs", "t001_c1.txt")
	journal := strings.Join([]string{
		`{"kind":"user","text":"where are we","turn":1}`,
		`{"kind":"tool_call","tool":"bash","args":{"command":"pwd"},"call":"c1","turn":1}`,
		`{"kind":"tool_result","tool":"bash","call":"c1","output":` + quote(out) + `,"turn":1,"duration_s":0.1}`,
		`{"kind":"tool_result","tool":"bash","call":"c2","output":"/elsewhere/log/outputs/t001_c2.txt","turn":1}`,
		`{"kind":"assistant","text":"In the folder.","turn":1}`,
		`not a line of JSON`,
	}, "\n") + "\n"
	for name, text := range map[string]string{
		"config.json":                         `{"provider":"openai-chat","model":"meadow-1","workdir":` + quote(folder) + `,"project_instructions":false,"request_extra":{"note":"<kept>"}}`,
		"session.json":                        `{"id":"` + sourceID + `","cwd":` + quote(folder) + `,"project":` + quote(folder) + `,"created":"2026-12-11T09:15:00+0900","interactive":true,"title":"Find the folder","acp_mcp_names":["nushi"],"worktree":{"branch":"b"}}`,
		"prompt.md":                           "You are Freehand.\n",
		"messages.json":                       `[{"text":"where are we","time":1765412100}]`,
		"transcript.json":                     `{"items":[{"role":"user","content":"<context><environment>cwd: ` + folder + `</environment></context>where are we"}]}`,
		".state/transcript.last_good.json":    `{"items":[]}`,
		".state/meta.json":                    `{"turn":1,"status":"done","finish_summary":"Found it.","transcript_sha":"abc"}`,
		".state/acp-mcp.json":                 `{}`,
		".state/acp.lock":                     "",
		".state/session.lock":                 "",
		".state/workbench.json":               `{"outcome":"replied"}`,
		"log/journal.jsonl":                   journal,
		"log/outputs/t001_c1.txt":             "$ pwd\n" + folder + "\n",
		"log/harness.log":                     "started\n",
		"images/0001.png":                     "png",
		"image-blobs/3f9a":                    "png, as sent",
		"snapshots.json":                      `{"owner":"` + sourceID + `"}`,
		"snapshots.git/HEAD":                  "ref: refs/heads/main\n",
		"notes-of-a-later-freehand.json":      `{"cwd":` + quote(folder) + `}`,
		"log/outputs/compaction-0001-ab.json": `{}`,
	} {
		testcheck.Write(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}
	return sourceID
}

func quote(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

// files are the files under dir, by slash path, with their bytes (a
// link's, where it leads).
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if d.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			out[filepath.ToSlash(rel)] = "link to " + target
			return err
		}
		raw, err := os.ReadFile(path) //nolint:gosec // the test's own folder
		out[filepath.ToSlash(rel)] = string(raw)
		return err
	})
	testcheck.NoErr(t, err)
	return out
}

// sessions are the names in home's sessions folder, and in home.
func sessions(t *testing.T, home string) (inSessions, inHome []string) {
	t.Helper()
	return names(t, filepath.Join(home, "sessions")), names(t, home)
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	testcheck.NoErr(t, err)
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// A session forked into another folder is a copy of its folder under a
// new id, made of what Freehand needs and nothing else, that runs in the
// new folder: config.json's workdir and session.json's cwd and project
// are the folder's real path, its project_instructions what Freehand
// decides there, the journal names the copy's own command outputs, and
// Freehand loads it there (it refuses another folder) with its replay
// kept from the client. The original is unchanged byte for byte, and a
// load of the copy shows the earlier command's output even with the
// original's outputs gone.
func TestForkCopiesTheSessionIntoAnotherFolder(t *testing.T) {
	ctx := context.Background()
	home, from, to := t.TempDir(), t.TempDir(), t.TempDir()
	testcheck.Write(t, filepath.Join(home, "config.json"), `{"projects":{`+quote(realpath.Of(to))+`:"trusted"}}`)
	sid := inventSession(t, home, realpath.Of(from))
	src := filepath.Join(home, "sessions", sid)
	before := files(t, src)
	p := storeBridge(t, freehandtest.New(home))

	if _, err := p.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: acp.SessionID(sid), Cwd: to, MCPServers: []acp.MCPServer{}}); err == nil || !strings.Contains(err.Error(), "cwd does not match") {
		t.Fatalf("a load in another folder = %v, want Freehand's refusal", err)
	}
	resp, err := p.ForkSession(ctx, &acp.ForkSessionRequest{SessionID: acp.SessionID(sid), Cwd: to})
	if err != nil {
		t.Fatal(err)
	}
	id := string(resp.SessionID)
	if id == sid || validateSessionID(id) != nil || len(id) != len(sid) || len(resp.ConfigOptions) == 0 {
		t.Fatalf("fork %q, options %v", id, resp.ConfigOptions)
	}
	if kinds := p.Kinds(resp.SessionID); kinds != "" && kinds != "available_commands_update" {
		t.Errorf("the copy's load was replayed to the client: %s", kinds)
	}
	got := files(t, filepath.Join(home, "sessions", id))
	want := []string{".state/meta.json", ".state/transcript.last_good.json", "config.json", "image-blobs/3f9a", "images/0001.png", "log/journal.jsonl",
		"log/outputs/compaction-0001-ab.json", "log/outputs/t001_c1.txt", "messages.json", "prompt.md", "session.json", "transcript.json"}
	if names := slices.Sorted(maps.Keys(got)); !slices.Equal(names, want) {
		t.Errorf("the copy holds %v, want %v", names, want)
	}
	for _, same := range []string{"prompt.md", "messages.json", "transcript.json", ".state/transcript.last_good.json", "images/0001.png", "image-blobs/3f9a", "log/outputs/t001_c1.txt"} {
		if got[same] != before[same] {
			t.Errorf("%s copied as %q, want %q", same, got[same], before[same])
		}
	}
	var cfg map[string]any
	testcheck.NoErr(t, json.Unmarshal([]byte(got["config.json"]), &cfg))
	if trusted, _ := cfg["project_instructions"].(bool); cfg["workdir"] != realpath.Of(to) || !trusted || cfg["model"] != "meadow-1" || cfg["request_extra"].(map[string]any)["note"] != "<kept>" {
		t.Errorf("config.json %v", cfg)
	}
	var info map[string]any
	testcheck.NoErr(t, json.Unmarshal([]byte(got["session.json"]), &info))
	if keys := slices.Sorted(maps.Keys(info)); !slices.Equal(keys, []string{"created", "cwd", "id", "interactive", "project", "title"}) ||
		info["id"] != id || info["cwd"] != realpath.Of(to) || info["project"] != realpath.Of(to) || info["title"] != "Find the folder" || info["created"] == "2026-12-11T09:15:00+0900" {
		t.Errorf("session.json %v", info)
	}
	var meta map[string]any
	testcheck.NoErr(t, json.Unmarshal([]byte(got[".state/meta.json"]), &meta))
	if meta["status"] != "idle" || meta["finish_summary"] != nil || meta["turn"] != 1.0 || meta["transcript_sha"] != "abc" {
		t.Errorf("meta.json %v", meta)
	}
	journal, was := strings.Split(got["log/journal.jsonl"], "\n"), strings.Split(before["log/journal.jsonl"], "\n")
	moved := filepath.Join(home, "sessions", id, "log", "outputs", "t001_c1.txt")
	if len(journal) != len(was) || !strings.Contains(journal[2], quote(moved)) || strings.Contains(journal[2], sid) || !strings.Contains(journal[2], `"duration_s":0.1`) {
		t.Fatalf("journal:\n%s", got["log/journal.jsonl"])
	}
	for i := range was {
		if i != 2 && journal[i] != was[i] {
			t.Errorf("journal line %d %q, want %q", i, journal[i], was[i])
		}
	}
	if now := files(t, src); !maps.Equal(now, before) {
		t.Error("the fork changed the original session")
	}
	if _, inHome := sessions(t, home); slices.ContainsFunc(inHome, func(n string) bool { return strings.HasPrefix(n, ".nushi-fork-") }) {
		t.Errorf("a temp folder was left: %v", inHome)
	}

	if texts := p.Texts(resp.SessionID); len(texts) != 0 {
		t.Fatalf("before a prompt: %v", texts)
	}
	p.Turn(t, resp.SessionID, "pwd")
	if texts := p.Texts(resp.SessionID); len(texts) == 0 || texts[len(texts)-1] != "agent::cwd: "+realpath.Of(to) {
		t.Errorf("the copy runs in: %v", texts)
	}
	testcheck.NoErr(t, os.Rename(filepath.Join(src, "log", "outputs"), filepath.Join(home, "aside")))
	q := storeBridge(t, freehandtest.New(home))
	if _, err := q.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: resp.SessionID, Cwd: to, MCPServers: []acp.MCPServer{}}); err != nil {
		t.Fatal(err)
	}
	shown := q.Find(t, resp.SessionID, "tool_call_update", nil)
	if out := shown.ToolCallUpdate.Content; len(out) == 0 || out[0].Content.Content.Text.Text != realpath.Of(from)+"\n" {
		t.Errorf("the earlier command's output in the copy's replay: %+v", out)
	}
}

// A fork in the session's own folder (Fork, the whole chat) is a copy in
// that folder that keeps the original's project_instructions, as
// Freehand's own /fork does.
func TestForkInTheSameFolder(t *testing.T) {
	home, from := t.TempDir(), t.TempDir()
	testcheck.Write(t, filepath.Join(home, "config.json"), `{"projects":{`+quote(realpath.Of(from))+`:"trusted"}}`)
	sid := inventSession(t, home, realpath.Of(from))
	p := storeBridge(t, freehandtest.New(home))
	resp, err := p.ForkSession(context.Background(), &acp.ForkSessionRequest{SessionID: acp.SessionID(sid), Cwd: from})
	if err != nil {
		t.Fatal(err)
	}
	cfg := (&bridge{cfg: Config{Home: home}}).readSessionConfig(string(resp.SessionID))
	if trusted, ok := cfg["project_instructions"].(bool); cfg.text("workdir") != realpath.Of(from) || !ok || trusted {
		t.Errorf("config %v", cfg)
	}
	p.Turn(t, resp.SessionID, "pwd")
	if texts := p.Texts(resp.SessionID); texts[len(texts)-1] != "agent::cwd: "+realpath.Of(from) {
		t.Errorf("the fork runs in: %v", texts)
	}
}

// A copy Freehand doesn't load, or that doesn't run in the new folder
// once loaded, is removed, and the fork fails saying why; the original
// is untouched.
func TestAFailedForkRemovesTheCopy(t *testing.T) {
	for _, c := range []struct {
		name, want string
		set        func(*freehandtest.Store, string)
	}{
		{"load refused", "no room", func(s *freehandtest.Store, _ string) { s.FailLoad = errors.New("no room") }},
		{"runs elsewhere", "Freehand runs the copy of the session in", func(s *freehandtest.Store, from string) {
			s.OnLoad = func(sid string) {
				testcheck.Write(t, filepath.Join(s.Sessions(), sid, "config.json"), `{"workdir":`+quote(from)+`}`)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			home, from, to := t.TempDir(), t.TempDir(), t.TempDir()
			sid := inventSession(t, home, realpath.Of(from))
			before := files(t, filepath.Join(home, "sessions", sid))
			store := freehandtest.New(home)
			c.set(store, realpath.Of(from))
			p := storeBridge(t, store)
			_, err := p.ForkSession(context.Background(), &acp.ForkSessionRequest{SessionID: acp.SessionID(sid), Cwd: to})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("fork = %v, want %q", err, c.want)
			}
			inSessions, inHome := sessions(t, home)
			if !slices.Equal(inSessions, []string{sid}) || !slices.Equal(inHome, []string{"sessions"}) {
				t.Errorf("left: sessions %v, home %v", inSessions, inHome)
			}
			if now := files(t, filepath.Join(home, "sessions", sid)); !maps.Equal(now, before) {
				t.Error("the failed fork changed the original")
			}
		})
	}
}

// A session in the middle of a turn isn't copied: its files may be half
// way through it.
func TestForkWaitsForTheTurn(t *testing.T) {
	home := t.TempDir()
	fake := newFakeFreehand(home)
	fake.blockCh, fake.inPrompt = make(chan struct{}), make(chan struct{})
	conn, _ := startBridgeTest(t, home, fake, nil)
	ctx := context.Background()
	_, err := conn.Initialize(ctx, &acp.InitializeRequest{ProtocolVersion: 1})
	testcheck.NoErr(t, err)
	ns, err := conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: t.TempDir()})
	testcheck.NoErr(t, err)
	done := make(chan error, 1)
	go func() {
		_, err := conn.Prompt(ctx, &acp.PromptRequest{SessionID: ns.SessionID, Prompt: acptest.Text("go")})
		done <- err
	}()
	within(t, fake.inPrompt, "the prompt")
	_, err = conn.ForkSession(ctx, &acp.ForkSessionRequest{SessionID: ns.SessionID, Cwd: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "still working") {
		t.Errorf("fork during a turn = %v", err)
	}
	close(fake.blockCh)
	testcheck.NoErr(t, within(t, done, "the prompt's end"))
	if entries, _ := os.ReadDir(filepath.Join(home, "sessions")); len(entries) != 1 {
		t.Errorf("sessions %v", entries)
	}
}

// Freehand quitting while it loads the copy on a bridge that holds no
// other session (Fork chat's and a move's, a new agent of their own), the
// fork answers with how it quit, as a load does, and the copy is removed.
// Nushi then ends that agent.
func TestAForkFreehandQuitLoadingRemovesTheCopy(t *testing.T) {
	home, from := t.TempDir(), t.TempDir()
	sid := inventSession(t, home, realpath.Of(from))
	fake := newFakeFreehand(home)
	fake.quitLoad, fake.how = true, "exit 1"
	conn, _, _ := startBridge(t, home, fake, nil, io.Discard)
	_, err := conn.Initialize(t.Context(), &acp.InitializeRequest{ProtocolVersion: 1})
	testcheck.NoErr(t, err)
	_, err = conn.ForkSession(t.Context(), &acp.ForkSessionRequest{SessionID: acp.SessionID(sid), Cwd: t.TempDir()})
	if e, ok := errors.AsType[*acp.Error](err); !ok || e.Message != "Freehand quit while loading the chat (exit 1), so the chat wasn't copied." {
		t.Errorf("fork = %v", err)
	}
	if inSessions, inHome := sessions(t, home); !slices.Equal(inSessions, []string{sid}) || !slices.Equal(inHome, []string{"sessions"}) {
		t.Errorf("left: sessions %v, home %v", inSessions, inHome)
	}
}

// Freehand quitting while it loads a side chat's copy, on the chat's own
// agent, the bridge ends with why as its last line, as a pick's reload
// does: the chat sees its agent quit and reopens it, rather than its
// prompts failing on a Freehand that is gone. The copy is removed.
func TestASideChatFreehandQuitLoadingEndsTheBridge(t *testing.T) {
	stderr := &syncBuffer{}
	home := t.TempDir()
	fake := newFakeFreehand(home)
	conn, sid, served := openedSession(t, home, fake, stderr)
	testcheck.Write(t, filepath.Join(home, "sessions", string(sid), "session.json"), `{"id":"`+string(sid)+`"}`)
	fake.mu.Lock()
	fake.quitLoad, fake.how = true, "exit 0"
	fake.mu.Unlock()
	if _, err := conn.ForkSession(t.Context(), &acp.ForkSessionRequest{SessionID: sid, Cwd: t.TempDir()}); err == nil {
		t.Error("the fork went through")
	}
	within(t, conn.Done(), "end of Nushi's connection")
	within(t, served, "return from Serve")
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	want := "Freehand quit while loading the chat (exit 0), so the chat wasn't copied. Freehand can fail to load a long chat; it still resumes with freehand --resume in a terminal"
	if last := lines[len(lines)-1]; last != want {
		t.Errorf("last stderr line %q", last)
	}
	if inSessions, inHome := sessions(t, home); !slices.Equal(inSessions, []string{string(sid)}) || !slices.Equal(inHome, []string{"sessions"}) {
		t.Errorf("left: sessions %v, home %v", inSessions, inHome)
	}
}
