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

// ownTitle is the title t a chat has when nobody named it, its agent's or
// its first message's, as chat_rename's answer gives it, and whether t is
// itself no title an agent may give (Codex titles a session with its whole
// first prompt): own is then t on one line, cut to maxTitle characters.
func ownTitle(t string) (own string, cut bool) {
	if own, err := titleOf(t); err == nil {
		return own, false
	}
	own = strings.Join(strings.Fields(plaintext.Text(t, 3*len(t))), " ") // 3: what an invalid byte becomes
	if r := []rune(own); len(r) > maxTitle {
		own = string(r[:maxTitle-1]) + "…"
	}
	return own, true
}

// ownWords says text starts as what Nushi itself writes to an agent: a
// nushi- tag, or a "[Nushi]" note of an older release.
func ownWords(text string) bool {
	lead := strings.TrimLeftFunc(text, unicode.IsSpace)
	return strings.HasPrefix(lead, "<nushi-") || strings.HasPrefix(lead, "[Nushi]")
}
