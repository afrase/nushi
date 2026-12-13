package acptest

import (
	"encoding/json"
	"strings"
)

// Failures for the assistant's chat, which goes on in a fresh session
// after them (ADR 0168, beta 2):
//
//   - a prompt with a line holding "fail once" fails the first time that
//     line reaches any of a History's sessions: the prompt answers a
//     JSON-RPC error, as an overloaded provider's turn ends, after a tool
//     call when the prompt says "tool". The same line sent again is
//     answered as any prompt, so a message sent once more goes through;
//   - FailLoad makes a folder's next session/load fail, once, with an
//     error that isn't a gone session's, as an agent update that broke
//     its reopen.

// FailLoad makes the next session/load in folder cwd fail, once.
func (h *History) FailLoad(cwd string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.failLoads == nil {
		h.failLoads = map[string]bool{}
	}
	h.failLoads[keyOf(cwd, "").cwd] = true
}

// loadFails says this session/load in cwd fails, taking FailLoad's mark.
func (h *History) loadFails(cwd string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	k := keyOf(cwd, "").cwd
	if !h.failLoads[k] {
		return false
	}
	delete(h.failLoads, k)
	return true
}

// firstFailure says line hasn't failed a prompt yet, and marks it.
func (h *History) firstFailure(line string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.failed[line] {
		return false
	}
	if h.failed == nil {
		h.failed = map[string]bool{}
	}
	h.failed[line] = true
	return true
}

// failsNow answers f with an error when it is a session/load FailLoad
// marked, or a prompt whose "fail once" line fails now, and says so.
func (a *Agent) failsNow(f frame) bool {
	var p struct {
		SessionID string `json:"sessionId"`
		Cwd       string `json:"cwd"`
		Prompt    []struct {
			Text string `json:"text"`
		} `json:"prompt"`
	}
	_ = json.Unmarshal(f.Params, &p)
	switch f.Method {
	case "session/load":
		if a.History.loadFails(p.Cwd) {
			a.fail(f, "Internal error: the session's file can't be read")
			return true
		}
	case "session/prompt":
		var blocks []string
		for _, b := range p.Prompt {
			blocks = append(blocks, b.Text)
		}
		if a.failsOnce(p.SessionID, blocks) {
			a.fail(f, "Overloaded: try again later")
			return true
		}
	}
	return false
}

// failsOnce runs a "fail once" prompt's script when its line fails now:
// the prompt kept as sent, a tool call first for "tool", and true, for
// an error answer.
func (a *Agent) failsOnce(session string, blocks []string) bool {
	text := strings.Join(blocks, "\n")
	var line string
	for l := range strings.Lines(text) {
		if strings.Contains(l, "fail once") {
			line = strings.TrimSpace(l)
			break
		}
	}
	if line == "" || !a.History.firstFailure(line) {
		return false
	}
	a.History.prompted(session, blocks)
	if strings.Contains(text, "tool") {
		id := "fail-" + line // a call of its own in each turn, as an agent's ids are
		a.update(session, map[string]any{"sessionUpdate": "tool_call", "toolCallId": id, "title": "Run " + line, "kind": "execute",
			"status": "in_progress", "rawInput": map[string]any{"command": line}})
		a.update(session, map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": id, "status": "completed"})
	}
	return true
}
