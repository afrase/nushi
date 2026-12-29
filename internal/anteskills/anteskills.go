// Package anteskills reads the skills Ante uses in a folder and turns them
// on and off as Ante does (Ante 0.2.14; docs/facts/ante.md):
//   - the project's, in the folder itself only (no walk up): .ante/skills
//     and .claude/skills ("project"), .agents/skills ("shared");
//   - yours: $ANTE_HOME/skills and ~/.claude/skills ("user"),
//     ~/.agents/skills ("shared", everywhere); its bundled ones in
//     $ANTE_HOME/.system/skills ("system");
//   - a name is the front matter's, else the folder's; the project's win
//     over yours, and .ante over .agents over .claude;
//   - off by name: exclude_skills in $ANTE_HOME/settings.json (or the
//     nearest .ante/settings.json, which adds to it), for every skill of
//     that name; skills: false turns them all off.
//
// No trust: a folder's skills load at once. Nushi leaves a linked project
// root out (ADR 0052's rule; Ante follows it). Nothing here runs Ante:
// its own list comes only from a session in the folder.
package anteskills

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/afrase/nushi/internal/ante"
	"github.com/afrase/nushi/internal/jsonsettings"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/skillfile"
)

// Ante reads and changes Ante's skills.
type Ante struct{}

type root struct {
	path, source string
	everywhere   bool
	words        string // how About names it (not a shared one's)
	linked       bool   // a project's reached through a link: not listed
}

// roots are the skills folders Nushi lists for folder: places but a
// project's linked one.
func roots(folder string) []root {
	return slices.DeleteFunc(places(folder), func(r root) bool { return r.linked })
}

// places are the skills folders Ante reads for folder, the one that wins
// a name first, a linked one marked.
func places(folder string) []root {
	home, _ := os.UserHomeDir()
	var out []root
	for _, r := range []root{
		{path: ".ante/skills", source: "project", words: ".ante/skills"}, {path: ".agents/skills", source: "shared"},
		{path: ".claude/skills", source: "project", words: "Claude’s .claude/skills"},
	} {
		if folder != home {
			r.path, r.linked = filepath.Join(folder, r.path), skillfile.Linked(folder, r.path)
			out = append(out, r)
		}
	}
	yours := filepath.Join(ante.Home(), "skills")
	claude := filepath.Join(home, ".claude", "skills")
	return append(out,
		root{path: yours, source: "user", words: skillfile.Yours(yours, filepath.Join(home, ".ante", "skills"), "Ante’s folder")},
		root{path: filepath.Join(home, ".agents", "skills"), source: "shared", everywhere: true},
		root{path: claude, source: "user", words: "Claude’s " + claude},
		root{path: filepath.Join(ante.Home(), ".system", "skills"), source: "system", words: "Bundled with Ante, which rewrites them on updates."})
}

// about is the line under each group of Ante's skills
// (model.Skills.About), from places, as Ante follows a linked one: the
// project's are the folder's own.
func about(folder string) map[string]string {
	w := skillfile.Words{}
	for _, r := range places(folder) {
		if r.source != "shared" {
			w.Add(r.source, r.words)
		}
	}
	out := map[string]string{
		"user":    "In every folder: skills in " + strings.Join(w["user"], ", and ") + ".",
		"system":  skillfile.And(w["system"]),
		"project": skillfile.NoneHere(folder),
	}
	if len(w["project"]) > 0 {
		out["project"] = "In this folder only: " + skillfile.And(w["project"]) + "."
	}
	return out
}

// settings is what's read of an Ante settings file.
type settings struct {
	path    string
	Skills  *bool    `json:"skills"`
	Exclude []string `json:"exclude_skills"`
}

// readSettings reads the project's settings file (ante.ProjectSettings),
// if any, and yours, in that order.
func readSettings(folder string) ([]settings, error) {
	files := []string{}
	if p := ante.ProjectSettings(folder); p != "" {
		files = append(files, p)
	}
	var out []settings
	var errs []error
	for _, f := range append(files, ante.SettingsFile()) {
		s := settings{path: f}
		if err := jsonsettings.Read(f, &s); err != nil {
			errs = append(errs, err)
		}
		out = append(out, s)
	}
	return out, errors.Join(errs...)
}

// state is a skill's state by name, and the file that decides it when
// that isn't your settings' exclude_skills.
func state(files []settings, name string) (on bool, setIn string) {
	for _, f := range files {
		if f.Skills != nil {
			if !*f.Skills {
				return false, f.path
			}
			break
		}
	}
	for _, f := range files {
		if slices.Contains(f.Exclude, name) {
			if f.path != ante.SettingsFile() {
				return false, f.path
			}
			return false, ""
		}
	}
	return true, ""
}

// List returns Ante's skills in folder, the shared ones among them.
func (Ante) List(_ context.Context, folder string) (model.Skills, error) {
	out := model.Skills{ReadsShared: true, About: about(folder)}
	files, err := readSettings(folder)
	if err != nil {
		out.NoSwitch = err.Error()
	}
	seen := map[string]bool{}
	for _, r := range roots(folder) {
		for _, f := range skillfile.List(r.path) {
			name := cmp.Or(f.Name, f.Entry)
			if seen[name] {
				continue
			}
			seen[name] = true
			s := model.Skill{Name: name, Description: f.Description, Source: r.source, Path: f.Dir, Linked: f.Linked,
				Everywhere: r.everywhere, State: "on", Tokens: skillfile.Tokens(name + f.Description)}
			on, setIn := state(files, name)
			if !on {
				s.State, s.SetIn = "off", setIn
			}
			out.Skills = append(out.Skills, s)
		}
	}
	return out, nil
}

// SetSkillOn turns a skill off by its name in your settings'
// exclude_skills (every skill of the name, everywhere), or on by taking
// it out; refused where a project's file or skills: false decides.
func (a Ante) SetSkillOn(ctx context.Context, folder, source, name string, on bool) error {
	l, _ := a.List(ctx, folder)
	s, err := l.Switch("Ante", source, name)
	if err != nil {
		return err
	}
	if set := s.SetIn; set != "" {
		return fmt.Errorf("it's off in %s; change it there", set)
	}
	return ante.EditSettings(func(m map[string]json.RawMessage) error {
		var list []string
		if raw, ok := m["exclude_skills"]; ok && string(raw) != "null" && json.Unmarshal(raw, &list) != nil {
			return errors.New("exclude_skills isn't a list")
		}
		list = slices.DeleteFunc(list, func(n string) bool { return n == name })
		if !on {
			list = append(list, name)
		}
		if len(list) == 0 {
			delete(m, "exclude_skills")
			return nil
		}
		m["exclude_skills"], _ = json.Marshal(list) // a list of strings
		return nil
	})
}

// Own are the places Ante's own skill folders are in: the folder's
// .ante/skills and your skills folder (not Claude's, nor its bundled
// ones).
func (Ante) Own(folder string) (project, yours []string) {
	if !skillfile.Linked(folder, ".ante/skills") {
		project = append(project, filepath.Join(folder, ".ante", "skills"))
	}
	return project, []string{filepath.Join(ante.Home(), "skills")}
}
