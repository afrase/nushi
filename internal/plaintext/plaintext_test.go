package plaintext

import "testing"

// Control and format characters go (bidi marks, zero-width spaces, tag
// characters, the BOM, the Arabic letter mark); joiners, variation
// selectors and invalid bytes' replacement stay; Text keeps line breaks
// and tabs, Line drops them; both cut at a character.
func TestTextAndLine(t *testing.T) {
	for _, c := range []struct{ in, text, line string }{
		{"a\u202eb\u200bc\ufeffd\u061ce\U000E0041f", "abcdef", "abcdef"},
		{"one\ntwo\tthree\r\x1b[31m", "one\ntwo\tthree[31m", "onetwothree[31m"},
		{"a\u2028b\u2029c", "abc", "abc"},
		{"a\x00\x1b[31mb", "a[31mb", "a[31mb"},
		{"\U0001F469\u200d\U0001F4BB \u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645 \u2764\ufe0f", "\U0001F469\u200d\U0001F4BB \u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645 \u2764\ufe0f",
			"\U0001F469\u200d\U0001F4BB \u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645 \u2764\ufe0f"},
		{"Jos\xe9", "Jos\ufffd", "Jos\ufffd"},
	} {
		if got := Text(c.in, 1<<10); got != c.text {
			t.Errorf("Text(%q) = %q, want %q", c.in, got, c.text)
		}
		if got := Line(c.in, 1<<10); got != c.line {
			t.Errorf("Line(%q) = %q, want %q", c.in, got, c.line)
		}
	}
	if got := Text("ab\u00e9cd", 3); got != "ab" {
		t.Errorf("cut inside a character: %q", got)
	}
}
