//go:build unix

package deshiskills

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/skillfile"
)

// List returns the skills in folder, the shared ones and those that can't be used
// among them. If deshi's own switches can't be read, it uses no skill at all, and
// the list says why.
func (d Deshi) List(_ context.Context, folder string) (model.Skills, error) {
	lib, err := d.Host.Library()
	if err != nil {
		return model.Skills{NoSkills: err.Error(), NoSwitch: err.Error()}, nil //nolint:nilerr // said in the list
	}
	places, gone := lib.SkillPlaces(folder)
	out := model.Skills{ReadsShared: true, About: about(folder, roots(folder, places))}
	if gone != nil {
		out.About["project"] = "Can’t read this folder: " + sentence(gone)
		folder = "" // yours are there all the same
	}
	all, err := lib.Skills(folder)
	if err != nil {
		out.NoSwitch = err.Error()
	}
	for _, s := range all {
		out.Skills = append(out.Skills, row(s))
	}
	return out, nil
}

// row is a skill of the library's as the page has it.
func row(s harness.Skill) model.Skill {
	name, description := skillfile.Clean(s.Name), skillfile.Clean(s.Description)
	dir := filepath.Dir(s.File)
	linked, _ := os.Readlink(dir) // an error is a folder of its own
	r := model.Skill{Name: name, Description: description, Source: source(s.Place), Path: dir, Linked: linked,
		Everywhere: s.Place.Shared && !s.Place.Project, Tokens: skillfile.Tokens(name + description)}
	r.State, r.Problem = state(s)
	return r
}

// state is a skill's state, with why it can't be used, or how little the list
// for the model has room to say of it.
func state(s harness.Skill) (state, problem string) {
	switch {
	case s.Err != nil:
		return model.SkillUnusable, "Not used: " + sentence(s.Err)
	case s.HiddenBy != "":
		return model.SkillUnusable, "Not used here: " + skillfile.Clean(filepath.Dir(s.HiddenBy)) + " comes first."
	case s.Off:
		return "off", ""
	case s.OnlyUser:
		return "user-invocable-only", ""
	case s.OnlyModel:
		state = "model-only"
	default:
		state = "on"
	}
	switch {
	case s.Told == "name":
		problem = "The list is full: chats get only its name."
	case s.Told != "":
	case s.OnlyModel:
		problem = "The list is full: chats aren’t told of it."
	default:
		problem = "The list is full: chats aren’t told of it. /" + skillfile.Clean(s.Name) + " works."
	}
	return state, problem
}

// sentence is err's text as the end of a sentence, whatever is in the names it
// has from a file.
func sentence(err error) string {
	return strings.TrimSuffix(skillfile.Clean(err.Error()), ".") + "."
}

// SetSkillOn turns every skill of that name on or off, in all folders, and tells
// the open chats which commands there are now. One that can't be used has no
// switch.
func (d Deshi) SetSkillOn(_ context.Context, folder, from, name string, on bool) error {
	lib, err := d.Host.Library()
	if err != nil {
		return err
	}
	if _, gone := lib.SkillPlaces(folder); gone != nil {
		folder = "" // as List has it
	}
	all, err := lib.Skills(folder)
	if err != nil {
		return err
	}
	var refused error
	for _, s := range all {
		if skillfile.Clean(s.Name) != name || source(s.Place) != from {
			continue
		}
		if state, problem := state(s); state == model.SkillUnusable {
			refused = cmp.Or(refused, errors.New(problem))
			continue
		}
		if err := lib.TurnSkill(s.Name, on); err != nil {
			return err
		}
		d.Host.SkillsChanged()
		return nil
	}
	return cmp.Or(refused, errors.New("Deshi has no skill "+name+" here any more"))
}
