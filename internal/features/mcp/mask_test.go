package mcp

import (
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// An Authorization header's value is found in one pass over a line,
// however many headers it holds: the searches for the line's end and the
// closing quote read each byte a bounded number of times. Counted, not
// timed.
func TestMaskAuthorizationIsLinear(t *testing.T) {
	const size = 2 << 20
	for name, h := range map[string]string{
		"quoted value":    `Authorization: "x" `,
		"quoted argument": `'Authorization: token x' `,
		"quoted name":     `"Authorization": "x", `,
		"no value":        `Authorization: "" `,
		"masked value":    `Authorization: ` + Mask + `"`,
	} {
		s := strings.Repeat(h, size/len(h)) + "\nnext"
		if _, read := authorizationSpans(s); read > 2*len(s) {
			t.Errorf("%s: read %d bytes of %d (%.0f times)", name, read, len(s), float64(read)/float64(len(s)))
		}
	}
}

// A value of the wrong kind can have a key anywhere, so all of it is hidden, and
// an edit that leaves it alone gives it back.
func TestAValueOfTheWrongKindIsHidden(t *testing.T) {
	const key = "sunflower-seeds"
	for _, field := range []string{
		`"env":["API_KEY=` + key + `"]`, `"env":"API_KEY=` + key + `"`, `"env":12345678`,
		`"headers":["Authorization: Bearer ` + key + `"]`, `"headers":"Authorization: Bearer ` + key + `"`, `"http_headers":["X: ` + key + `"]`,
		`"args":"--api-key ` + key + `"`, `"args":{"key":"` + key + `"}`, `"args":["run",["--api-key","` + key + `"],{"k":"` + key + `"}]`,
		`"command":["npx","--api-key","` + key + `"]`, `"url":["https://rain.test/?key=` + key + `"]`,
		`"oauth":"` + key + `"`, `"oauth":["` + key + `"]`, `"oauth":{"callbackUrl":["https://rain.test/?key=` + key + `"]}`,
		`"headersHelper":["print","` + key + `"]`, `"bearer_token":["` + key + `"]`,
	} {
		old := `{` + field + `,"note":"a"}`
		shown := masked(old)
		if strings.Contains(shown, key) || strings.Contains(shown, "12345678") || !strings.Contains(shown, Mask) {
			t.Errorf("%s: the page sees %s", old, shown)
		}
		if got, err := unmasked(shown, old); err != nil || got != testcheck.JSON(t, decoded(old)) {
			t.Errorf("%s sent back as shown: %s, %v", old, got, err)
		}
		if _, err := unmasked(strings.Replace(shown, `"note":"a"`, `"note":"b"`, 1), old); err == nil {
			t.Errorf("%s: hidden values went into another entry", old)
		}
	}
	for _, plain := range []string{`{"oauth":false}`, `{"args":["-v",7],"env":null,"url":null}`} {
		if got := masked(plain); strings.Contains(got, Mask) {
			t.Errorf("%s: the page sees %s", plain, got)
		}
	}
}
