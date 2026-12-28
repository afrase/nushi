//go:build unix

package deshiskills

import (
	"path/filepath"
	"strings"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/skillfile"
)

// The project group stays visible even if a broken link leaves it empty.
func about(folder string, all []harness.SkillPlace) map[string]string {
	dir := realpath.Of(folder)
	var main string
	var broken []string
	folders := 0
	for _, p := range all {
		if p.Err != nil {
			broken = append(broken, " Can’t read "+skillfile.Clean(p.Folder)+": "+sentence(p.Err))
		}
		if !p.Project {
			continue
		}
		if filepath.Dir(filepath.Dir(p.Folder)) != dir {
			main = " This worktree uses " + skillfile.Clean(p.Folder) + " from the main checkout."
		} else {
			folders++
		}
		dir = filepath.Dir(dir)
	}
	line := skillfile.NoneHere(folder)
	switch {
	case folders > 1:
		line = "Deshi looks in .agents/skills here and up to the repository root."
	case folders == 1:
		line = "Deshi looks in .agents/skills in this folder."
	}
	return map[string]string{"project": line + main + strings.Join(broken, "")}
}
