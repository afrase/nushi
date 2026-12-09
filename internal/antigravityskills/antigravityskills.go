// Package antigravityskills reads the skills agy (the Antigravity CLI)
// loads in a folder, by the places agy 1.5.25's bundled docs name
// (~/.gemini/antigravity-cli/builtin/skills/agy-customizations): the
// project's first, which outrank yours (docs/facts/antigravity.md):
//   - the project's: .agents/skills ("shared", seen listed on a fake
//     model), and .agent/skills, _agents/skills and _agent/skills
//     ("project"), in the folder and each folder above it up to the
//     repository's root, or the folder's own outside git;
//   - yours ("user"): ~/.gemini/config/skills,
//     ~/.gemini/antigravity-cli/skills, ~/.gemini/skills and the older
//     ~/.gemini/antigravity/skills;
//   - agy's own ("system"): the built-ins it unpacks into
//     ~/.gemini/antigravity-cli/builtin/skills.
//
// A skill needs front matter with a name and a description; of several
// with one name the first place's is listed. Plugins' skills and those a
// skills.json registers aren't listed, and agy has no switch for one
// skill (only exclude patterns in a skills.json), so none is offered. A
// project's linked places are left out (ADR 0052). Nothing here runs agy.
package antigravityskills

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/afrase/nushi/internal/antigravity"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/skillfile"
)

// Antigravity reads agy's skills.
type Antigravity struct{}

// root is a skills folder, what its skills are, how About names it (not a
// shared one's), and whether it is a project's reached through a link
// (not listed).
type root struct {
	path, source, words string
	linked              bool
}

// project are the project's places, as relative paths, with their source.
var project = []root{{".agents/skills", "shared", "", false}, {".agent/skills", "project", ".agent/skills", false},
	{"_agents/skills", "project", "_agents/skills", false}, {"_agent/skills", "project", "_agent/skills", false}}

// yours are your places in GeminiDir.
var yours = []string{"config/skills", "antigravity-cli/skills", "skills", "antigravity/skills"}

// roots are the skills folders Nushi lists for folder: places but a
// project's linked one.
func roots(folder string) []root {
	return slices.DeleteFunc(places(folder), func(r root) bool { return r.linked })
}

// places are the skills folders agy reads for folder, in its order: the
// project's, nearest first, a linked one marked, then yours, then its
// own.
func places(folder string) []root {
	var out []root
	folder = realpath.Of(folder)
	top := cmp.Or(skillfile.Top(folder), folder)
	for _, p := range project {
		for _, r := range skillfile.Places(folder, top, filepath.FromSlash(p.path)) {
			out = append(out, root{r.Path, p.source, p.words, r.Linked})
		}
	}
	home, _ := os.UserHomeDir()
	gemini := antigravity.GeminiDir(home)
	for _, y := range yours {
		out = append(out, root{filepath.Join(gemini, filepath.FromSlash(y)), "user", y, false})
	}
	return append(out, root{filepath.Join(antigravity.AppDataDir(home), "builtin", "skills"), "system",
		"Bundled with Antigravity, which puts them back.", false})
}

// about is the line under each group of agy's skills
// (model.Skills.About), from places, as agy follows a linked one: the
// project's walk stops at the repository's root, and at that root or
// outside git agy reads the folder's own only.
func about(folder string) map[string]string {
	w := skillfile.Words{}
	for _, r := range places(folder) {
		if r.source != "shared" {
			w.Add(r.source, r.words)
		}
	}
	home, _ := os.UserHomeDir()
	out := map[string]string{
		"user":    "In every folder: skills in " + antigravity.GeminiDir(home) + "’s " + skillfile.And(w["user"]) + ".",
		"system":  skillfile.And(w["system"]),
		"project": skillfile.NoneHere(folder),
	}
	switch top := skillfile.Top(realpath.Of(folder)); {
	case len(w["project"]) == 0:
	case top == "" || top == realpath.Of(folder):
		out["project"] = "In this folder only: " + skillfile.And(w["project"]) + "."
	default:
		out["project"] = "In this folder: " + skillfile.And(w["project"]) +
			", here and in the folders above it, up to the repository’s root."
	}
	return out
}

// noSwitch is why agy's skills have no switch here.
const noSwitch = "Antigravity has no switch for one skill: only exclude patterns in a skills.json"

// List returns agy's skills in folder, the shared ones among them, each
// on.
func (Antigravity) List(_ context.Context, folder string) (model.Skills, error) {
	out := model.Skills{ReadsShared: true, NoSwitch: noSwitch, About: about(folder)}
	seen := map[string]bool{}
	for _, r := range roots(folder) {
		for _, f := range skillfile.List(r.path) {
			if f.Name == "" || !f.Described || seen[f.Name] {
				continue // agy needs both in front matter; a nearer one of the name wins
			}
			seen[f.Name] = true
			s := model.Skill{Name: f.Name, Description: f.Description, Source: r.source, Path: f.Dir, Linked: f.Linked, State: "on"}
			s.Tokens = skillfile.Tokens(s.Name + s.Description)
			out.Skills = append(out.Skills, s)
		}
	}
	return out, nil
}

// SetSkillOn is refused: agy has no switch for one skill.
func (Antigravity) SetSkillOn(context.Context, string, string, string, bool) error {
	return errors.New(noSwitch)
}

// Own are the places agy's own skill folders are in: the project's
// (.agent/skills and the like; .agents/skills is shared) and yours (not
// its built-ins, which it puts back).
func (Antigravity) Own(folder string) (projectRoots, yourRoots []string) {
	for _, r := range roots(folder) {
		switch {
		case r.source == "user":
			yourRoots = append(yourRoots, r.path)
		case r.source == "project" && !slices.Contains(projectRoots, r.path):
			projectRoots = append(projectRoots, r.path)
		}
	}
	return projectRoots, yourRoots
}
