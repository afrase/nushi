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

// secondCue is the second-cue rule's verdict (docs/design.md's Waiting
// words move): a Button shows its own wait with its running words after
// a spinner, so a spinner of the view's own in the same file is a second
// moving cue for that wait, unless it says another's.
const secondCue = "a wait's spinner in a file whose Button has running words, which show its wait: " +
	"one moving cue a wait, the pressed control's; one for another wait takes // design: <which wait>"

var (
	// runningWords finds a Button's running words.
	runningWords = regexp.MustCompile(`\brunningLabel:`)
	// waitCue finds a view's own wait cue: a spinner, or words after one.
	waitCue = regexp.MustCompile(`\b(?:BusySpinner|BusyWords(?:\.later)?)\(`)
)

// bareSpinner is the bare-spinner rule's verdict (docs/design.md's
// Content on its way is its shape): a spinner with no words standing in
// for what a view will show says only that something runs; skeletons
// shaped like what comes say what and where, and keep its room.
const bareSpinner = "a spinner with no words standing in for content: Skeleton in a Shimmer (skeleton.dart), " +
	"shaped like what comes"

// bareWords finds BusyWords given no words, a spinner alone.
var bareWords = regexp.MustCompile(`\bBusyWords(?:\.later)?\(\s*(?:''|"")`)
