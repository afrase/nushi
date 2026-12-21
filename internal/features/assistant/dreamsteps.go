package assistant

import (
	"strings"
)

// DreamSteps is the dream's text (v3 7.4) as the dream's sheet shows it
// read only, under Show built-in steps: Nushi's bare tag left out, the
// day files and the user's rules named in place of what a run fills in.
func (s *Service) DreamSteps() string {
	text := strings.TrimLeft(tag.ReplaceAllString(dreamText, ""), "\n")
	return strings.NewReplacer("{days}", "(the day files it takes)", "{rules}", "(your consolidation rules)").Replace(text)
}
