package api

import "github.com/afrase/nushi/internal/realpath"

// The assistant's home on the MCP page (ADR 0168, ADR 0021's 2026-12-13
// amendment). The home is Nushi's own folder, which only the user and
// the assistant write, and the assistant's chat already runs whatever it
// holds: its .mcp.json brings no code that a check there would run
// before anyone saw it.

// isAssistantHome says folder is the assistant's home, by its real path:
// a link to the home is the home. Not a folder inside it: the agent runs
// in the home itself.
func (s *server) isAssistantHome(folder string) bool {
	if s.Assistant == nil || folder == "" {
		return false
	}
	home := s.Assistant.State().Home
	return home != "" && realpath.Of(folder) == realpath.Of(home)
}
