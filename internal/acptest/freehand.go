package acptest

import (
	"encoding/json"
	"maps"
	"slices"
)

// Freehand makes an Agent answer as `nushid freehand-acp` (wrapping
// freehand 0.1.3 `freehand acp`) does where Nushi's features follow it
// (docs/facts/freehand.md): it names itself "fake-freehand", advertises
// loadSession, image, embeddedContext and http MCP, and of the
// sessionCapabilities only fork (the bridge's copy; no list, delete or
// close), offers model and
// reasoning_effort config options, kept by session in the History (each
// prompt's in PromptOptions), refuses to change them while a prompt runs
// in the session ("Cannot change model or effort while a prompt is
// running.", -32000), as the bridge does, and returns invalid params
// (-32602) "Session not found." for a session it doesn't have.

// freehandAnswer is the answer to f in place of the plain fake's result,
// where Freehand's differs: its initialize, and its options with a
// session opened or loaded and after one is set.
func (a *Agent) freehandAnswer(f frame, opened string, result any) any {
	switch f.Method {
	case "initialize":
		return a.withSignIn(freehandInit())
	case "session/new", "session/fork":
		return map[string]any{"sessionId": opened, "configOptions": freehandOptions(a.History.freehandSet(opened, "", ""))}
	case "session/load":
		return map[string]any{"configOptions": freehandOptions(a.History.freehandSet(opened, "", ""))}
	case "session/set_config_option":
		var set struct{ SessionID, ConfigID, Value string }
		_ = json.Unmarshal(f.Params, &set)
		return map[string]any{"configOptions": freehandOptions(a.History.freehandSet(set.SessionID, set.ConfigID, set.Value))}
	}
	return result
}

// freehandRefuses answers f with the bridge's refusal of an option change
// while a prompt runs in its session, and says whether it did.
func (a *Agent) freehandRefuses(f frame) bool {
	if !a.Freehand || f.Method != "session/set_config_option" {
		return false
	}
	var p struct{ SessionID string }
	_ = json.Unmarshal(f.Params, &p)
	a.mu.Lock()
	busy := a.prompting[p.SessionID]
	a.mu.Unlock()
	if busy {
		a.send(frame{ID: f.ID, Error: &rpcError{Code: -32000, Message: "Cannot change model or effort while a prompt is running."}})
	}
	return busy
}

// freehandSet sets option id of session to value ("": none), and returns
// the session's options, each at its default until set.
func (h *History) freehandSet(session, id, value string) map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.freehand == nil {
		h.freehand = map[string]map[string]string{}
	}
	cur := h.freehand[session]
	if cur == nil {
		cur = map[string]string{"model": "fh-alpha", "reasoning_effort": "high"}
		h.freehand[session] = cur
	}
	if id != "" {
		cur[id] = value
	}
	return maps.Clone(cur)
}

// PromptOptions are a Freehand session's options as each of its prompts
// came, in order.
func (h *History) PromptOptions(session string) []map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.freehandAt[session])
}

// freehandPrompted notes session's options as a prompt comes.
func (h *History) freehandPrompted(session string) {
	cur := h.freehandSet(session, "", "")
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.freehandAt == nil {
		h.freehandAt = map[string][]map[string]string{}
	}
	h.freehandAt[session] = append(h.freehandAt[session], cur)
}

func freehandInit() map[string]any {
	return map[string]any{
		"protocolVersion": 1,
		"agentInfo":       map[string]any{"name": "fake-freehand", "version": "0.1.3"},
		"agentCapabilities": map[string]any{
			"loadSession":         true,
			"promptCapabilities":  map[string]any{"image": true, "embeddedContext": true},
			"mcpCapabilities":     map[string]any{"http": true, "sse": false},
			"sessionCapabilities": map[string]any{"fork": map[string]any{}},
		},
		"authMethods": []any{},
	}
}

func freehandOptions(cur map[string]string) []map[string]any {
	opts := []map[string]any{
		{
			"id":           "model",
			"name":         "Model",
			"category":     "model",
			"type":         "select",
			"currentValue": "fh-alpha",
			"options": []map[string]any{
				{"value": "fh-alpha", "name": "FH Alpha"},
				{"value": "fh-beta", "name": "FH Beta"},
			},
		},
		{
			"id":           "reasoning_effort",
			"name":         "Reasoning effort",
			"category":     "thought_level",
			"type":         "select",
			"currentValue": "high",
			"options": []map[string]any{
				{"value": "low", "name": "Low"},
				{"value": "medium", "name": "Medium"},
				{"value": "high", "name": "High"},
			},
		},
	}
	for _, o := range opts {
		o["currentValue"] = cur[o["id"].(string)]
	}
	return opts
}
