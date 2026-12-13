package assistant

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/gitstore"
	"github.com/afrase/nushi/internal/testcheck"
)

// beta1Excluded is the home's exclude list before its MCP configs joined
// it: a home made then may have committed them.
var beta1Excluded = []string{"/AGENTS.md", "/CLAUDE.md", "/.claude/"}

// The home's .mcp.json and .pig/mcp.json hold the servers' env and
// headers, tokens among them, and the dream reads the store's commits:
// neither is ever committed, and a home whose store took them before is
// rid of them at its next open, leaving them in place.
func TestTheHomesMCPConfigsStayOutOfItsHistory(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		testcheck.Lacks(t, "git")
	}
	configs := map[string]string{
		".mcp.json":     `{"mcpServers":{"mail":{"type":"http","url":"https://mail.example.test/mcp","headers":{"Authorization":"Bearer made-up"}}}}`,
		".pig/mcp.json": `{"mcpServers":{"calendar":{"command":"calendar-server","env":{"TOKEN":"made-up"}}}}`,
	}
	for _, beta1 := range []bool{false, true} {
		data := t.TempDir()
		gitDir, home := filepath.Join(data, "history.git"), filepath.Join(data, "home")
		testcheck.NoErr(t, os.MkdirAll(filepath.Join(home, ".pig"), 0o700))
		for name, text := range configs {
			testcheck.Write(t, filepath.Join(home, name), text)
		}
		testcheck.Write(t, filepath.Join(home, memoryFile), "# Memory\n\n- 2026-12-13: Mika prefers mornings.\n")
		if beta1 {
			old, err := gitstore.Open(t.Context(), gitDir, home, beta1Excluded)
			testcheck.NoErr(t, err)
			hash, _, err := old.Commit(t.Context(), "Start")
			testcheck.NoErr(t, err)
			if _, ok, err := old.Show(t.Context(), hash, ".mcp.json"); err != nil || !ok {
				t.Fatalf("the beta 1 store didn't take .mcp.json (%v), so this proves nothing", err)
			}
		}
		h, err := gitstore.Open(t.Context(), gitDir, home, excluded)
		testcheck.NoErr(t, err)
		testcheck.Write(t, filepath.Join(home, memoryFile), "# Memory\n\n- 2026-12-13: Mika prefers mornings.\n- 2026-12-13: Ben is on leave.\n")
		hash, _, err := h.Commit(t.Context(), "Before dream")
		testcheck.NoErr(t, err)
		for name, text := range configs {
			if _, ok, err := h.Show(t.Context(), hash, name); err != nil || ok {
				t.Errorf("beta 1 store %v: %s in the commit (%v)", beta1, name, err)
			}
			if got, err := os.ReadFile(filepath.Join(home, name)); err != nil || string(got) != text {
				t.Errorf("beta 1 store %v: %s in the home reads %q, %v", beta1, name, got, err)
			}
		}
		if _, ok, err := h.Show(t.Context(), hash, memoryFile); err != nil || !ok {
			t.Errorf("beta 1 store %v: %s not committed (%v)", beta1, memoryFile, err)
		}
	}
	for _, kept := range beta1Excluded {
		if !slices.Contains(excluded, kept) {
			t.Errorf("%s no longer excluded", kept)
		}
	}
}
