package acptest

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"time"
)

// agy's turns, as antigravity.go's comment says.

// antigravityScript plays the prompts agy has its own script for, and
// returns the turn's stop reason, "" for the plain agent's script. The
// answer's usage is added by antigravityAnswer's caller (promptAnswer).
func (a *Agent) antigravityScript(session, text string) string {
	if !a.Antigravity {
		return ""
	}
	first := len(a.History.Prompts(session)) == 1 // agy titles a session at its first turn, in whichever process
	switch {
	case strings.Contains(text, "slow"):
		a.say(session, "Starting")
		if a.agyUntilCancel(session) {
			a.agy().bare(session) // a cancel mid-stream answers with no usage
			return "cancelled"
		}
	case strings.Contains(text, "sleep"):
		if a.agySleep(session) {
			return "cancelled"
		}
	case strings.Contains(text, "daemon"):
		// A daemon command ends the turn at once, its call left in_progress
		// for ever: no update ever ends it.
		input := map[string]any{"CommandLine": "./serve", "IsDaemon": true}
		call := agyToolCall(a.agyID(), "run_command", "execute", "./serve", input, "")
		call["sessionUpdate"], call["status"] = "tool_call", "in_progress"
		a.live(session, call)
		a.mu.Lock()
		cwd := a.cwds[session]
		a.mu.Unlock()
		a.History.add(cwd, session, call)
		a.say(session, "Serving.")
	case strings.Contains(text, "permission"):
		a.agyPermission(session) // a denial ends the turn at once, as an answer does
	case strings.Contains(text, "question"):
		a.agyQuestion(session)
	case strings.Contains(text, "edit"):
		a.agyEdit(session)
	case strings.Contains(text, "read"):
		a.mu.Lock()
		path := filepath.Join(a.cwds[session], "notes.txt")
		a.mu.Unlock()
		rel, _ := filepath.Rel(agyDir, path)
		out := "Showing lines 1-1 of 1\n1: alpha line one"
		a.agyCall(session, "read_file", "read", "File "+rel, map[string]any{"AbsolutePath": path}, path, "completed", out, out)
		a.say(session, "Read it.")
	case strings.Contains(text, "count"):
		out := "out-line\r\n       3\r\n"
		a.agyCall(session, "run_command", "execute", "wc -l < notes.txt", map[string]any{"CommandLine": "wc -l < notes.txt"}, "",
			"completed", "Command exited with code 0.\n\nCommand output:\n"+out, map[string]any{"output": out, "exit_code": 0})
		a.say(session, "Counted.")
	case strings.Contains(text, "steps"):
		a.agyCall(session, "update_steps", "other", "Run update_steps", map[string]any{"steps": []map[string]any{
			{"title": "Read the notes", "status": "done"}, {"title": "Edit the notes", "status": "in_progress"}}}, "", "completed", "", nil)
		a.say(session, "Steps set.")
	default:
		a.say(session, "You said: "+text)
	}
	a.update(session, map[string]any{"sessionUpdate": "usage_update", "used": agyUsed, "size": 1048576})
	if first {
		line, _, _ := strings.Cut(text, "\n")
		a.update(session, map[string]any{"sessionUpdate": "session_info_update", "title": line})
	}
	return "end_turn"
}

// agyCall plays a call that doesn't ask, as agy sends it: in_progress,
// then its end state, which is all its history keeps.
func (a *Agent) agyCall(session, name, kind, title string, input map[string]any, path, status, text string, raw any) {
	id := a.agyID()
	call := agyToolCall(id, name, kind, title, input, path)
	call["sessionUpdate"], call["status"] = "tool_call", "in_progress"
	a.live(session, call)
	a.agyEnd(session, call, status, text, raw)
}

