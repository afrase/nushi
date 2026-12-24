package freehand

import (
	"encoding/json"
	"os"
	"path/filepath"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// Freehand's ACP says nothing of how full a session's context is or what
// the session has cost (docs/facts/freehand.md's Context and cost), so the
// bridge reads what Freehand's own status line is made of from the
// session's files and says it as ACP's usage_update.

// sessionUsage is what the bridge says of a session: the input tokens of its
// last model call of the model's window, both 0 when either isn't known,
// and its cost so far in USD, when Freehand shows one (costed).
type sessionUsage struct {
	used, size uint64
	cost       float64
	costed     bool
}

// tellUsage sends session sid's usage when its files read and say something
// else than what was sent last. With spent, at a turn's end, it sends it
// whatever they say, spent in its _meta (model.SpentBeforeMeta). One at a
// time, so an older reading is never sent after a newer one.
func (b *bridge) tellUsage(sid string, spent *float64) {
	s := b.getSession(sid)
	if s == nil || b.client == nil {
		return
	}
	s.tell.Lock()
	defer s.tell.Unlock()
	now, _, ok := b.readUsage(sid)
	if !ok {
		now = s.told // files that don't read say nothing new
	}
	switch {
	case s.estimate == 0:
	case ok && now.used != s.wasUsed: // the model was called since
		s.estimate = 0
	case now.size > 0:
		now.used = s.estimate
	}
	if now == s.told && spent == nil {
		return
	}
	s.told = now
	u := &acp.UsageUpdate{Used: now.used, Size: now.size}
	if now.costed {
		u.Cost = &acp.Cost{Amount: now.cost, Currency: "USD"}
	}
	if spent != nil {
		u.Meta = model.SpentBeforeMeta(*spent)
	}
	_ = b.client.SessionUpdate(b.ctx, &acp.SessionNotification{
		SessionID: acp.SessionID(sid),
		Update:    acp.SessionUpdate{SessionUpdate: "usage_update", UsageUpdate: u},
	})
}

// readUsage reads session sid's .state/meta.json, which Freehand writes
// after each model call's tools and at a turn's end, and the window in its
// config.json, or, null there, what Freehand knows of the model (window): a
// session keeps the null of a model unknown when it was picked. spent is the cost so
// far, nil when Freehand doesn't know it; Freehand shows one only once a
// model call was made. ok is false for files that don't read. No link is
// followed, as for a pick's config.json.
func (b *bridge) readUsage(sid string) (u sessionUsage, spent *float64, ok bool) {
	cfg := b.readSessionConfig(sid)
	if cfg == nil {
		return u, nil, false
	}
	window := cfg.tokens("context_window")
	if window == 0 { // also with no meta.json yet: Freehand is asked before the first turn, not in it
		window = b.window(cfg, readModelsCache(b.cfg.Home))
	}
	var meta struct {
		Context   uint64  `json:"last_context_tokens"`
		Input     uint64  `json:"input_tokens"`
		Cost      float64 `json:"cost_usd"`
		CostKnown *bool   `json:"cost_known"`
	}
	if json.Unmarshal(b.readMeta(sid), &meta) != nil {
		return u, nil, false
	}
	if meta.Context > 0 && window > 0 {
		u.used, u.size = meta.Context, uint64(window)
	}
	if meta.CostKnown == nil || *meta.CostKnown { // known unless it says not, as Freehand has it
		spent = &meta.Cost
		if meta.Input > 0 {
			u.cost, u.costed = meta.Cost, true
		}
	}
	return u, spent, true
}

// readInto decodes the JSON of name inside root into v (readNoLink).
func readInto(root *os.Root, name string, v any) bool {
	raw, _, err := readNoLink(root, name)
	return err == nil && json.Unmarshal(raw, v) == nil
}

// readMeta is what session sid's .state/meta.json holds, nil when it
// doesn't read; neither its folder nor .state may be a link.
func (b *bridge) readMeta(sid string) []byte {
	if validateSessionID(sid) != nil {
		return nil
	}
	root, err := os.OpenRoot(filepath.Join(b.cfg.Home, "sessions"))
	if err != nil {
		return nil
	}
	defer root.Close() //nolint:errcheck // read only
	state := filepath.Join(sid, ".state")
	for _, dir := range []string{sid, state} {
		if fi, err := root.Lstat(dir); err != nil || !fi.IsDir() {
			return nil
		}
	}
	raw, _, err := readNoLink(root, filepath.Join(state, "meta.json"))
	if err != nil {
		return nil
	}
	return raw
}
