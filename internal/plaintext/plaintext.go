// Package plaintext cleans someone else's words (GitHub's, Jira's, a
// commit's author) for a field of their own, shown or given to an agent
// and never rendered: valid UTF-8, without control or format characters
// (bidi marks, zero-width spaces, tag characters, which could hide or
// reorder what's around them), cut at a character to a limit.
package plaintext

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Text is s cleaned, its line breaks and tabs kept, at most limit bytes.
func Text(s string, limit int) string { return clean(s, limit, true) }

// Line is s cleaned for a line of its own: its line breaks and tabs
// dropped too, at most limit bytes.
func Line(s string, limit int) string { return clean(s, limit, false) }

func clean(s string, limit int, lines bool) string {
	var b strings.Builder
	for _, r := range strings.ToValidUTF8(s, "\ufffd") {
		if hidden(r) && (!lines || r != '\n' && r != '\t') {
			continue
		}
		if b.Len()+utf8.RuneLen(r) > limit {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

// hidden is a control or format character, or a line or paragraph
// separator. The zero-width joiner and non-joiner stay, as sumi keeps
// them: they join an emoji's parts and shape Persian and Indic words,
// and hide nothing. Variation selectors are marks, not format
// characters, and stay too.
func hidden(r rune) bool {
	switch r {
	case '\u200c', '\u200d':
		return false
	case '\u2028', '\u2029':
		return true
	}
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
}
