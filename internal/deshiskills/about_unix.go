//go:build unix

package deshiskills

import (
	"path/filepath"
	"strings"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/skillfile"
)

// root is a place of the library's as the page has it.
type root struct {
	harness.SkillPlace

	source string
	words  string // how about names it (not a shared one's)
	main   bool   // of the main checkout, since folder's worktree has none
}

// roots are the places for folder as the page has them, those that win first.
func roots(folder string, places []harness.SkillPlace) []root {
	first := realpath.Of(folder)
	above := map[bool]string{false: first, true: first} // where the next one of each kind is, unless it is the main checkout's
	out := make([]root, len(places))
	for i, p := range places {
		r := root{SkillPlace: p, source: source(p), words: "Claude’s " + skillfile.Clean(p.Folder)}
		if p.Project {
			dir := above[p.Shared]
			above[p.Shared] = filepath.Dir(dir)
			if r.main = filepath.Dir(filepath.Dir(p.Folder)) != dir; !r.main {
				r.words = "Claude’s .claude/skills"
			}
		}
		out[i] = r
	}
	return out
}

func source(p harness.SkillPlace) string {
	switch {
	case p.Shared:
		return "shared"
	case p.Project:
		return "project"
	default:
		return "user"
	}
}

// about is the line under each group (model.Skills.About). The project's has all
// that can't be read too, also of yours: a group with no skill in it isn't shown,
// but the project's always is.
func about(folder string, all []root) map[string]string {
	w := skillfile.Words{}
	var main, broken []string
	folders := 0
	for _, r := range all {
		if r.Err != nil {
			broken = append(broken, " Can’t read "+skillfile.Clean(r.Folder)+": "+sentence(r.Err))
		}
		if r.Shared && r.Project { // one of each kind a folder
			folders++
		}
		switch {
		case r.main:
			main = append(main, skillfile.Clean(r.Folder))
		case !r.Shared:
			w.Add(r.source, r.words)
		}
	}
	out := map[string]string{"project": skillfile.NoneHere(folder)}
	if len(w["user"]) > 0 {
		out["user"] = "In every folder: skills in " + skillfile.And(w["user"]) + "."
	}
	switch here := skillfile.And(w["project"]); {
	case here == "":
	case folders > 1:
		out["project"] = "In this folder: " + here + " here and in the folders above it, up to the repository’s root."
	default:
		out["project"] = "In this folder only: " + here + "."
	}
	if len(main) > 0 {
		out["project"] += " From the main checkout, as this worktree has none: " + skillfile.And(main) + "."
	}
	out["project"] += strings.Join(broken, "")
	return out
}
