// Package antetest is a fake `ante serve --stdio` for tests, speaking Ante's
// protocol as 0.2.14 and 0.3.2 were seen to: ops in, events out, each
// event naming the op it answers. Sessions are kept in a Store, as Ante
// keeps them in its home (each saved one also as sessions/<id>/ with
// meta.json, events.jsonl and dialog.json), so a host started later can
// resume or fork them; a session found only in the home (one the bridge
// copied) is read from its files. Inputs are answered by script, keyed
// on their text:
//
//   - containing "write": a Write of x.txt that, in mode "strict", waits
//     for approval first (TurnPause before ToolStart), then a message, or
//     with "wait" in the text too, what that does;
//   - containing "ask": an AskUser call and its Question pause, then the
//     answer as a message;
//   - containing "look": first the message "Looking.", before what the
//     rest of the text asks for;
//   - containing "wait": nothing, until Interrupt or a Steer; with
//     "slowly" too, its first message "Slowly." has begun by then and ends
//     only after it; with "steps", step by step (steps);
//   - containing "mcp": first an ExtensionRefreshed that adds the skill
//     "late", as an MCP server coming online would;
//   - containing "subagent": an Agent call whose subagent's work comes as
//     ToolUpdate lines, with its event log saved under the session (not
//     when the text also has "unsaved"), then its report and a message;
//     with "wait" in the text too, it waits after its lines, and an
//     Interrupt cancels it; with "fail", its model fails;
//   - containing "fail" (and not "subagent"): the turn ends Failed, as an
//     expired sign-in ends it (kind "oauth", headline "Not signed in",
//     details "the token expired");
//   - containing "refuse": the input is refused, an Error answering it in
//     place of its turn;
//   - containing "pwd": "cwd: <the session's folder>", the folder a resume
//     takes from the session's meta.json, as Ante's does;
//   - anything else: "You said: <text>", as two deltas and the whole text.
//
// A session has the skill "review" (argument hint "<path>"); SlashCommand
// runs a skill as a turn without echoing an input, its text the skill's
// instructions ("<skill>\n<name>review</name>\n\nReview <args>\n</skill>"),
// and any other name as the input "/name args". Compact compacts, its
// summary "the summary", in an info block as Ante's; with the
// instructions "wait" it waits (Waiting) until an Interrupt first.
//
// A session's context limit is 1000 tokens, 1,048,576 on the model
// "big": ContextReport and each turn's UsageUpdate say so.
//
// An input that waits ("wait") says so on the Store's Waiting once it
// does, so a test stops or steers it when it runs, not after a sleep that
// may lose the race.
package antetest

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/afrase/nushi/internal/atomicfile"
)

// Store holds the saved sessions, by id, and writes their meta.json in Home.
type Store struct {
	Home string
	// Waiting, when set, gets the text of each input that waits for an
	// Interrupt or a Steer, once it waits. The fake blocks on it: the
	// test reads each, or gives the channel room.
	Waiting chan string
	// Ante04 has the hosts compact as Ante 0.4 does: no info block, a
	// summary's CompactEnd the last word, "nothing" to compact an Info
	// alone, and "fail" a CompactEnd without a summary, then an Error.
	Ante04 bool
	// Ops, when set, gets each line the hosts read, as read: the ops a
	// test pins the bytes of.
	Ops io.Writer
	// KeepsFolder has a resume run a session in the folder it was made in,
	// whatever its meta.json says: an Ante that kept the folder somewhere
	// else too, which a move can't change. A copy read from the home was
	// made where the session it names in "forked_from" was.
	KeepsFolder bool
	// ChecksFolder has a resume refuse a session whose folder isn't there,
	// as Ante 0.4.1's does ("session cwd does not exist"): off for the
	// tests whose sessions are in made-up folders.
	ChecksFolder bool
	// ForgetsLog has a resume of a session read from the home replay none
	// of its events: an Ante that didn't take a copy's log.
	ForgetsLog bool

	mu         sync.Mutex
	sessions   map[string]*saved
	n          int
	interrupts int
}

