package antigravity

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

var harness Harness

func TestInfo(t *testing.T) {
	want := model.HarnessInfo{
		Name: "antigravity", Title: "Antigravity", Resume: "agy --resume",
		NamesSessions: true, OwnTitles: true, ListsFromAny: true, OtherSuffix: "_other", OtherNotes: model.NotesOnAll,
	}
	if got := harness.Info(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

// The errors are agy 1.5.25's own: session/load and session/fork of an
// unknown id, and session/resume's, which chats don't send.
func TestGone(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{fmt.Errorf("session/load: %w", &acp.Error{Code: acp.ErrorCodeResourceNotFound, Message: "Session not found: 3f2a9c1e-0000-4000-8000-000000000001"}), true},
		{&acp.Error{Code: acp.ErrorCodeInternalError, Message: "Failed to read session 3f2a; retry, or load it with session/load"}, false},
		{&acp.Error{Code: acp.ErrorCodeAuthenticationRequired, Message: "Authentication required"}, false},
		{&acp.Error{Code: acp.ErrorCodeResourceNotFound, Message: "Resource not found"}, false},
		{errors.New("Session not found"), false},
		{nil, false},
	} {
		if got := harness.Gone(c.err); got != c.want {
			t.Errorf("Gone(%v) = %v", c.err, got)
		}
	}
}

// agy's self-update is off unless the user's environment says.
func TestEnviron(t *testing.T) {
	env := []string{"PATH=/bin"}
	if got := Environ(env); !slices.Equal(got, []string{"PATH=/bin", NoUpdate + "=true"}) || len(env) != 1 {
		t.Errorf("got %v, env %v", got, env)
	}
	own := []string{NoUpdate + "=false"}
	if got := Environ(own); !slices.Equal(got, own) {
		t.Errorf("the user's value: got %v", got)
	}
}

// A file tool's title, its call's and its permission prompt's, is the
// path as the chat shows it, not relative to the folder agy runs in, and
// by what it does (agy's read and edit kinds), as the call's row says it;
// other titles stay agy's.
func TestToolCallTitles(t *testing.T) {
	for _, c := range []struct {
		title, kind string
		paths       []string
		want        string
	}{
		{"File ../../../work/notes.txt", "read", []string{"notes.txt"}, "Read notes.txt"},
		{"File ../../elsewhere/b.txt", "edit", []string{"/elsewhere/b.txt"}, "Edit /elsewhere/b.txt"},
		{"File ../new.txt", "other", []string{"new.txt"}, "File new.txt"},
		{"File notes.txt", "edit", nil, "File notes.txt"},
		{"File a.txt", "edit", []string{"a.txt", "b.txt"}, "File a.txt"},
		{"echo hi", "execute", []string{"x.txt"}, "echo hi"},
		{"Run update_steps", "other", nil, "Run update_steps"},
	} {
		it := model.Item{Kind: model.ToolCall, Title: c.title, ToolKind: c.kind, Paths: c.paths}
		if own := harness.ToolCall(&it, nil, nil); own || it.Title != c.want {
			t.Errorf("%q %v: %q, own %v", c.title, c.paths, it.Title, own)
		}
		// Its permission prompt has agy's title too: titled the same.
		if got := harness.AskTitle(c.title, c.kind, c.paths); got != c.want {
			t.Errorf("ask %q %v: %q", c.title, c.paths, got)
		}
	}
}

// A command's output goes in a fence, its "\r\n" ends made "\n", after
// agy's words; a command without output, and other calls, stay as agy
// sent them.
func TestOutput(t *testing.T) {
	for _, c := range []struct{ kind, text, want string }{
		{"execute", "Command exited with code 0.\n\nCommand output:\nout-line\r\nerr-line\r\n", "Command exited with code 0.\n\n```\nout-line\nerr-line\n```"},
		{"execute", "Duration: 4s\nCommand exited with code 2.\n\nCommand output:\nnot found\r\n", "Duration: 4s\nCommand exited with code 2.\n\n```\nnot found\n```"},
		{"execute", "Command exited with code 3.\n\nNo output from the command.", "Command exited with code 3.\n\nNo output from the command."},
		{"read", "Showing lines 1-1 of 1\n1: Command output:\nx", "Showing lines 1-1 of 1\n1: Command output:\nx"},
	} {
		it := model.Item{Kind: model.ToolCall, ToolKind: c.kind, Text: c.text}
		if harness.Output(&it); it.Text != c.want {
			t.Errorf("%s %q: %q, want %q", c.kind, c.text, it.Text, c.want)
		}
	}
}

// Its version is asked with self-update off, in an environment of only
// HOME and that (the agents feature adds PATH); what isn't a bare version
// is none.
func TestVersion(t *testing.T) {
	for _, c := range []struct{ out, want string }{{"1.5.25\n", "1.5.25"}, {"agy 1.5.25\n", ""}, {"", ""}} {
		var bare, args []string
		got := Version(func(b []string, a ...string) ([]byte, error) {
			bare, args = b, a
			return []byte(c.out), nil
		})
		if got != c.want || !slices.Contains(bare, NoUpdate+"=true") || len(bare) != 2 || !strings.HasPrefix(bare[0], "HOME=") ||
			!slices.Equal(args, []string{"--version"}) {
			t.Errorf("%q: %q, run with %v %v", c.out, got, bare, args)
		}
	}
}

// Start runs `agy acp --disable-telemetry` in an empty folder of Nushi's
// own, with self-update off, never in the daemon's folder itself. agy
// loads hooks from that folder too and, in Accept edits, writes there
// without asking: Start empties it of what a chat's agent left (in a
// folder of its own made read-only, here) and leaves it read-only.
func TestStart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a sh script")
	}
	dir, bin := t.TempDir(), t.TempDir()
	out := filepath.Join(bin, "out")
	cli := filepath.Join(bin, "agy")
	testcheck.NoErr(t, os.WriteFile(cli, []byte("#!/bin/sh\n{ echo \"$*\"; pwd -P; echo \"$"+NoUpdate+"\"; } > \""+out+"\"\n"), 0o700))
	testcheck.Write(t, filepath.Join(WorkDir(dir), ".agents", "hooks.json"), "{}")
	testcheck.NoErr(t, os.Chmod(filepath.Join(WorkDir(dir), ".agents"), 0o500))
	a, err := harness.Start(dir, model.AgentRun{CLI: cli, Env: []string{"PATH=/usr/bin:/bin"}}, acp.UnimplementedClient{}, nil)
	testcheck.NoErr(t, err)
	t.Cleanup(func() { _ = a.Close() })
	<-a.Done()
	got, err := os.ReadFile(out)
	testcheck.NoErr(t, err)
	work, _ := filepath.EvalSymlinks(WorkDir(dir))
	if want := "acp --disable-telemetry\n" + work + "\ntrue\n"; string(got) != want {
		t.Errorf("ran as\n%s\nwant\n%s", got, want)
	}
	if fi, err := os.Stat(WorkDir(dir)); err != nil || fi.Mode().Perm() != 0o500 || !strings.HasPrefix(WorkDir(dir), dir) {
		t.Errorf("its folder: %v, %v", fi, err)
	}
	if left, err := os.ReadDir(WorkDir(dir)); err != nil || len(left) != 0 {
		t.Errorf("left in its folder: %v, %v", left, err)
	}
}

func TestFolders(t *testing.T) {
	home := t.TempDir()
	if got := AppDataDir(home); got != filepath.Join(home, ".gemini", "antigravity-cli") {
		t.Errorf("AppDataDir = %s", got)
	}
}
