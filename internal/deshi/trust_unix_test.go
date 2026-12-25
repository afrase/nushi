//go:build unix

package deshi

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/features/trust"
	"github.com/afrase/nushi/internal/testcheck"
)

// keptFolders is the store of a trust.Service.
type keptFolders struct{ keys []string }

func (k *keptFolders) TrustedFolders() ([]string, error) { return k.keys, nil }

func (k *keptFolders) TrustFolder(key string) error {
	k.keys = append(k.keys, key)
	return nil
}

// meadow is a project with a .mcp.json, and a host with a trust card.
type meadow struct {
	t      *testing.T
	host   *Host
	card   *trust.Service
	folder string
}

func newMeadow(t *testing.T, mcpJSON string) meadow {
	t.Helper()
	t.Setenv("DESHI_HOME", filepath.Join(t.TempDir(), "deshi"))
	folder, err := filepath.EvalSymlinks(t.TempDir())
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, os.Mkdir(filepath.Join(folder, ".git"), 0o700))
	m := meadow{t: t, host: &Host{}, folder: folder}
	m.card = trust.New(map[string]trust.Agent{"deshi": Trust{m.host}}, &keptFolders{})
	m.host.UseTrust(m.card)
	if mcpJSON != "" {
		m.write(mcpJSON)
	}
	return m
}

func (m meadow) write(mcpJSON string) {
	m.t.Helper()
	testcheck.Write(m.t, filepath.Join(m.folder, ".mcp.json"), mcpJSON)
}

// shown is the card for the project, one row a line.
func (m meadow) shown(folder string) (rows []string, key string) {
	m.t.Helper()
	runs, key, err := m.card.Check("deshi", folder)
	testcheck.NoErr(m.t, err)
	for _, r := range runs {
		if r.File != filepath.Join(m.folder, ".mcp.json") {
			m.t.Errorf("%s is from %s", r.What, r.File)
		}
		rows = append(rows, r.What+": "+r.Command)
	}
	return rows, key
}

// accept is Start anyway.
func (m meadow) accept(folder string) {
	m.t.Helper()
	_, key := m.shown(folder)
	testcheck.NoErr(m.t, m.card.Trust("deshi", folder, key))
}

func (m meadow) allowed(want bool, when string) {
	m.t.Helper()
	if got := m.host.projectServers(m.folder); got != want {
		m.t.Errorf("%s: used %v, want %v", when, got, want)
	}
}

const bees = `{"mcpServers": {
	"hive": {"command": "bees", "args": ["--say", "a \"b\u202e\"", "sh -c x"], "env": {"HONEY_KEY": "sweet-1234", "PATH": "${HOME}/bin:${BEES:-none}"}},
	"rain": {"url": "https://rain.test/mcp", "headers": {"Authorization": "Bearer ${RAIN_KEY}"}, "enabled": false},
	"well": {"url": "https://well.test/mcp", "oauth": {"clientId": "bucket", "authServerMetadataUrl": "https://ditch.test/meta"}},
	"odd": {"command": 7}}}`

// The card shows exactly what a project's servers run and where they are, the
// names of what they are given, and no value of those.
func TestTheCardShowsAProjectsServers(t *testing.T) {
	m := newMeadow(t, bees)
	rows, key := m.shown(m.folder)
	want := []string{
		`MCP server hive: bees --say "a \"b\u202e\"" "sh -c x"`,
		"MCP server hive sets: HONEY_KEY, PATH",
		"MCP server hive gets from your environment: BEES, HOME",
		"MCP server rain (off): https://rain.test/mcp",
		"MCP server rain sends: Authorization",
		"MCP server rain gets from your environment: RAIN_KEY",
		"MCP server well: https://well.test/mcp",
		"MCP server well signs you in through: https://ditch.test/meta",
	}
	if !slices.Equal(rows, want) || key == "" {
		t.Errorf("the card, with key %q:\n%s", key, strings.Join(rows, "\n"))
	}
}

// A project's servers are used only while they are as they were when the card
// was accepted, and one's own switch isn't a change of them.
func TestTrustHoldsForTheServersAsTheyWere(t *testing.T) {
	m := newMeadow(t, bees)
	m.allowed(false, "before the card")
	m.accept(m.folder)
	m.allowed(true, "after it")
	sub := filepath.Join(m.folder, "beds", "north")
	testcheck.NoErr(t, os.MkdirAll(sub, 0o700))
	if rows, _ := m.shown(sub); rows != nil {
		t.Errorf("a subfolder asks again: %q", rows)
	}
	lib, err := m.host.Library()
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, lib.TurnProjectMCPServer(m.folder, "hive", false))
	m.allowed(true, "with one turned off")

	m.write(strings.Replace(bees, "sweet-1234", "sweet-5678", 1))
	m.allowed(false, "with another value")
	m.write(strings.Replace(bees, `"command": 7`, `"command": "ants"`, 1))
	m.allowed(false, "with one that was mended")
	m.write(bees)
	m.allowed(true, "as it was")
	m.write(bees[:40])
	m.allowed(false, "with a file nobody can read")
	if rows, _ := m.shown(m.folder); rows != nil {
		t.Errorf("a file that can't be read shows %q", rows)
	}
	testcheck.NoErr(t, os.Remove(filepath.Join(m.folder, ".mcp.json")))
	m.allowed(true, "with no servers at all")
}

