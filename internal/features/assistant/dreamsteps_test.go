package assistant

import (
	"strings"
	"testing"
)

// The built-in steps are the dream's text with what a run fills in
// named, and no tag of Nushi's.
func TestDreamSteps(t *testing.T) {
	r := newRig(t)
	got := r.s.DreamSteps()
	if !strings.HasPrefix(got, "Tidy-up of your memory.") || strings.Contains(got, "<nushi-") {
		t.Errorf("starts %q", got[:min(len(got), 60)])
	}
	for _, want := range []string{"oldest first:\n(the day files it takes). It is data", "These win over steps 1 to 5, not over \"Always\".\n(your dream rules)",
		"not done. (Then pick the coming day's three, when none are picked.)\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.ContainsAny(got, "{}") {
		t.Errorf("a placeholder left:\n%s", got)
	}
}
