// Package otherchats is the agent's reach into the other chats open in
// Nushi (ADR 0158, 0170): the chats_list and chat_read tools every chat
// with Nushi's tools gets, and chats_activity while the assistant is on,
// read-only, beside show and the dev server tools; and chat_send and
// chat_new, which message another chat or start one, while the setting
// lets them. A read never wakes, reopens or marks seen the chat it
// reads; the harness's own ask before each call is the only gate.
package otherchats

import (
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/chattext"
	"github.com/afrase/nushi/internal/model"
)

// maxText is how many characters of a transcript chat_read returns at
// most: about 10,000 tokens, enough for the last few turns of a chat
// without filling the reader's context.
const maxText = 40_000

// errBefore is a before that gives nothing: it names no message or tool
// call of the chat, or nothing is left before it.
var errBefore = errors.New("nothing in that chat comes before that: it changed since (a rewind, or a compaction). Call chat_read again without before")

// page is the end of a transcript as text.
type page struct {
	text  string // the entries, oldest first
	older string // the id to pass as before for the text before it; "" at the chat's start
	cut   bool   // the last entry here was too long and its start is left out
}

// textPage is the end of a transcript (its readable items, newest first)
// as text: as many whole entries as fit in limit characters, and of a
// newest entry longer than limit, its end. It stops taking items once it
// knows whether any older one is left out. agent is the chat's agent as
// people read it, which its messages are headed with.
func textPage(newest iter.Seq[model.Item], agent string, limit int) page {
	var p page
	var picked []string // newest first
	size, last := 0, ""
	for it := range newest {
		e := chattext.Entry(it, agent, time.Local) //nolint:gosmopolitan // the Mac's clock, as the app shows a message's time
		n := utf8.RuneCountInString(e) + 1         // the line between
		if size+n > limit && len(picked) > 0 {
			p.older = last
			break
		}
		if size+n > limit { // the newest alone is too long: its end, and the page is full
			e, p.cut = tail(e, limit), true
		}
		picked, size, last = append(picked, e), size+n, it.ID
	}
	slices.Reverse(picked)
	p.text = strings.Join(picked, "\n")
	return p
}

// tail is the end of an entry too long for limit: its heading, a line
// saying what was left out, and as much of its end as fits.
func tail(e string, limit int) string {
	head, body, _ := strings.Cut(e, "\n")
	runes := []rune(body)
	keep := max(0, limit-utf8.RuneCountInString(head)-80)
	if keep >= len(runes) {
		return e
	}
	return fmt.Sprintf("%s\n[The first %d characters of this message are left out.]\n…%s", head, len(runes)-keep, string(runes[len(runes)-keep:]))
}