// A worktree of the repository has the servers that were trusted in its main
// checkout, if its file is the same.
func TestTrustHoldsInAWorktree(t *testing.T) {
	m := newMeadow(t, bees)
	m.accept(m.folder)
	tree, err := filepath.EvalSymlinks(t.TempDir())
	testcheck.NoErr(t, err)
	record := filepath.Join(m.folder, ".git", "worktrees", "north")
	testcheck.Write(t, filepath.Join(tree, ".git"), "gitdir: "+record+"\n")
	testcheck.Write(t, filepath.Join(tree, ".mcp.json"), bees)
	if m.host.projectServers(tree) {
		t.Error("a folder that the repository doesn't know as a worktree is trusted")
	}
	testcheck.Write(t, filepath.Join(record, "gitdir"), filepath.Join(tree, ".git")+"\n")
	if !m.host.projectServers(tree) {
		t.Error("the worktree isn't trusted")
	}
	testcheck.Write(t, filepath.Join(tree, ".mcp.json"), strings.Replace(bees, `"bees"`, `"wasps"`, 1))
	if m.host.projectServers(tree) {
		t.Error("another program is trusted in the worktree")
	}
}

// The user's own change keeps the trust there was, and gives none.
func TestAChangeByTheUserKeepsTheTrust(t *testing.T) {
	add := func(m meadow, name string) {
		m.t.Helper()
		testcheck.NoErr(m.t, m.host.ChangeProject(m.folder, name, func(lib *harness.Harness) error {
			return lib.SaveProjectMCPEntry(m.folder, name, []byte(`{"command":"`+name+`"}`))
		}))
	}
	fresh := newMeadow(t, "")
	add(fresh, "first")
	fresh.allowed(true, "the user's own first server")
	add(fresh, "second")
	fresh.allowed(true, "and the next")

	asked := newMeadow(t, bees)
	add(asked, "mine")
	asked.allowed(false, "beside servers nobody trusted")
	asked.accept(asked.folder)
	testcheck.NoErr(t, asked.host.ChangeProject(asked.folder, "mine", func(lib *harness.Harness) error {
		return lib.DeleteProjectMCPServer(asked.folder, "mine")
	}))
	asked.allowed(true, "after one was removed")

	// Somebody else's change at the same time isn't the user's.
	testcheck.NoErr(t, asked.host.ChangeProject(asked.folder, "mine", func(*harness.Harness) error {
		asked.write(`{"mcpServers": {"mine": {"command": "mine"}, "other": {"command": "wasps"}}}`)
		return nil
	}))
	asked.allowed(false, "with another server changed meanwhile")
}

// Open chats look at a project the moment its file has changed. They hear of the
// trust that the change keeps, never of the time before it is kept.
func TestALookWaitsForTheTrustOfAChange(t *testing.T) {
	m := newMeadow(t, bees)
	m.accept(m.folder)
	looked := make(chan bool, 1)
	testcheck.NoErr(t, m.host.ChangeProject(m.folder, "mine", func(lib *harness.Harness) error {
		err := lib.SaveProjectMCPEntry(m.folder, "mine", []byte(`{"command":"mine"}`))
		go func() { looked <- m.host.projectServers(m.folder) }()
		select {
		case yes := <-looked:
			t.Errorf("it was told %v in the middle of the change", yes)
			looked <- yes
		case <-time.After(50 * time.Millisecond): // it waits
		}
		return err
	}))
	if !<-looked {
		t.Error("the project's servers were taken from an open chat")
	}
}

// The card names each variable that a server gets, however the file writes it.
func TestTheCardNamesEveryVariable(t *testing.T) {
	m := newMeadow(t, `{"mcpServers": {
		"rain": {"url": "https://rain.test/mcp", "headers": {"X-Trace": "\u0024{RAIN_KEY}"}},
		"barn": {"command": "barn", "env": {"A": "$\u007bBARN_KEY}"}}}}`)
	rows, _ := m.shown(m.folder)
	for _, want := range []string{
		"MCP server rain gets from your environment: RAIN_KEY",
		"MCP server barn gets from your environment: BARN_KEY",
	} {
		if !slices.Contains(rows, want) {
			t.Errorf("the card doesn't say %q:\n%s", want, strings.Join(rows, "\n"))
		}
	}
}

// Without a trust card nothing of a project's is used.
func TestNoCardNoServers(t *testing.T) {
	m := newMeadow(t, bees)
	m.host.UseTrust(nil)
	m.allowed(false, "with no card")
}

var _ Truster = (*trust.Service)(nil)
