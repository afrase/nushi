package acptest

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// Antigravity makes an Agent answer as agy 1.5.25 (`agy acp`) did on a
// fake model, where Nushi's features follow it (docs/facts/antigravity.md):
//
//   - initialize as agy's own (no mcpCapabilities, snake_case twins, four
//     auth methods); behind a login with Agent.SignIn, it refuses
//     session/new, load and list with Authentication required (-32000)
//     until one of them signs in, as SignIn says (Nushi offers only the
//     browser logins: agy's API key and Agent Platform sign in only the
//     process asked, so the fake doesn't play them);
//   - a session has legacy modes and models and the config options
//     "model", "thought_level" (its levels the model's) and "mode"
//     (default, accept-edits, plan), kept per process: a reopened
//     session starts from the defaults again; setting one is answered
//     with all three and followed by config_option_update (and
//     current_mode_update for a mode), the answer and its updates sent
//     together (agyState.order);
//   - session/new is followed by available_commands_update and
//     usage_update; a session's first prompt titles it (its first line);
//   - session/load replays before it answers, each tool call once, in its
//     end state; an unknown id is -32002 "Session not found: <id>", in
//     any folder; session/list ignores cwd;
//   - every tool update repeats the whole call, with agy's extra "name"
//     and "args"; a file tool is titled "File <path>", relative to the
//     folder the agent runs in (agyDir), not the session's;
//   - "permission" runs a command that asks: in_progress, then pending,
//     then the request, with string ids and only "allow" and "deny"; a
//     deny or a cancelled answer fails the call and ends the turn;
//   - "question" asks with q1 and q1_other (one choice) and q2 and
//     q2_other (several), and answers as agy's model reads it;
//   - "read" reads notes.txt, "steps" sends update_steps as a plain call;
//   - "slow" streams, then waits for a cancel; "sleep" runs a command
//     until one, whose call fails before the answer; "daemon" starts a
//     daemon command, its call left in_progress for ever;
//   - a prompt's answer has its usage, after a usage_update, unless it
//     was cancelled mid-stream; a load says the last use and the title;
//   - as it signs in, a process takes over other processes' unfinished
//     turns, and a folder's hooks run in every session of a process
//     (antigravity_pickup.go, as agy issue 1872 has it).

// agyState is what an agy process keeps beside the plain agent's.
type agyState struct {
	// order is held from an answer's options to its last update, so one
	// set's updates never come after a later set's answer: each request
	// is answered on a goroutine of its own, and a set's config_option_update
	// sent after the next set's answer would put the chat back on the
	// options before it, as no agent that reports its options in the order
	// they changed does.
	order    sync.Mutex
	mu       sync.Mutex
	options  map[string]map[string]string // by session, this process's
	bares    map[string]bool              // sessions whose turn was cancelled mid-stream: its answer has no usage
	signedIn bool                         // its first session request came (antigravity_pickup.go)
}

// bare marks session's running turn as cancelled mid-stream.
func (s *agyState) bare(session string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bares[session] = true
}

// usage says whether session's turn's answer has its usage, as agy's does
// unless it was cancelled mid-stream; it forgets the mark.
func (s *agyState) usage(session string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	bare := s.bares[session]
	delete(s.bares, session)
	return !bare
}

// agyDir is the folder the fake says it runs in, as agy titles file calls.
const agyDir = "/nushi-data/antigravity"

// agyModels are the fake's models, each with its thinking levels, the
// first the default.
var agyModels = []struct {
	id, name string
	levels   []string
}{
	{"gemini-fake-pro", "Gemini Fake Pro", []string{"low", "high"}},
	{"gemini-fake-flash", "Gemini Fake Flash", []string{"low", "medium", "high"}},
}

var agyModes = []map[string]any{
	{"id": "default", "name": "Default", "description": "Ask before edits and commands, per your permission settings."},
	{"id": "accept-edits", "name": "Accept edits", "description": "Approve file edits in the workspace without asking."},
	{"id": "plan", "name": "Plan", "description": "Plan carefully before executing a task."},
}

var agyMethods = []map[string]any{
	{"id": "oauth-personal", "name": "Log in with Google", "description": "Log in with your Google account"},
	{"id": "oauth-business", "name": "Log in with Gemini Enterprise", "description": "Log in with your Gemini Enterprise account"},
	{"id": "gemini-api-key", "name": "Gemini API key", "description": "Use an API key with Gemini Developer API"},
	{"id": "agent-platform", "name": "Gemini Enterprise Agent Platform", "description": "Use Gemini Enterprise Agent Platform (formerly Vertex AI) with Application Default Credentials"},
}

func agyInit() map[string]any {
	none := map[string]any{}
	caps := map[string]any{"resume": none, "close": none, "load": none, "list": none, "additionalDirectories": none, "fork": none}
	return map[string]any{"protocolVersion": 1, "agentInfo": map[string]any{"name": "fake-antigravity", "version": "1.5.25"},
		"agentCapabilities": map[string]any{"loadSession": true, "load_session": true,
			"promptCapabilities":  map[string]any{"image": true, "audio": false, "embeddedContext": true},
			"sessionCapabilities": caps, "session_capabilities": caps, "auth": map[string]any{"logout": none},
			"_meta": map[string]any{"antigravity": map[string]any{"tier": true, "systemPrompt": map[string]any{"append": true}, "autoReview": true}}},
		"authMethods": agyMethods}
}

func (a *Agent) agy() *agyState {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.agyState == nil {
		a.agyState = &agyState{options: map[string]map[string]string{}, bares: map[string]bool{}}
	}
	return a.agyState
}

