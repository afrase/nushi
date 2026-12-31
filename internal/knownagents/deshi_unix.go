//go:build unix

package knownagents

import (
	"log/slog"

	"github.com/afrase/nushi/internal/deshi"
	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/model"
)

// openDeshi starts deshi for a chat on host.
func openDeshi(host *deshi.Host) func(env func() []string) chats.Open {
	return func(env func() []string) chats.Open {
		host.UseEnv(env)
		return func(tell func(session string, e model.AgentEvent), ask chats.Ask, log *slog.Logger) (chats.Agent, error) {
			agent, err := host.Open(env, tell, ask, log)
			if err != nil {
				return nil, err // not a nil *deshi.Agent in a chats.Agent
			}
			return agent, nil
		}
	}
}

// What a deshi Agent can do beyond a plain one (capabilities.go).
var (
	_ chats.ModelStarter = (*deshi.Agent)(nil)
	_ chats.Continuer    = (*deshi.Agent)(nil)
	_ chats.Inspector    = (*deshi.Agent)(nil)
	_ chats.Freer        = (*deshi.Agent)(nil)
	_ chats.Compacter    = (*deshi.Agent)(nil)
	_ chats.Rewinder     = (*deshi.Agent)(nil)
	_ chats.Asker        = (*deshi.Agent)(nil)
	_ chats.InUse        = (*deshi.InUseError)(nil)
)
