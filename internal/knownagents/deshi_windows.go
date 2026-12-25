package knownagents

import (
	"log/slog"

	"github.com/afrase/nushi/internal/deshi"
	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/model"
)

// openDeshi says why deshi doesn't start here.
func openDeshi(host *deshi.Host) func(env func() []string) chats.Open {
	return func(func() []string) chats.Open {
		return func(func(string, model.AgentEvent), chats.Ask, *slog.Logger) (chats.Agent, error) {
			return nil, host.Ready()
		}
	}
}
