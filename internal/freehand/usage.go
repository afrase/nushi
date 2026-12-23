package freehand

import (
	"encoding/json"
	"os"
	"path/filepath"

	acp "github.com/afrase/acp-go/unstable"
)

// Freehand's ACP says nothing of how full a session's context is
// (docs/facts/freehand.md's Context use), so the bridge reads the two
// numbers Freehand's own status line is made of from the session's files
// and says them as ACP's usage_update.

// fill is how full a session's context is: the input tokens of its last
// model call, of the model's window.
type fill struct{ used, size uint64 }

// tellUsage sends session sid's fill when both numbers are known and they
// differ from the last sent. One at a time, so an older reading is never
// sent after a newer one.
func (b *bridge) tellUsage(sid string) {
	s := b.getSession(sid)
	if s == nil || b.client == nil {
		return
	}
	s.tell.Lock()
	defer s.tell.Unlock()
	now, ok := b.readFill(sid)
	if !ok || now == s.told {
		return
	}
	s.told = now
	_ = b.client.SessionUpdate(b.ctx, &acp.SessionNotification{
		SessionID: acp.SessionID(sid),
		Update:    acp.SessionUpdate{SessionUpdate: "usage_update", UsageUpdate: &acp.UsageUpdate{Used: now.used, Size: now.size}},
	})
}

// readFill is session sid's fill: .state/meta.json's last_context_tokens,
// which Freehand writes after each model call's tools and at a turn's end,
// of config.json's context_window. ok is false before the first model
// call, for a model whose window Freehand doesn't know, and for files that
// don't read. No link is followed, as for a pick's config.json.
func (b *bridge) readFill(sid string) (f fill, ok bool) {
	if validateSessionID(sid) != nil {
		return fill{}, false
	}
	root, err := os.OpenRoot(filepath.Join(b.cfg.Home, "sessions"))
	if err != nil {
		return fill{}, false
	}
	defer root.Close() //nolint:errcheck // read only
	state := filepath.Join(sid, ".state")
	for _, dir := range []string{sid, state} {
		if fi, err := root.Lstat(dir); err != nil || !fi.IsDir() {
			return fill{}, false
		}
	}
	var meta struct {
		Used uint64 `json:"last_context_tokens"`
	}
	var cfg struct {
		Window uint64 `json:"context_window"`
	}
	if !readInto(root, filepath.Join(state, "meta.json"), &meta) || !readInto(root, filepath.Join(sid, "config.json"), &cfg) {
		return fill{}, false
	}
	return fill{used: meta.Used, size: cfg.Window}, meta.Used > 0 && cfg.Window > 0
}

// readInto decodes the JSON of name inside root into v (readNoLink).
func readInto(root *os.Root, name string, v any) bool {
	raw, _, err := readNoLink(root, name)
	return err == nil && json.Unmarshal(raw, v) == nil
}