// agyEnd ends a call: the update live, and the history's one tool_call.
func (a *Agent) agyEnd(session string, call map[string]any, status, text string, raw any) {
	call["status"] = status
	if text != "" {
		call["content"] = []map[string]any{{"type": "content", "content": map[string]any{"type": "text", "text": text}}}
	}
	if raw != nil {
		call["rawOutput"] = raw
	}
	call["sessionUpdate"] = "tool_call_update"
	a.live(session, call)
	call["sessionUpdate"] = "tool_call"
	a.mu.Lock()
	cwd := a.cwds[session]
	a.mu.Unlock()
	a.History.add(cwd, session, call)
}

// agyToolCall is a call as agy repeats it in each update.
func agyToolCall(id, name, kind, title string, input map[string]any, path string) map[string]any {
	call := map[string]any{"toolCallId": id, "name": name, "args": input, "kind": kind, "title": title, "rawInput": input}
	if path != "" {
		call["locations"] = []map[string]any{{"path": path}}
	}
	return call
}

func (a *Agent) agyID() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls++
	return fmt.Sprintf("0000000%d-agy0-4000-8000-000000000000", a.calls)
}

// agyAsk asks the client for call, as agy does: in_progress, pending,
// then the request (its toolCall the call, pending), whose answer is
// returned.
func (a *Agent) agyAsk(session string, call map[string]any, method string, params map[string]any) json.RawMessage {
	call["sessionUpdate"], call["status"] = "tool_call", "in_progress"
	a.live(session, call)
	call["sessionUpdate"], call["status"] = "tool_call_update", "pending"
	a.live(session, call)
	asked := maps.Clone(call)
	asked["sessionUpdate"] = "tool_call"
	params["sessionId"] = session
	if method == "session/request_permission" {
		params["toolCall"] = asked
	}
	res := a.request(method, params)
	call["sessionUpdate"], call["status"] = "tool_call_update", "in_progress"
	a.live(session, call)
	return res
}

// agyPermission plays run_command asking first. A deny, or a cancelled
// answer, fails the call and ends the turn at once.
func (a *Agent) agyPermission(session string) {
	input := map[string]any{"CommandLine": "touch made.txt"}
	call := agyToolCall(a.agyID(), "run_command", "execute", "touch made.txt", input, "")
	res := a.agyAsk(session, call, "session/request_permission", map[string]any{"options": []map[string]any{
		{"optionId": "allow", "name": "Allow", "kind": "allow_once"}, {"optionId": "deny", "name": "Deny", "kind": "reject_once"}}})
	var r struct {
		Outcome struct{ Outcome, OptionID string } `json:"outcome"`
	}
	_ = json.Unmarshal(res, &r)
	if r.Outcome.Outcome != "selected" || r.Outcome.OptionID != "allow" {
		a.agyEnd(session, call, "failed", agyDenied, agyDenied)
		return
	}
	a.agyEnd(session, call, "completed", "Command exited with code 0.\n\nNo output from the command.", map[string]any{"output": "", "exit_code": 0})
	a.say(session, "Permission: "+r.Outcome.OptionID)
}

// agyEdit plays edit_file asking first, its title and the request's
// relative to the folder agy runs in (agyDir), its preview the hunk; an
// allowed edit ends with the whole file's diff, as agy's does. Nothing is
// written.
func (a *Agent) agyEdit(session string) {
	a.mu.Lock()
	path := filepath.Join(a.cwds[session], "notes.txt")
	a.mu.Unlock()
	rel, _ := filepath.Rel(agyDir, path)
	input := map[string]any{"Path": path, "Target": "alpha", "Replacement": "ALPHA"}
	call := agyToolCall(a.agyID(), "edit_file", "edit", "File "+rel, input, path)
	call["content"] = []map[string]any{{"type": "diff", "path": path, "oldText": "alpha", "newText": "ALPHA"}}
	res := a.agyAsk(session, call, "session/request_permission", map[string]any{"options": []map[string]any{
		{"optionId": "allow", "name": "Allow", "kind": "allow_once"}, {"optionId": "deny", "name": "Deny", "kind": "reject_once"}}})
	if !strings.Contains(string(res), `"allow"`) {
		a.agyEnd(session, call, "failed", "user denied permission", "user denied permission")
		return
	}
	call["content"] = []map[string]any{{"type": "diff", "path": path, "oldText": "alpha\n", "newText": "ALPHA\n"}}
	a.agyEnd(session, call, "completed", "", map[string]any{})
	a.say(session, "Edited it.")
}

