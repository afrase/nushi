// Package antigravitytrust says what a folder brings along for agy (the
// Antigravity CLI) to run there (ADR 0031). Under `agy acp` 1.5.25 nothing
// asks first: at a session's first prompt agy ran the commands of the
// folder's hooks.json and started the servers of its mcp_config.json
// (seen on a fake model,
// docs/facts/antigravity.md); the TUI's trust prompt doesn't apply over
// ACP, and agy keeps no record Nushi could read. So Nushi's card is the
// only warning.
//
// The card shows, whole, the hooks and MCP files, the plugins folder
// (which bring hooks, MCP servers and skills of their own, as agy's
// bundled docs say) and plugins.json with the plugin folders and files it
// names (plugins.go), in each of a folder's places (`.agents`, `.agent`,
// `_agents`, `_agent`: agy ran hooks from all four), in each folder from
// the repository's root down to the chat's (the folder alone outside a
// repository), and a place itself where it is a link. Instructions
// (AGENTS.md, GEMINI.md, rules, skills, skills.json) are left out, as
// Claude's card leaves them out: agy's default mode asks before edits and
// commands. The folder agy's process runs in loads as a workspace too:
// Nushi keeps it empty (antigravity.WorkDir), so the card leaves it out.
package antigravitytrust

import (
	"cmp"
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
func (Trust) Key(folder string) string {
	fs, _ := files(folder)
	return folderfiles.Key(name, folder, fs)
}

// Trusted is false: agy keeps no trust record that holds over ACP, and the
// trust feature looks for Start anyway's key itself.
func (Trust) Trusted(string, []string) (bool, error) { return false, nil }

// Runs shows every file agy runs code or starts servers from for folder,
// and every file that names what it loads.
func (Trust) Runs(folder string) ([]model.FolderRun, string, error) {
	fs, names := files(folder)
	var out []model.FolderRun
	for _, f := range fs {
		what := "Run by Antigravity at the first prompt"
		if names[f.Path] {
			what = "Names plugins Antigravity loads at the first prompt"
		}
		out = append(out, folderfiles.Run(f, what))
	}
	return out, folderfiles.Key(name, folder, fs), nil
}

// places are the folders agy loads a folder's customizations from, as
// its bundled docs name them (agy-customizations/SKILL.md); each was seen
// running hooks on 1.5.25.
var places = []string{".agents", ".agent", "_agents", "_agent"}

// loaded are what agy runs or starts from one of a folder's places:
// hooks, MCP servers, plugins, and plugins.json, which registers more
// (pluginsFile).
var loaded = []string{"hooks.json", "mcp_config.json", "plugins", pluginsFile}

// pluginsFile names plugin folders agy loads as it loads a place's
// plugins: "entries" (folders of plugins) and "inherits" (more such files).
const pluginsFile = "plugins.json"

// files are what the card shows for folder, and which of them name
// plugins (a plugins.json, or a file one inherits).
func files(folder string) ([]folderfiles.File, map[string]bool) {
	resolved := realpath.Of(folder)
	top, _ := git.TrustRoot(resolved)
	dirs := []string{resolved}
	for dir := resolved; top != "" && dir != top && dir != filepath.Dir(dir); {
		dir = filepath.Dir(dir)
		dirs = append([]string{dir}, dirs...)
	}
	home, _ := os.UserHomeDir()
	w := walk{top: cmp.Or(top, resolved), home: realpath.Of(home), names: map[string]bool{}}
	for _, dir := range dirs {
		if dir == w.home { // the user's own, never a project's
			continue
		}
		for _, place := range places {
			w.place(dir, filepath.Join(dir, place))
		}
	}
	return append(folderfiles.Walk(w.roots, "Antigravity"), w.unread...), w.names
}
