// Package antetrust says what a folder brings along for Ante (0.2.14,
// checked; ADR 0031). Ante keeps no record of trusted folders. A folder's
// own settings are the nearest `.ante/settings.json` from it up, layered
// over the user's; Ante drops from it what would widen what it may do
// (permission mode, allow rules, MCP servers, system prompt, model,
// provider), and has no hooks. The card shows that file whole all the
// same: it is what the folder sets for Ante, and Nushi can't check the
// closed binary that reads it.
package antetrust

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/afrase/nushi/internal/ante"
	"github.com/afrase/nushi/internal/folderfiles"
	"github.com/afrase/nushi/internal/model"
)

// Trust reads a folder's settings for Ante.
type Trust struct{}

// Key is what "Start anyway" for Ante is kept under (folderfiles.Key).
func (Trust) Key(folder string) string { return folderfiles.Key("ante", folder, files(folder)) }

// Trusted is false: Ante keeps no trust record, and the trust feature
// looks for Start anyway's key itself.
func (Trust) Trusted(string, []string) (bool, error) { return false, nil }

// Runs shows the folder's settings for Ante, if it has any.
func (Trust) Runs(folder string) ([]model.FolderRun, string, error) {
	fs := files(folder)
	var out []model.FolderRun
	for _, f := range fs {
		out = append(out, folderfiles.Run(f, "Read by Ante, which ignores what would let it do more"))
	}
	return out, folderfiles.Key("ante", folder, fs), nil
}

// files is the project's settings file Ante reads (ante.ProjectSettings),
// or, when the .ante that holds it is a link, which Ante follows, that
// folder whole: none of it can be vouched for.
func files(folder string) []folderfiles.File {
	p := ante.ProjectSettings(folder)
	if p == "" {
		return nil
	}
	if root := filepath.Dir(p); isLink(root) {
		return folderfiles.Walk([]string{root}, "Ante")
	}
	return folderfiles.Walk([]string{p}, "Ante")
}

// isLink says path is a link itself.
func isLink(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.Mode()&fs.ModeSymlink != 0
}