// agyQuestion plays ask_question with two questions, and says what agy's
// model got: each pick's title with the "Other" text after it, or "User
// Skipped" for a declined or cancelled form.
func (a *Agent) agyQuestion(session string) {
	call := agyToolCall(a.agyID(), "ask_question", "other", "Run ask_question", map[string]any{}, "")
	colours := []map[string]any{{"const": "1", "title": "(Recommended) Red"}, {"const": "2", "title": "Blue"}}
	sizes := []map[string]any{{"const": "1", "title": "Small"}, {"const": "2", "title": "Large"}}
	res := a.agyAsk(session, call, "elicitation/create", map[string]any{"toolCallId": call["toolCallId"], "mode": "form", "message": "The agent has 2 questions.",
		"requestedSchema": map[string]any{"type": "object", "properties": map[string]any{
			"q1":       map[string]any{"type": "string", "title": "Which colour?", "oneOf": colours},
			"q1_other": map[string]any{"type": "string", "title": "Other", "description": "Optional free-form answer to: Which colour?"},
			"q2":       map[string]any{"type": "array", "title": "Which sizes?", "items": map[string]any{"anyOf": sizes}},
			"q2_other": map[string]any{"type": "string", "title": "Other", "description": "Optional free-form answer to: Which sizes?"},
		}}})
	var r struct {
		Action  string         `json:"action"`
		Content map[string]any `json:"content"`
	}
	_ = json.Unmarshal(res, &r)
	answer := func(n string, choices []map[string]any) string {
		if r.Action != "accept" {
			return "User Skipped"
		}
		var picked []string
		titleOf := func(v any) {
			for _, c := range choices {
				if c["const"] == v {
					picked = append(picked, c["title"].(string))
				}
			}
		}
		switch v := r.Content["q"+n].(type) {
		case string:
			titleOf(v)
		case []any:
			for _, x := range v {
				titleOf(x)
			}
		}
		if other, _ := r.Content["q"+n+"_other"].(string); other != "" {
			picked = append(picked, other)
		}
		return strings.Join(picked, ", ")
	}
	a.agyEnd(session, call, "completed", "", nil)
	a.say(session, "A1: "+answer("1", colours)+"\nA2: "+answer("2", sizes))
}

// agyUsed is what each turn's last model call used, in the fake.
const agyUsed = 1250

// agyDenied is agy's text for a command the user denied, as 1.5.25 sent
// it: its call's output and the model's.
const agyDenied = "permission check failed for command \"touch made.txt\": user denied permission to run command:\n" +
	"touch made.txt\nDo not attempt to circumvent this denial by running the command another way, or by asking for it in a different form. " +
	"Proceed without performing this action."

// agyUntilCancel waits for the session's turn to be cancelled (10 s at
// most), and says whether it was.
func (a *Agent) agyUntilCancel(session string) bool {
	for range 1000 {
		if a.cancelled(session) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// agySleep plays a command that runs until the turn is cancelled, as agy
// 1.5.25 ended one: the call failed with its words, its exit -1, before
// the prompt's answer (seen four times out of four), which has its usage.
// It says whether the turn was cancelled.
func (a *Agent) agySleep(session string) bool {
	input := map[string]any{"CommandLine": "sleep 120"}
	call := agyToolCall(a.agyID(), "run_command", "execute", "sleep 120", input, "")
	call["sessionUpdate"], call["status"] = "tool_call", "in_progress"
	a.live(session, call)
	if !a.agyUntilCancel(session) {
		a.agyEnd(session, call, "completed", "Command exited with code 0.\n\nNo output from the command.", map[string]any{"output": "", "exit_code": 0})
		return false
	}
	a.agyEnd(session, call, "failed", "Command was terminated by signal or canceled.\n\nNo output from the command.", map[string]any{"output": "", "exit_code": -1})
	return true
}
