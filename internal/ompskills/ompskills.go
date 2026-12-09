// Package ompskills reads the skills oh-my-pi uses in a folder and turns
// them on and off as omp does (omp 19.4.1; docs/facts/omp.md):
//   - in the folder and each folder above it, up to the repository's root
//     (outside git, up to your home folder, never it): .omp/skills,
//     .claude/skills, .agent/skills ("project") and .agents/skills
//     ("shared"); the folder's own .codex/skills;
//   - yours: <agent dir>/skills ("user"; PI_CODING_AGENT_DIR, else
//     ~/.omp/agent), ~/.agents/skills ("shared", everywhere) and
//     ~/.agent/skills;
//   - each group behind its skills.enable* setting (enablePiProject and
//     enablePiUser are .omp's);
//   - no trust; a name in two places is kept twice (omp renames one);
//     .omp's need a description;
//   - off by name: "skill:<name>" in disabledExtensions, or a
//     skills.ignoredSkills glob, in your config.yml (everywhere) or the
//     project's nearest .omp/config.yml (config.go).
//
// It follows omp 19, which no longer reads ~/.claude/skills,
// ~/.codex/skills (omp 18 did, each behind a setting) or the folder's
// .github/skills: the installed omp's version isn't known here.
// omp follows linked roots; Nushi leaves a project's out (ADR 0052's
// rule). Plugins' and skillshare's skills aren't listed. Nothing here runs
// omp.
package ompskills

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/omp"
	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/skillfile"
)

// OMP reads and changes omp's skills.
type OMP struct{}

type root struct {
	path, source string
	everywhere   bool
	described    bool   // its skills need a description
	words        string // how About names it (not a shared one's)
	here         bool   // read in the folder alone, never one above it
	linked       bool   // a project's reached through a link: not listed
}

// walk is folder and the folders above it omp reads, nearest first.
func walk(folder string) []string {
	home, _ := os.UserHomeDir()
	top := skillfile.Top(folder)
	var out []string
	for dir := folder; dir != home; dir = filepath.Dir(dir) {
		out = append(out, dir)
		if dir == top || dir == filepath.Dir(dir) {
			break
		}
	}
	return out
}

// roots are the skills folders Nushi lists for folder: places but a
// project's linked one.
func roots(folder string, cfg config) []root {
	return slices.DeleteFunc(places(folder, cfg), func(r root) bool { return r.linked })
}

// places are the skills folders omp reads for folder, in its order, a
// linked one marked.
func places(folder string, cfg config) []root {
	home, _ := os.UserHomeDir()
	dirs := walk(folder)
	var out []root
	project := func(rel, source, words string, described bool, dirs []string) {
		for _, d := range dirs {
			out = append(out, root{path: filepath.Join(d, rel), source: source, described: described, words: words,
				linked: skillfile.Linked(d, rel)})
		}
	}
	if cfg.on("enablePiProject") {
		project(".omp/skills", "project", ".omp/skills", true, dirs)
	}
	if cfg.on("enablePiUser") {
		yours := filepath.Join(omp.AgentDir(), "skills")
		out = append(out, root{path: yours, source: "user", described: true,
			words: skillfile.Yours(yours, filepath.Join(home, ".omp", "agent", "skills"), "oh-my-pi’s agent folder")})
	}
	if cfg.on("enableClaudeProject") {
		project(".claude/skills", "project", "Claude’s .claude/skills", false, dirs)
	}
	if cfg.on("enableAgentsProject") {
		for _, d := range dirs {
			project(".agents/skills", "shared", "", false, []string{d})
			project(".agent/skills", "project", ".agent/skills", false, []string{d})
		}
	}
	if cfg.on("enableAgentsUser") {
		agent := filepath.Join(home, ".agent", "skills")
		out = append(out, root{path: filepath.Join(home, ".agents", "skills"), source: "shared", everywhere: true},
			root{path: agent, source: "user", words: agent})
	}
	if len(dirs) > 0 { // the folder's own, never one above
		out = append(out, root{path: filepath.Join(dirs[0], ".codex", "skills"), source: "project", words: ".codex/skills", here: true,
			linked: skillfile.Linked(dirs[0], ".codex/skills")})
	}
	return out
}

