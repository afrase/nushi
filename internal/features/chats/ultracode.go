package chats

import (
	"context"
	"errors"
	"strconv"

	"github.com/afrase/nushi/internal/model"
)

// ultracodeID is the chat's Ultracode option, Nushi's own: the daemon
// keeps it, and the agent gets it in its sessions' _meta.
const ultracodeID = "nushi:ultracode"

func (c *chat) ultracodeOption() model.ConfigOption {
	return model.ConfigOption{ID: ultracodeID, Name: "Ultracode", Category: "ultracode", Type: "boolean",
		Current:     strconv.FormatBool(c.ultracode.Load()),
		Description: "Standing multi-agent workflows on every task; changing it restarts the chat's agent"}
}

// setUltracode turns a chat's Ultracode on or off: kept with the chat,
// and given to the agent when its session next opens. An agent running
// is put to sleep and woken, so the session opens again now (model and
// effort kept, as after any sleep); only while the chat is free for it
// (restartFreeLocked), since that ends side chats and would stop a turn
// or a background task. Otherwise the change waits for it, with wait
// (pending.go), or is refused.
func (s *Service) setUltracode(ctx context.Context, c *chat, on, wait bool) error {
	c.mu.Lock()
	switch {
	case c.kind.UltracodeMeta == nil:
		c.mu.Unlock()
		return errors.New("the agent has no ultracode")
	case c.ultracode.Load() == on:
		c.mu.Unlock()
		return nil
	case c.parent != nil:
		c.mu.Unlock()
		return errors.New("a side chat has its chat's ultracode")
	}
	running := c.agent != nil
	if running && !c.restartFreeLocked() {
		busy := errors.New("Ultracode changes once the agent is done: no turn, background task or side chat running")
		if wait {
			c.waitLocked(ultracodeID, pendingChange{value: strconv.FormatBool(on)}, busy)
			busy = nil
		}
		c.mu.Unlock()
		return busy
	}
	c.storeUltracodeLocked(on, running)
	c.mu.Unlock()
	if !running {
		return nil
	}
	if err := s.Sleep(c.id); err != nil {
		return err
	}
	return s.awake(ctx, c)
}

// storeUltracodeLocked keeps the chat's Ultracode and shows it; reopen
// says whether its agent's session opens again for it.
func (c *chat) storeUltracodeLocked(on, reopen bool) {
	c.ultracode.Store(on)
	c.saveLocked(func(s *model.ChatRecord) { s.Ultracode = on })
	if i := configIndex(c.config, ultracodeID); i >= 0 {
		c.config[i] = c.ultracodeOption()
	}
	c.configChangedLocked()
	c.logLocked().Info("chat ultracode", "on", on, "reopen", reopen)
}
