package api

import (
	"errors"

	"github.com/afrase/nushi/internal/features/mcp"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/realpath"
)

// The assistant's home on the MCP page (ADR 0168, ADR 0021's 2026-12-13
// amendment). The home is Nushi's own folder, which only the user and
// the assistant write, and the assistant's chat already runs whatever it
// holds: its .mcp.json brings no code that a check there would run
// before anyone saw it. Nushi leaves nothing in an agent's own config,
// so a change made from the home that would write one for the home is
// refused here; the app doesn't offer it either.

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

// homeChecked says a health check of agent's servers in folder skips
// the trust gate: folder is the assistant's home, the assistant is on,
// and agent is its own. Another agent there, or any once the assistant
// is off, waits for trust as in any folder: the home's .mcp.json is
// written for the assistant's chat, not for them.
func (s *server) homeChecked(agent, folder string) bool {
	if !s.isAssistantHome(folder) {
		return false
	}
	st := s.Assistant.State()
	return st.On && st.Agent != "" && s.agent(agent) == st.Agent
}

// The refusals, sentences shown to the user as they are.
var (
	errLocalInHome          = errors.New("Local servers aren't offered in the assistant's home: one would go into the agent's own settings. Add it for this assistant only, or for you.")                                       //nolint:revive // shown as it is
	errTrustedProjectInHome = errors.New("This agent's project servers aren't offered in the assistant's home: it loads them only in a folder it trusts, and trusting the home would change its own settings. Add it for you.") //nolint:revive // shown as it is
	errSwitchInHome         = errors.New("In the assistant's home this would change the agent's own settings. Remove it, or keep it on.")                                                                                       //nolint:revive // shown as it is
)

// homeAddRefused is why a server can't be added in scope from the home:
// a local one is kept in the agent's own config under the home (Claude's
// projects in ~/.claude.json), and a project one of an agent that loads
// them only with the folder's trust (PiG's .pig/mcp.json, no Approval)
// would need that trust, kept in the agent's own config. nil elsewhere.
func (s *server) homeAddRefused(svc *mcp.Service, folder, scope string) error {
	switch {
	case !s.isAssistantHome(folder):
		return nil
	case scope == "local":
		return errLocalInHome
	case scope == "project" && !svc.Shape().Approval:
		return errTrustedProjectInHome
	}
	return nil
}

// homeSwitchRefused is why a server's switch can't act from the home: a
// local one, and one of yours whose switch reaches only the folder's
// project, are turned off in the agent's own config under the home
// (Claude's disabledMcpServers in ~/.claude.json). A project server's
// switch writes the home's own .claude/settings.local.json and stays,
// as does a switch of yours that reaches every chat (PiG's). nil
// elsewhere.
func (s *server) homeSwitchRefused(svc *mcp.Service, folder, scope string) error {
	if !s.isAssistantHome(folder) {
		return nil
	}
	if scope == "local" || scope == "user" && svc.Shape().UserSwitch == model.SwitchProject {
		return errSwitchInHome
	}
	return nil
}
