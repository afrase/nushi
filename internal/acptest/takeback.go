package acptest

import (
	"encoding/json"
	"strings"
	"time"
)

// _session/takeBack, as claude-acp-go answers it (docs/facts/claude.md):
// the session's last prompt, once a cancel stopped its turn and nothing
// has been added to the session since, leaves its history, the updates
// its turn sent with it, and the answer is {"outcome":"takenBack","text"};
// asked again, or after anything else, {"outcome":"kept","reason"}. What
// the session runs in the background goes on. A prompt a cancel overtook
// before it reached the agent's claude (the script word "unsent") is in
// no history, so it is taken back with nothing cut, whatever came since.

// sent is a session's last prompt, for a take-back.
type sent struct {
	text      string
	from, end int // the session's history before the prompt, and at its turn's end
	stopped   bool
	asked     bool
	unsent    bool // claude never had it
}

// overtaken holds a prompt containing "unsent" ahead of its turn until a
// cancel comes (10 s at most), as when a cancel overtakes a prompt
// claude-acp-go hasn't written to claude yet: then it is the last prompt,
// answered cancelled, and nothing of it goes into the session's history.
// Not cancelled in time, it runs.
func (a *Agent) overtaken(session string, blocks []string) bool {
	text := strings.Join(blocks, "\n")
	if !strings.Contains(text, "unsent") {
		return false
	}
	for i := 0; !a.cancelled(session); i++ {
		if i == 1000 {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sent == nil {
		a.sent = map[string]*sent{}
	}
	a.sent[session] = &sent{text: text, stopped: true, unsent: true}
	return true
}

// sentPrompt notes a prompt as its turn starts, before its history.
func (a *Agent) sentPrompt(session string, blocks []string) {
	a.mu.Lock()
	cwd := a.cwds[session]
	a.mu.Unlock()
	u, _ := a.History.get(cwd, session)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sent == nil {
		a.sent = map[string]*sent{}
	}
	a.sent[session] = &sent{text: strings.Join(blocks, "\n"), from: len(u)}
}

// endedPrompt notes the end of the last prompt's turn.
func (a *Agent) endedPrompt(session, stop string) {
	a.mu.Lock()
	cwd := a.cwds[session]
	a.mu.Unlock()
	u, _ := a.History.get(cwd, session)
	a.mu.Lock()
	defer a.mu.Unlock()
	if p := a.sent[session]; p != nil {
		p.stopped, p.end = stop == "cancelled", len(u)
	}
}

// takeBack answers _session/takeBack.
func (a *Agent) takeBack(f frame) {
	var req struct{ SessionID string }
	_ = json.Unmarshal(f.Params, &req)
	a.mu.Lock()
	cwd, p := a.cwds[req.SessionID], a.sent[req.SessionID]
	a.mu.Unlock()
	answer := map[string]any{"outcome": "kept", "reason": "noPrompt"}
	if p != nil {
		u, _ := a.History.get(cwd, req.SessionID)
		switch {
		case p.asked:
			answer["reason"] = "asked"
		case !p.stopped:
			answer["reason"] = "notStopped"
		case p.unsent:
			answer = map[string]any{"outcome": "takenBack", "text": p.text}
		case len(u) != p.end:
			answer["reason"] = "laterWork"
		default:
			a.History.cut(cwd, req.SessionID, p.from)
			answer = map[string]any{"outcome": "takenBack", "text": p.text}
		}
		p.asked = true
	}
	r, _ := json.Marshal(answer)
	a.send(frame{ID: f.ID, Result: r})
}

// cut keeps only the first n updates of a session's history.
func (h *History) cut(cwd, session string, n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	k := keyOf(cwd, session)
	if u := h.sessions[k]; n < len(u) {
		h.sessions[k] = u[:n:n]
	}
}

// Kept is what session's history holds, its updates one a line, in any
// folder: for a test to look for what was taken back.
func (h *History) Kept(session string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var lines []string
	for k, u := range h.sessions {
		if k.session == session {
			for _, b := range u {
				lines = append(lines, string(b))
			}
		}
	}
	return strings.Join(lines, "\n")
}
