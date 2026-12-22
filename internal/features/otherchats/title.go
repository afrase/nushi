package otherchats

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/plaintext"
)

// maxTitle is the characters of a title an agent gives a chat: as many as
// the title Nushi makes of a first message, and as the note before a
// message to another chat keeps (chats' title and maxFromTitle).
const maxTitle = 80

var errTitle = fmt.Errorf("A title is one line of 1 to %d characters, with no control characters, that doesn't start with a nushi- tag or [Nushi].", maxTitle) //nolint:revive // shown as it is

// errNoTitle is a title of nothing that shows.
var errNoTitle = errors.New("A title can't be empty.") //nolint:revive // shown as it is

// titleOf is an agent's title for a chat, trimmed, or why it can't be one:
// nothing that shows, more than a line or maxTitle characters, a control
// or format character (what plaintext drops, which could hide or reorder
// the words in the sidebar), or a start that reads as Nushi's own words.
func titleOf(title string) (string, error) {
	title = strings.TrimSpace(title)
	switch {
	case !strings.ContainsFunc(title, func(r rune) bool { return unicode.IsGraphic(r) && !unicode.IsSpace(r) }):
		return "", errNoTitle
	case utf8.RuneCountInString(title) > maxTitle, plaintext.Line(title, len(title)) != title, ownWords(title):
		return "", errTitle
	}
	return title, nil
}

// ownWords says text starts as what Nushi itself writes to an agent: a
// nushi- tag, or a "[Nushi]" note of an older release.
func ownWords(text string) bool {
	lead := strings.TrimLeftFunc(text, unicode.IsSpace)
	return strings.HasPrefix(lead, "<nushi-") || strings.HasPrefix(lead, "[Nushi]")
}
