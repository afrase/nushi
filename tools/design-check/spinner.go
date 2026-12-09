package main

import (
	"path/filepath"
	"regexp"
	"strings"
)

// rawSpinner is the raw-spinner rule's verdict (docs/design.md's Waiting
// words): a wait is drawn by the shared pieces, so it looks one way
// everywhere and its words move with it.
const rawSpinner = "a raw Spinner: BusyWords (words after a spinner), BusySpinner (one in an icon's place) " +
	"or a control's busy look (a view's own large one takes // design: <why>)"

// spinnerCall finds a call of Spinner itself, not BusySpinner( or
// PhoneSpinner(, which are the shared pieces made from it.
var spinnerCall = regexp.MustCompile(`\bSpinner\(`)

// kit says whether path, under root, is in a folder that makes the
// shared pieces a wait is drawn with (controls/, motion/), where a raw
// Spinner is how they are made.
func kit(root, path string) bool {
	rel, _ := filepath.Rel(root, path)
	for _, dir := range []string{"controls", "motion"} {
		if strings.HasPrefix(rel, dir+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
