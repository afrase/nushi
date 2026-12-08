// Package antigravitytrust says what a folder brings along for agy (the
// Antigravity CLI) to run there (ADR 0031). Under `agy acp` 1.5.25 nothing
// asks first: at a session's first prompt agy ran the commands of the
// folder's `.agents/hooks.json` and started the servers of its
// `.agents/mcp_config.json` (seen on a fake model,
// docs/facts/antigravity.md); the TUI's trust prompt doesn't apply over
// ACP, and agy keeps no record Nushi could read. So Nushi's card is the
// only warning.
//
// The card shows, whole, the hooks and MCP files and the plugins folder
// (`.agents/plugins`, which bring hooks, MCP servers and skills of their
// own, as agy's bundled docs say) in each folder from the repository's
// root down to the chat's (the folder alone outside a repository), and
// `.agents` itself where it is a link. Instructions (AGENTS.md,
// GEMINI.md, rules, skills) are left out, as Claude's card leaves them
// out: agy's default mode asks before edits and commands.
package antigravitytrust

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/afrase/nushi/internal/folderfiles"
	"github.com/afrase/nushi/internal/git"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/realpath"
)

// Trust reads what a folder has agy run.
type Trust struct{}

// name is the agent's name in the card's key.
const name = "antigravity"

// Key is what "Start anyway" for agy is kept under (folderfiles.Key).
func (Trust) Key(folder string) string { return folderfiles.Key(name, folder, files(folder)) }

// Trusted is false: agy keeps no trust record that holds over ACP, and the
// trust feature looks for Start anyway's key itself.
func (Trust) Trusted(string, []string) (bool, error) { return false, nil }

// Runs shows every file agy runs code or starts servers from for folder.
func (Trust) Runs(folder string) ([]model.FolderRun, string, error) {
	fs := files(folder)
	var out []model.FolderRun
	for _, f := range fs {
		out = append(out, folderfiles.Run(f, "Run by agy at the first prompt"))
	}
	return out, folderfiles.Key(name, folder, fs), nil
}

// loaded are what agy runs or starts from a folder's .agents.
var loaded = []string{"hooks.json", "mcp_config.json", "plugins"}

func files(folder string) []folderfiles.File {
	resolved := realpath.Of(folder)
	top, _ := git.TrustRoot(resolved)
	dirs := []string{resolved}
	for dir := resolved; top != "" && dir != top && dir != filepath.Dir(dir); {
		dir = filepath.Dir(dir)
		dirs = append([]string{dir}, dirs...)
	}
	home, _ := os.UserHomeDir()
	home = realpath.Of(home)
	var roots []string
	for _, dir := range dirs {
		if dir == home { // the user's own, never a project's
			continue
		}
		agents := filepath.Join(dir, ".agents")
		fi, err := os.Lstat(agents)
		switch {
		case err != nil:
			continue
		case fi.Mode()&fs.ModeSymlink != 0: // agy would follow it: can't vouch for it
			roots = append(roots, agents)
			continue
		}
		for _, n := range loaded {
			roots = append(roots, filepath.Join(agents, n))
		}
	}
	return folderfiles.Walk(roots, "agy")
}