// Interrupts is how many Interrupt ops the hosts have read.
func (st *Store) Interrupts() int {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.interrupts
}

type saved struct {
	cwd, mode string
	model     string // "" is m1
	provider  string // "" is fake
	effort    string // "" is low
	skills    []string
	log       []string // the events a resume replays, as JSON
	inputs    []string // the inputs' ids, where a fork can cut (log index after)
	cuts      []int
}

// Host is one fake host on a connection.
type Host struct {
	store *Store
	w     io.Writer
	wmu   sync.Mutex

	mu      sync.Mutex
	id      string
	s       *saved
	turn    string
	paused  chan json.RawMessage // the answer to the running turn's pause
	steered chan string
	// reads, when a turn goes step by step, holds the next ops back until
	// its text streams.
	reads chan struct{}
	// compacting, closed by an Interrupt, holds a Compact that waits.
	compacting chan struct{}
	// gone is closed once Serve has returned: a turn that waits ends
	// with it, as a host's process does.
	gone chan struct{}
}

// Serve runs a host on r and w until r ends or Shutdown.
func (st *Store) Serve(r io.Reader, w io.Writer) {
	h := &Host{store: st, w: w, gone: make(chan struct{})}
	defer close(h.gone)
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<26)
	for sc.Scan() {
		if st.Ops != nil {
			st.mu.Lock()
			_, _ = st.Ops.Write(append(sc.Bytes(), '\n'))
			st.mu.Unlock()
		}
		var m struct {
			Op json.RawMessage `json:"op"`
			ID string          `json:"id"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil || !strings.HasPrefix(m.ID, "op_") || len(m.ID) != 29 {
			h.emit("", map[string]any{"Error": "Invalid OpMsg JSON"}, false)
			continue
		}
		if h.op(m.ID, m.Op) {
			return
		}
	}
}

func variant(raw json.RawMessage) (string, json.RawMessage) {
	var name string
	if json.Unmarshal(raw, &name) == nil {
		return name, nil
	}
	var m map[string]json.RawMessage
	_ = json.Unmarshal(raw, &m)
	for k, v := range m {
		return k, v
	}
	return "", nil
}

// limit is the session's context limit, by its model.
func (h *Host) limit() int64 {
	if h.s.model == "big" {
		return 1 << 20
	}
	return 1000
}

// emit logs and writes events in the same order. Save each event before
// the client can act on it: after TurnEnd it may start the next turn.
func (h *Host) emit(parent string, ev any, logged bool) {
	b, _ := json.Marshal(map[string]any{"timestamp": time.Now().UTC(), "id": "evt_x", "event": ev, "parent": parent})
	h.wmu.Lock()
	defer h.wmu.Unlock()
	if logged && h.s != nil {
		h.store.mu.Lock()
		h.s.log = append(h.s.log, string(b))
		h.store.mu.Unlock()
	}
	_, _ = h.w.Write(append(b, '\n'))
}

func (h *Host) info() map[string]any {
	model, effort := h.s.model, h.s.effort
	if model == "" {
		model, effort = "m1", "low"
	}
	m := map[string]any{"id": model}
	if effort != "" {
		m["effort"] = effort
	}
	return map[string]any{"session_id": h.id, "cwd": h.s.cwd, "permission_mode": h.s.mode,
		"model": m, "provider": map[string]any{"id": cmp.Or(h.s.provider, "fake")}, "skills": h.skills()}
}

// skills lists the session's skills, as SessionStart and
// ExtensionRefreshed do.
func (h *Host) skills() []any {
	h.store.mu.Lock()
	defer h.store.mu.Unlock()
	out := []any{map[string]any{"name": "review", "description": "Review code", "scope": "user", "argument_hint": "<path>"}}
	for _, n := range h.s.skills {
		out = append(out, map[string]any{"name": n, "description": nil, "scope": "project", "argument_hint": nil})
	}
	return out
}

func (h *Host) refreshed(parent string) {
	h.emit(parent, map[string]any{"ExtensionRefreshed": map[string]any{"session_id": h.id, "skills": h.skills(), "subagents": []any{}}}, false)
}

// input starts a turn for op id, which runs text.
func (h *Host) input(id, text string, echo bool) {
	if strings.Contains(text, "refuse") {
		h.emit(id, map[string]any{"Error": "input refused: the session is busy compacting"}, false)
		return
	}
	h.store.mu.Lock()
	h.s.inputs, h.s.cuts = append(h.s.inputs, id), append(h.s.cuts, len(h.s.log))
	h.store.mu.Unlock()
	h.mu.Lock()
	h.turn, h.paused, h.steered = id, make(chan json.RawMessage, 1), make(chan string, 8)
	if h.reads = nil; strings.Contains(text, "steps") && !strings.Contains(text, "quietly") {
		h.reads = make(chan struct{})
	}
	h.mu.Unlock()
	if echo {
		h.emit(id, map[string]any{"UserInput": text}, true)
	}
	if strings.Contains(text, "mcp") {
		h.store.mu.Lock()
		h.s.skills = append(h.s.skills, "late")
		h.store.mu.Unlock()
		h.refreshed(id)
	}
	go h.run(id, text)
}

func (h *Host) op(id string, raw json.RawMessage) (done bool) { //nolint:gocognit,gocyclo // one case per op the fake takes
	name, p := variant(raw)
	switch name {
	case "StartSession":
		var req struct{ Cwd string }
		_ = json.Unmarshal(p, &req)
		h.store.mu.Lock()
		if h.store.sessions == nil {
			h.store.sessions = map[string]*saved{}
		}
		h.store.n++
		h.id = fmt.Sprintf("ses_01M5PGWXGYZDBX24FTNTWH%04d", h.store.n)
		h.s = &saved{cwd: req.Cwd, mode: "strict"}
		h.store.sessions[h.id] = h.s
		h.store.mu.Unlock()
		h.store.save(h.id, h.s)
		h.emit(id, map[string]any{"SessionStart": h.info()}, false)
		h.refreshed(id)
	case "ResumeSession":
		h.resume(id, p)
	case "UserInput":
		var text string
		_ = json.Unmarshal(p, &text)
		h.input(id, text, true)
	case "SlashCommand":
		var req struct{ Name, Args string }
		_ = json.Unmarshal(p, &req)
		if req.Name == "review" {
			h.input(id, "<skill>\n<name>review</name>\n\nReview "+req.Args+"\n</skill>", false)
		} else {
			h.input(id, strings.TrimSpace("/"+req.Name+" "+req.Args), true)
		}
	case "Compact":
		h.compact(id, p)
	case "Steer":
		var text string
		_ = json.Unmarshal(p, &text)
		h.emit(id, map[string]any{"UserInput": text}, true)
		h.mu.Lock()
		if h.steered != nil {
			select {
			case h.steered <- text:
			default:
			}
		}
		h.mu.Unlock()
	case "ApprovalResponse", "QuestionResponse":
		h.mu.Lock()
		if h.paused != nil {
			h.paused <- p
		}
		reads := h.reads
		h.mu.Unlock()
		if reads != nil {
			select {
			case <-reads:
			case <-h.gone:
			}
		}
	case "Interrupt":
		h.store.mu.Lock()
		h.store.interrupts++
		h.store.mu.Unlock()
		h.mu.Lock()
		if h.compacting != nil {
			close(h.compacting)
			h.compacting = nil
		}
		if h.paused != nil {
			select {
			case h.paused <- nil:
			default:
			}
		}
		h.mu.Unlock()
	case "UpdateSession":
		var req struct {
			Mode     string `json:"permission_mode"`
			Provider string `json:"provider"`
			Model    *struct {
				ID     string `json:"id"`
				Effort string `json:"effort"`
			} `json:"model"`
		}
		_ = json.Unmarshal(p, &req)
		if req.Mode != "" {
			h.s.mode = req.Mode
		}
		if req.Provider != "" {
			h.s.provider = req.Provider
		}
		if m := req.Model; m != nil {
			h.s.model, h.s.effort = m.ID, m.Effort
			if m.Effort == "" && m.ID == "m1" { // the catalog's
				h.s.effort = "low"
			}
		}
		h.emit(id, map[string]any{"SessionUpdated": h.info()}, false)
	case "ContextReport":
		if h.s == nil { // a resume refused
			h.emit(id, map[string]any{"Error": "no session"}, false)
			return false
		}
		h.emit(id, map[string]any{"ContextReport": map[string]any{"system_prompt_tokens": 100, "messages_tokens": 50,
			"used_tokens": 150, "limit_tokens": h.limit(), "compact_buffer_tokens": 100}}, false)
	case "ForkSession":
		var req struct{ At string }
		_ = json.Unmarshal(p, &req)
		h.store.mu.Lock()
		cut := len(h.s.log)
		if req.At != "" {
			i := slices.Index(h.s.inputs, req.At)
			if i < 0 { // a steered input's id too
				h.store.mu.Unlock()
				h.emit(id, map[string]any{"Error": "Cannot fork session: input " + req.At + " is not a turn of this session"}, false)
				return false
			}
			cut = h.s.cuts[i]
		}
		h.store.n++
		fork := fmt.Sprintf("ses_01M5PGWXGYZDBX24FTNTWH%04d", h.store.n)
		f := &saved{cwd: h.s.cwd, mode: h.s.mode, log: append([]string(nil), h.s.log[:cut]...)}
		for i, c := range h.s.cuts {
			if c < cut {
				f.inputs, f.cuts = append(f.inputs, h.s.inputs[i]), append(f.cuts, c)
			}
		}
		h.store.sessions[fork] = f
		h.store.mu.Unlock()
		h.store.save(fork, f)
		h.emit(id, map[string]any{"SessionForked": map[string]any{"forked_from": h.id, "session_id": fork}}, false)
	case "Shutdown":
		h.emit(id, "Goodbye", false)
		return true
	default:
		h.emit(id, map[string]any{"Error": "Invalid OpMsg JSON: unknown variant `" + name + "`"}, false)
	}
	return false
}

// resume resumes a saved session for op id, as Ante does: in the folder
// its meta.json names, its saved events replayed.
func (h *Host) resume(id string, p json.RawMessage) {
	var req struct {
		ID string `json:"session_id"`
	}
	_ = json.Unmarshal(p, &req)
	h.store.mu.Lock()
	s := h.store.sessions[req.ID]
	h.store.mu.Unlock()
	if s == nil {
		s = h.store.load(req.ID)
	}
	h.store.mu.Lock()
	log := append([]string(nil), s.logOrNil()...)
	h.store.mu.Unlock()
	if s == nil {
		h.emit(id, map[string]any{"Error": "no session " + req.ID}, false)
		return
	}
	dir, ok := h.store.dir(req.ID)
	if _, err := os.Stat(dir); ok && err != nil && h.store.ChecksFolder {
		h.emit(id, map[string]any{"Error": "Failed to resume session: session cwd does not exist: " + dir}, false)
		return
	}
	if ok && !h.store.KeepsFolder { // as Ante: the folder meta.json names, not the host's
		h.store.mu.Lock()
		if s.cwd != dir { // only a moved fork's, which no other host has open
			s.cwd = dir
		}
		h.store.mu.Unlock()
	}
	h.id, h.s = req.ID, s
	h.emit(id, map[string]any{"SessionStart": h.info()}, false)
	h.refreshed(id)
	h.wmu.Lock()
	for _, l := range log {
		_, _ = h.w.Write([]byte(l + "\n"))
	}
	h.wmu.Unlock()
}

// compact compacts the session, its summary "the summary"; with the
// instructions "wait" it waits for an Interrupt first.
func (h *Host) compact(id string, p json.RawMessage) {
	var req struct{ Instructions string }
	_ = json.Unmarshal(p, &req)
	if h.store.Ante04 {
		switch req.Instructions {
		case "nothing":
			h.emit(id, map[string]any{"Info": map[string]any{"headline": "Context is already within budget; nothing to compact.", "details": []string{}}}, true)
		case "fail":
			h.emit(id, "CompactStart", true)
			h.emit(id, map[string]any{"CompactEnd": map[string]any{"summary": nil}}, true)
			h.emit(id, map[string]any{"Error": map[string]any{"headline": "Compaction failed: failed to fold dialog", "details": []string{}}}, true)
		default:
			h.emit(id, "CompactStart", true)
			h.emit(id, map[string]any{"CompactEnd": map[string]any{"summary": "the summary"}}, true)
		}
		return
	}
	block := "compact-" + id
	h.emit(id, map[string]any{"InfoBlockStart": map[string]any{"id": block, "header": "Compacting conversation history", "loading": true}}, true)
	h.emit(id, "CompactStart", true)
	end := func() {
		h.emit(id, map[string]any{"CompactEnd": map[string]any{"summary": "the summary"}}, true)
		h.emit(id, map[string]any{"InfoBlockAppend": map[string]any{"id": block, "detail": "Compaction complete"}}, true)
	}
	if req.Instructions != "wait" {
		end()
		return
	}
	stop := make(chan struct{})
	h.mu.Lock()
	h.compacting = stop
	h.mu.Unlock()
	go func() { // ops are read on meanwhile
		if h.store.Waiting != nil {
			h.store.Waiting <- "/compact wait"
		}
		<-stop
		end()
	}()
}

func (s *saved) logOrNil() []string {
	if s == nil {
		return nil
	}
	return s.log
}

// run plays an input's turn.
func (h *Host) run(turn, text string) {
	h.emit(turn, map[string]any{"TurnStart": map[string]any{"turn_id": turn}}, true)
	status := any("Completed")
	if strings.Contains(text, "look") {
		h.emit(turn, map[string]any{"AgentMessage": "Looking."}, true)
	}
	switch {
	case strings.Contains(text, "subagent"):
		status = h.subagent(turn, text)
	case strings.Contains(text, "fail"):
		status = map[string]any{"Failed": map[string]any{"kind": "oauth", "headline": "Not signed in", "details": []string{"the token expired"}}}
	case strings.Contains(text, "write"):
		call := map[string]any{"id": "call_w", "name": "Write", "args": map[string]any{"file_path": "x.txt", "content": "hi\n"}}
		decision := "Accept"
		if h.s.mode == "strict" {
			h.emit(turn, map[string]any{"TurnPause": map[string]any{"turn_id": turn, "reason": map[string]any{
				"Approval": map[string]any{"tools": []any{call}, "message": "approve"}}}}, true)
			var a struct {
				Responses []struct{ Decision string }
			}
			_ = json.Unmarshal(<-h.paused, &a)
			decision = "Deny"
			if len(a.Responses) == 1 {
				decision = a.Responses[0].Decision
			}
			h.emit(turn, map[string]any{"TurnResume": map[string]any{"turn_id": turn}}, true)
		}
		if decision == "Deny" {
			h.emit(turn, map[string]any{"ToolEnd": map[string]any{"tool_use_id": "call_w", "tool_name": "Write", "status": "Denied",
				"result_json": "Tool call denied by user and was not executed."}}, true)
		} else {
			h.emit(turn, map[string]any{"ToolStart": call}, true)
			h.emit(turn, map[string]any{"ToolEnd": map[string]any{"tool_use_id": "call_w", "tool_name": "Write", "status": "Completed",
				"result_json": map[string]any{"lines_written": 1}}}, true)
		}
		if !strings.Contains(text, "wait") {
			h.emit(turn, map[string]any{"AgentMessage": "Decision: " + decision}, true)
		} else if status = h.wait(turn, text); status == nil {
			return
		}
	case strings.Contains(text, "ask"):
		qs := []any{map[string]any{"header": "Color", "question": "Which color?", "multi_select": false,
			"options": []any{map[string]any{"label": "Red", "description": "warm"}, map[string]any{"label": "Blue", "description": "cool"}}}}
		h.emit(turn, map[string]any{"ToolStart": map[string]any{"id": "call_q", "name": "AskUser", "args": map[string]any{"questions": qs}}}, true)
		h.emit(turn, map[string]any{"TurnPause": map[string]any{"turn_id": turn, "reason": map[string]any{
			"Question": map[string]any{"tool_use_id": "call_q", "questions": qs}}}}, true)
		reply := <-h.paused
		h.emit(turn, map[string]any{"ToolEnd": map[string]any{"tool_use_id": "call_q", "tool_name": "AskUser", "status": "Completed",
			"result_json": map[string]any{"message": "answered"}}}, true)
		h.emit(turn, map[string]any{"AgentMessage": "Reply: " + string(reply)}, true)
	case strings.Contains(text, "wait"):
		if status = h.wait(turn, text); status == nil {
			return
		}
	case strings.Contains(text, "pwd"):
		h.emit(turn, map[string]any{"AgentMessage": "cwd: " + h.s.cwd}, true)
	default:
		h.emit(turn, map[string]any{"MessageDelta": "You said: "}, true)
		h.emit(turn, map[string]any{"MessageDelta": text}, true)
		h.emit(turn, map[string]any{"AgentMessage": "You said: " + text}, true)
	}
	h.emit(turn, map[string]any{"UsageUpdate": map[string]any{"usage": map[string]any{"input_tokens": 10, "output_tokens": 2},
		"context": map[string]any{"used_tokens": 12, "limit_tokens": h.limit()}}}, true)
	h.store.save(h.id, h.s)
	h.emit(turn, map[string]any{"TurnEnd": map[string]any{"turn_id": turn, "status": status, "steps": 1}}, true)
}

// steps is wait for a turn a test takes step by step, each read from
// Waiting: "text" before its message "Slowly." begins, "reads" before the
// host reads the ops that came after the answer to its call, and "steered"
// for each message then steered in. Its message ends with the turn: at an
// Interrupt, or, answering them, at the second steered one. With
// "quietly" in its input it has no message, says "quiet" in place of the
// steps to one, and ends at an Interrupt alone.
func (h *Host) steps(turn, text string) any {
	quietly := strings.Contains(text, "quietly")
	step := func(what string) bool {
		select {
		case h.store.Waiting <- what:
			return true
		case <-h.gone:
			return false
		}
	}
	if quietly {
		if !step("quiet") {
			return nil
		}
	} else {
		if !step("text") {
			return nil
		}
		h.emit(turn, map[string]any{"MessageDelta": "Slow"}, false)
		if !step("reads") {
			return nil
		}
		h.mu.Lock()
		close(h.reads)
		h.mu.Unlock()
	}
	var taken []string
	for quietly || len(taken) < 2 {
		select {
		case <-h.gone:
			return nil
		case <-h.paused:
			if !quietly {
				h.emit(turn, map[string]any{"AgentMessage": "Slow"}, true)
			}
			return map[string]any{"Interrupted": map[string]any{"reason": "turn cancelled"}}
		case s := <-h.steered:
			taken = append(taken, s)
			if !step("steered") {
				return nil
			}
		}
	}
	h.emit(turn, map[string]any{"MessageDelta": "ly."}, false)
	h.emit(turn, map[string]any{"AgentMessage": "Slowly."}, true)
	h.emit(turn, map[string]any{"AgentMessage": "Steered: " + strings.Join(taken, ", ")}, true)
	return "Completed"
}

// wait has turn wait for an Interrupt or a Steer, and gives the status it
// then ends with; nil when the host has gone.
func (h *Host) wait(turn, text string) any {
	if strings.Contains(text, "steps") {
		return h.steps(turn, text)
	}
	slowly := strings.Contains(text, "slowly")
	if slowly {
		h.emit(turn, map[string]any{"MessageDelta": "Slow"}, false)
	}
	if h.store.Waiting != nil {
		select {
		case h.store.Waiting <- text:
		case <-h.gone:
			return nil
		}
	}
	select {
	case <-h.gone:
		return nil
	case <-h.paused:
		return map[string]any{"Interrupted": map[string]any{"reason": "turn cancelled"}}
	case s := <-h.steered:
		if slowly {
			h.emit(turn, map[string]any{"MessageDelta": "ly."}, false)
			h.emit(turn, map[string]any{"AgentMessage": "Slowly."}, true)
		}
		h.emit(turn, map[string]any{"AgentMessage": "Steered: " + s}, true)
	case <-time.After(10 * time.Second):
	}
	return "Completed"
}

// save writes a session's files whole, as Ante does (a new file renamed
// over each, docs/facts/ante.md): the bridge's list reads meta.json at any
// moment and skips what it can't parse. events.jsonl holds the events a
// resume replays, dialog.json stands in for Ante's conversation. A turn
// saves before its TurnEnd, so nothing writes behind a test that has seen
// the turn end.
func (st *Store) save(id string, s *saved) {
	if st.Home == "" {
		return
	}
	st.mu.Lock()
	cwd, log := s.cwd, strings.Join(s.log, "\n")
	st.mu.Unlock()
	if log != "" {
		log += "\n"
	}
	dir := filepath.Join(st.Home, "sessions", id)
	_ = os.MkdirAll(dir, 0o700)
	_ = atomicfile.Replace(filepath.Join(dir, "events.jsonl"), []byte(log), 0o600)
	_ = atomicfile.Replace(filepath.Join(dir, "dialog.json"), []byte(`{"messages":[]}`), 0o600)
	b, _ := json.Marshal(map[string]any{"id": id, "dir": cwd, "first_user_message": "hi", "last_active_time": time.Now().UTC()})
	_ = atomicfile.Replace(filepath.Join(dir, "meta.json"), b, 0o600)
}

// load reads a session the Store doesn't hold from its files in the home,
// as Ante resumes any saved one: its meta.json must name it, and its
// dialog.json be there. nil when it can't.
func (st *Store) load(id string) *saved {
	if st.Home == "" {
		return nil
	}
	dir := filepath.Join(st.Home, "sessions", id)
	raw, err := os.ReadFile(filepath.Join(dir, "meta.json")) //nolint:gosec // the test's own home
	var m struct {
		ID, Dir string
		From    string `json:"forked_from"`
	}
	if err != nil || json.Unmarshal(raw, &m) != nil || m.ID != id {
		return nil
	}
	if _, err := os.Stat(filepath.Join(dir, "dialog.json")); err != nil {
		return nil
	}
	events, err := os.ReadFile(filepath.Join(dir, "events.jsonl")) //nolint:gosec // the test's own home
	if err != nil {
		return nil
	}
	s := &saved{cwd: m.Dir, mode: "strict"}
	for l := range strings.Lines(string(events)) {
		if l = strings.TrimSpace(l); l != "" && !st.ForgetsLog {
			s.log = append(s.log, l)
		}
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if from := st.sessions[m.From]; from != nil && st.KeepsFolder {
		s.cwd = from.cwd
	}
	if st.sessions == nil {
		st.sessions = map[string]*saved{}
	}
	st.sessions[id] = s
	return s
}

// dir is the folder a saved session's meta.json names, which a resume
// runs it in, as Ante's does whatever folder its host is in (the bridge
// rewrites it to move a fork, docs/facts/ante.md): false when there is
// no home or no such file.
func (st *Store) dir(id string) (string, bool) {
	if st.Home == "" {
		return "", false
	}
	raw, err := os.ReadFile(filepath.Join(st.Home, "sessions", id, "meta.json")) //nolint:gosec // the test's own home
	var m struct{ Dir string }
	if err != nil || json.Unmarshal(raw, &m) != nil || m.Dir == "" {
		return "", false
	}
	return m.Dir, true
}

// Saved says whether a session is still in the home folder.
func (st *Store) Saved(id string) bool {
	_, err := os.Stat(filepath.Join(st.Home, "sessions", id))
	return err == nil
}
