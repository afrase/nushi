//go:build unix

package deshi

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/skillfile"
)

// The marks of the cards in front of a message, as the composer writes them
// (withReplies in app/lib/composer/replies.dart).
var (
	cards    = regexp.MustCompile(`^<!-- (reply \d+|from) -->\n`)
	cardsEnd = regexp.MustCompile(`(?m)^<!-- end of replies -->$`)
)

// typedWords is what the user typed of a message, which may begin with the /name of a
// skill: what follows the cards, if it has any.
func typedWords(text string) string {
	if !cards.MatchString(text) {
		return text
	}
	if end := cardsEnd.FindStringIndex(text); end != nil {
		return text[end[1]:]
	}
	return "" // the cards alone
}

// loaded shows the skill that message n named, as Claude's own call for one reads.
func (v *view) loaded(n int64, b harness.Input) {
	if b.Skill == nil {
		return
	}
	input, _ := json.Marshal(struct { // strings always marshal
		Skill string `json:"skill"`
		File  string `json:"file"`
	}{b.Skill.Name, b.Skill.File})
	v.tell(model.CallChanged{Item: model.Item{ID: v.id("l", n), Kind: model.ToolCall, Title: firstLine("Load skill: " + skillfile.Clean(b.Skill.Name)),
		ToolKind: "other", Tool: "Skill", Status: "completed", Input: string(input), OfMessage: true}})
}

// refused is why the library didn't take a message, as Nushi's chats read it. If that
// is over a skill, the files are others now than the menu says.
func (s *session) refused(err error) error {
	e, ok := errors.AsType[*harness.SkillError](err)
	if !ok {
		return said(err)
	}
	s.listCommands(false)
	_, switches := s.lib.Skills("") // an error is over the user's own file, which the reason then names
	return messageError{skillRefused(e, switches == nil)}
}

// skillRefused is why a message that names a skill wasn't sent, with where that is
// mended: in the skill's file if that is at fault.
func skillRefused(e *harness.SkillError, itsFile bool) error {
	name := skillfile.Clean(e.Name)
	if e.Off {
		return errors.New("the skill " + name + " is turned off. Turn it on in Settings › Skills")
	}
	why := strings.TrimSuffix(skillfile.Clean(e.Err.Error()), ".")
	if itsFile {
		why += ". Its file is " + skillfile.Clean(e.File)
	}
	return errors.New("the skill " + name + " can't be used: " + why)
}