// agyOptions is session's options, id first set to value if one is named:
// the config options, the legacy models and modes, and an error for a
// value agy doesn't offer.
func (a *Agent) agyOptions(session, id, value string) (config []map[string]any, models, modes map[string]any, err error) {
	s := a.agy()
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.options[session]
	if cur == nil {
		cur = map[string]string{"model": agyModels[0].id, "thought_level": agyModels[0].levels[0], "mode": "default"}
		s.options[session] = cur
	}
	levels := func(model string) []string {
		for _, m := range agyModels {
			if m.id == model {
				return m.levels
			}
		}
		return nil
	}
	switch id {
	case "":
	case "model":
		if levels(value) == nil {
			return nil, nil, nil, fmt.Errorf("Unknown model ID: %s", value)
		}
		cur["model"], cur["thought_level"] = value, levels(value)[0]
	case "thought_level":
		if !strings.Contains(" "+strings.Join(levels(cur["model"]), " ")+" ", " "+value+" ") {
			return nil, nil, nil, fmt.Errorf("Thinking level %q is not offered for model %q", value, cur["model"])
		}
		cur[id] = value
	case "mode":
		cur[id] = value
	}
	var modelChoices, levelChoices, pairs []map[string]any
	for _, m := range agyModels {
		modelChoices = append(modelChoices, map[string]any{"value": m.id, "name": m.name})
		for _, l := range m.levels {
			pairs = append(pairs, map[string]any{"modelId": m.id + "-" + l, "name": m.name + " (" + l + ")"})
		}
	}
	for _, l := range levels(cur["model"]) {
		levelChoices = append(levelChoices, map[string]any{"value": l, "name": strings.ToUpper(l[:1]) + l[1:]})
	}
	var modeChoices []map[string]any
	for _, m := range agyModes {
		modeChoices = append(modeChoices, map[string]any{"value": m["id"], "name": m["name"], "description": m["description"]})
	}
	option := func(id, name string, choices []map[string]any) map[string]any {
		return map[string]any{"id": id, "name": name, "category": id, "type": "select", "currentValue": cur[id], "options": choices}
	}
	config = []map[string]any{option("model", "Model", modelChoices), option("thought_level", "Thinking Level", levelChoices), option("mode", "Mode", modeChoices)}
	models = map[string]any{"availableModels": pairs, "currentModelId": cur["model"] + "-" + cur["thought_level"]}
	modes = map[string]any{"currentModeId": cur["mode"], "availableModes": agyModes}
	return config, models, modes, nil
}

// agyCommands is what agy sends once a session is open.
var agyCommands = map[string]any{"sessionUpdate": "available_commands_update", "availableCommands": []map[string]any{
	{"name": "goal", "description": "Keep working toward a goal"},
	{"name": "compact", "description": "Compact the conversation"},
	{"name": "plan", "description": "Plan before making changes"},
}}

// antigravityAnswer answers a request with agy's result where it isn't
// the plain agent's, which is result; opened is the session the request
// opened, if it did (session/new, load or fork).
func (a *Agent) antigravityAnswer(f frame, opened string, result any) {
	s := a.agy()
	s.order.Lock()
	defer s.order.Unlock()
	var set struct{ SessionID, ConfigID, Value, ModeID string }
	_ = json.Unmarshal(f.Params, &set)
	var after []map[string]any
	switch f.Method {
	case "initialize":
		result = agyInit()
	case "session/new", "session/load", "session/fork":
		config, models, modes, _ := a.agyOptions(opened, "", "")
		result = map[string]any{"sessionId": opened, "models": models, "modes": modes, "configOptions": config}
		after = []map[string]any{agyCommands, {"sessionUpdate": "usage_update", "used": 0, "size": 1048576}}
		if prompts := a.History.Prompts(opened); f.Method == "session/load" && len(prompts) > 0 {
			// A load says the last model call's use and the session's title.
			title, _, _ := strings.Cut(strings.Join(prompts[0], "\n"), "\n")
			after[1]["used"] = agyUsed
			after = append(after, map[string]any{"sessionUpdate": "session_info_update", "title": title})
		}
	case "session/set_config_option", "session/set_mode":
		id, value := set.ConfigID, set.Value
		if f.Method == "session/set_mode" {
			id, value = "mode", set.ModeID
		}
		config, _, _, err := a.agyOptions(set.SessionID, id, value)
		if err != nil {
			a.send(frame{ID: f.ID, Error: &rpcError{Code: -32602, Message: err.Error()}})
			return
		}
		result = map[string]any{"configOptions": config}
		if f.Method == "session/set_mode" {
			result = map[string]any{}
		}
		if id == "mode" {
			after = append(after, map[string]any{"sessionUpdate": "current_mode_update", "currentModeId": value})
		}
		after = append(after, map[string]any{"sessionUpdate": "config_option_update", "configOptions": config})
	case "session/list":
		result = map[string]any{"sessions": a.History.list("")} // agy ignores cwd
	}
	r, _ := json.Marshal(result)
	a.send(frame{ID: f.ID, Result: r})
	session := cmp.Or(opened, set.SessionID)
	for _, u := range after {
		a.live(session, u)
	}
}

// agyLoad is a session's history from any folder's, as agy finds a
// session by its id alone.
func (h *History) agyLoad(session string) ([]json.RawMessage, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, u := range h.sessions {
		if k.session == session {
			return append([]json.RawMessage(nil), u...), true
		}
	}
	return nil, false
}