// about is the line under each group of omp's skills
// (model.Skills.About), from places, as omp follows a linked one, so its
// skills.enable* settings show: the project's walk stops at the
// repository's root, else below your home folder, else at /.
func about(folder string, cfg config) map[string]string {
	walked, here := skillfile.Words{}, skillfile.Words{}
	for _, r := range places(folder, cfg) {
		switch {
		case r.source == "shared":
		case r.here:
			here.Add(r.source, r.words)
		default:
			walked.Add(r.source, r.words)
		}
	}
	out := map[string]string{"project": skillfile.NoneHere(folder)}
	if user := walked["user"]; len(user) > 0 {
		out["user"] = "In every folder: skills in " + skillfile.And(user) + "."
	}
	dirs := walk(folder)
	top := skillfile.Top(folder)
	switch up, only := walked["project"], here["project"]; {
	case len(up) == 0 && len(only) == 0:
	case len(up) == 0 || len(dirs) == 1 && dirs[0] != top:
		out["project"] = "In this folder only: " + skillfile.And(slices.Concat(up, only)) + "."
	default:
		line := "In this folder: " + skillfile.And(up) + " here and above it" + reach(dirs[len(dirs)-1], top)
		if len(only) > 0 {
			line += "; " + skillfile.And(only) + " here only"
		}
		out["project"] = line + "."
	}
	return out
}

// reach is how far up omp's walk went, last its last folder: the
// repository's root, every folder above (outside git and your home
// folder), or the one below your home folder it stopped at.
func reach(last, top string) string {
	switch last {
	case top:
		return ", up to the repository’s root"
	case filepath.Dir(last):
		return ""
	}
	return ", up to " + last
}

// List returns omp's skills in folder, the shared ones among them.
func (OMP) List(_ context.Context, folder string) (model.Skills, error) {
	out := model.Skills{ReadsShared: true}
	folder = realpath.Of(folder)
	cfg, err := readConfig(folder)
	if err != nil {
		out.NoSwitch = err.Error()
	}
	out.About = about(folder, cfg)
	seen := map[string]bool{}
	for _, r := range roots(folder, cfg) {
		for _, f := range skillfile.List(r.path) {
			if r.described && !f.Described || seen[f.Dir] {
				continue
			}
			seen[f.Dir] = true
			name := cmp.Or(f.Name, f.Entry)
			s := model.Skill{Name: name, Description: f.Description, Source: r.source, Path: f.Dir, Linked: f.Linked,
				Everywhere: r.everywhere, State: "on", Tokens: skillfile.Tokens(name + f.Description)}
			if off, setIn := cfg.off(name); off {
				s.State, s.SetIn = "off", setIn
			}
			out.Skills = append(out.Skills, s)
		}
	}
	return out, nil
}

// SetSkillOn turns a skill off by its name in your config.yml's
// disabledExtensions (every skill of the name, everywhere), or on by
// taking it out; refused where a pattern or the project's config decides.
func (o OMP) SetSkillOn(ctx context.Context, folder, source, name string, on bool) error {
	l, _ := o.List(ctx, folder)
	s, err := l.Switch("omp", source, name)
	if err != nil {
		return err
	}
	if set := s.SetIn; set != "" {
		return fmt.Errorf("it's off in %s; change it there", set)
	}
	return setDisabled(userConfig(), "skill:"+name, !on)
}

// Own are the places omp's own skill folders are in: each .omp/skills
// omp reads here and your skills folder.
func (OMP) Own(folder string) (project, yours []string) {
	for _, d := range walk(realpath.Of(folder)) {
		if !skillfile.Linked(d, ".omp/skills") {
			project = append(project, filepath.Join(d, ".omp", "skills"))
		}
	}
	return project, []string{filepath.Join(omp.AgentDir(), "skills")}
}
