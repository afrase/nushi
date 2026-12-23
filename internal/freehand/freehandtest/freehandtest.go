// Package freehandtest is a fake `freehand acp` (Freehand 0.1.5) for
// tests, that keeps its sessions on disk as Freehand does: a folder each
// under Home/sessions, with config.json (workdir, where its commands
// run), session.json, transcript.json, messages.json, a journal its
// session/load replays, and each command's output in log/outputs, named
// in the journal by its absolute path (docs/facts/freehand.md's
// Storage). As Freehand, its session/load refuses a cwd other than the
// session's workdir. A prompt holding "pwd" runs a bash call that prints
// the session's workdir and answers "cwd: <workdir>"; any other answers
// "You said: <text>". A prompt holding "flaky" first streams the start of
// a reply and Freehand's retry line, as when its model request is tried
// again, then more of the reply and the line again, before the answer; as Freehand's, its journal keeps only
// the answer. It imports nothing of Nushi's bridge, so the bridge's own
// tests use it too.
package freehandtest

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	acp "github.com/afrase/acp-go/unstable"
)

// Store is the fake's $FREEHAND_HOME, shared by every fake started on it.
type Store struct {
	Home string
	// FailLoad, when set, is every session/load's answer once its checks
	// have passed.
	FailLoad error
	// OnLoad, when set, is called with each session/load's session id once
	// its checks have passed, before the replay.
	OnLoad func(sid string)

	mu sync.Mutex
	n  int
}

// New is a store in home.
func New(home string) *Store { return &Store{Home: home} }

// Sessions is the store's sessions folder.
func (s *Store) Sessions() string { return filepath.Join(s.Home, "sessions") }

// Connect starts a fake `freehand acp` on the store for client, and
// returns the connection to it; the fake ends with that connection.
func (s *Store) Connect(client acp.Client) *acp.AgentConn {
	toR, toW := io.Pipe()
	fromR, fromW := io.Pipe()
	a := &agent{s: s}
	fc := acp.NewClientConn(toR, fromW, func(c *acp.ClientConn) acp.Agent { a.client = c; return a })
	conn := acp.NewAgentConn(fromR, toW, func(*acp.AgentConn) acp.Client { return client })
	go func() {
		<-conn.Done()
		_, _, _ = fc.Close(), fromW.Close(), toR.Close()
	}()
	return conn
}

// retryLine is the chunk freehand 0.1.5's `freehand acp` sends where it
// tries its model request again (its events retry and
// transport_fallback).
const retryLine = "\n\n[Retrying the model request; partial output may repeat.]\n\n"

type agent struct {
	acp.UnimplementedAgent
	s      *Store
	client *acp.ClientConn
}

func (a *agent) Initialize(context.Context, *acp.InitializeRequest) (*acp.InitializeResponse, error) {
	return &acp.InitializeResponse{
		ProtocolVersion:   1,
		AgentInfo:         &acp.Implementation{Name: "freehand", Version: "0.1.5"},
		AgentCapabilities: &acp.AgentCapabilities{LoadSession: true, PromptCapabilities: &acp.PromptCapabilities{Image: true, EmbeddedContext: true}},
	}, nil
}

func invalid(message string) error {
	return &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: message}
}

// resolved is a cwd as Freehand takes it: absolute, a folder, resolved.
func resolved(cwd string) (string, error) {
	if fi, err := os.Stat(cwd); !filepath.IsAbs(cwd) || err != nil || !fi.IsDir() {
		return "", invalid("cwd must be an existing absolute directory.")
	}
	return filepath.EvalSymlinks(cwd)
}

func (a *agent) NewSession(_ context.Context, req *acp.NewSessionRequest) (*acp.NewSessionResponse, error) {
	cwd, err := resolved(req.Cwd)
	if err != nil {
		return nil, err
	}
	a.s.mu.Lock()
	a.s.n++
	sid := fmt.Sprintf("%s-%06x", time.Now().Format("20060102-150405"), a.s.n)
	a.s.mu.Unlock()
	dir := filepath.Join(a.s.Sessions(), sid)
	for _, d := range []string{filepath.Join(dir, "log", "outputs"), filepath.Join(dir, ".state")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	files := []struct {
		name string
		v    any
	}{
		{"prompt.md", "You are Freehand.\n"},
		{"config.json", config{Provider: "openai-chat", Model: "meadow-1", Effort: "medium", Workdir: cwd, ContextWindow: 8000}},
		{"session.json", info{ID: sid, Cwd: cwd, Project: cwd, Created: time.Now().Format("2006-01-02T15:04:05-0700"), Interactive: true}},
		{"transcript.json", transcript{Items: []item{}}},
		{"messages.json", []message{}},
	}
	for _, f := range files {
		if err := write(filepath.Join(dir, f.name), f.v); err != nil {
			return nil, err
		}
	}
	return &acp.NewSessionResponse{SessionID: acp.SessionID(sid)}, nil
}

// The fake's files, with the keys of Freehand's it needs.
type (
	config struct {
		Provider            string `json:"provider"`
		Model               string `json:"model"`
		Effort              string `json:"reasoning_effort"`
		Workdir             string `json:"workdir"`
		ProjectInstructions bool   `json:"project_instructions"`
		ContextWindow       int    `json:"context_window"`
	}
	info struct {
		ID          string `json:"id"`
		Cwd         string `json:"cwd"`
		Project     string `json:"project"`
		Created     string `json:"created"`
		Interactive bool   `json:"interactive"`
	}
	transcript struct {
		Items []item `json:"items"`
	}
	item struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	message struct {
		Text string `json:"text"`
		Time int64  `json:"time"`
	}
	meta struct {
		Turn          int     `json:"turn"`
		Status        string  `json:"status"`
		FinishSummary string  `json:"finish_summary"`
		ContextTokens int     `json:"last_context_tokens"` // 100 a turn
		InputTokens   int     `json:"input_tokens"`
		CostUSD       float64 `json:"cost_usd"` // 0.25 a turn
		CostKnown     bool    `json:"cost_known"`
	}
)

func write(path string, v any) error {
	if s, ok := v.(string); ok {
		return os.WriteFile(path, []byte(s), 0o600)
	}
	raw, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}

var sessionID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// workdir is session sid's folder and its config.json's workdir, as
// Freehand's session/load finds them.
func (a *agent) workdir(sid string) (dir, workdir string, err error) {
	if !sessionID.MatchString(sid) {
		return "", "", invalid("Invalid sessionId.")
	}
	dir = filepath.Join(a.s.Sessions(), sid)
	raw, err := os.ReadFile(filepath.Join(dir, "config.json")) //nolint:gosec // the fake's own file, in a test's folder
	if fi, lerr := os.Lstat(dir); lerr != nil || fi.Mode()&os.ModeSymlink != 0 || err != nil {
		return "", "", invalid("Session not found.")
	}
	var cfg struct {
		Workdir string `json:"workdir"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return "", "", err
	}
	return dir, cfg.Workdir, nil
}

func (a *agent) LoadSession(ctx context.Context, req *acp.LoadSessionRequest) (*acp.LoadSessionResponse, error) {
	cwd, err := resolved(req.Cwd)
	if err != nil {
		return nil, err
	}
	dir, workdir, err := a.workdir(string(req.SessionID))
	if err != nil {
		return nil, err
	}
	if w, err := filepath.EvalSymlinks(workdir); err != nil || w != cwd {
		return nil, invalid("cwd does not match the saved session directory.")
	}
	if a.s.FailLoad != nil {
		return nil, a.s.FailLoad
	}
	if a.s.OnLoad != nil {
		a.s.OnLoad(string(req.SessionID))
	}
	return &acp.LoadSessionResponse{}, a.replay(ctx, req.SessionID, dir)
}

// entry is a line of the fake's journal: Freehand's kinds for what a
// replay shows, its tool_result naming the command's output file.
type entry struct {
	Kind    string            `json:"kind"`
	Text    string            `json:"text,omitempty"`
	Tool    string            `json:"tool,omitempty"`
	Args    map[string]string `json:"args,omitempty"`
	Call    string            `json:"call,omitempty"`
	Output  string            `json:"output,omitempty"`
	Turn    int               `json:"turn"`
	Elapsed float64           `json:"duration_s,omitempty"`
}

// replay sends the session's journal, as Freehand's session/load does: a
// command's output read from its file (none, when it's gone).
func (a *agent) replay(ctx context.Context, sid acp.SessionID, dir string) error {
	f, err := os.Open(filepath.Join(dir, "log", "journal.jsonl")) //nolint:gosec // the fake's own file, in a test's folder
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // read only
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e entry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		switch e.Kind {
		case "user":
			a.say(ctx, sid, "user_message_chunk", e.Text)
		case "assistant":
			a.say(ctx, sid, "agent_message_chunk", e.Text)
		case "tool_call":
			a.call(ctx, sid, e.Call, e.Args["command"])
		case "tool_result":
			out, _ := os.ReadFile(e.Output)
			_, shown, _ := strings.Cut(string(out), "\n") // without its "$ command" line
			a.result(ctx, sid, e.Call, shown)
		}
	}
	return sc.Err()
}

func (a *agent) say(ctx context.Context, sid acp.SessionID, kind, text string) {
	chunk := &acp.ContentChunk{Content: acp.ContentBlock{Type: "text", Text: &acp.TextContent{Text: text}}}
	u := acp.SessionUpdate{SessionUpdate: kind}
	if kind == "user_message_chunk" {
		u.UserMessageChunk = chunk
	} else {
		u.AgentMessageChunk = chunk
	}
	_ = a.client.SessionUpdate(ctx, &acp.SessionNotification{SessionID: sid, Update: u})
}

func (a *agent) call(ctx context.Context, sid acp.SessionID, id, command string) {
	_ = a.client.SessionUpdate(ctx, &acp.SessionNotification{SessionID: sid, Update: acp.SessionUpdate{
		SessionUpdate: "tool_call",
		ToolCall:      &acp.ToolCall{ToolCallID: acp.ToolCallID(id), Title: command, Kind: acp.ToolKindExecute, Status: acp.ToolCallStatusInProgress},
	}})
}

func (a *agent) result(ctx context.Context, sid acp.SessionID, id, output string) {
	_ = a.client.SessionUpdate(ctx, &acp.SessionNotification{SessionID: sid, Update: acp.SessionUpdate{
		SessionUpdate: "tool_call_update",
		ToolCallUpdate: &acp.ToolCallUpdate{ToolCallID: acp.ToolCallID(id), Status: acp.ToolCallStatusCompleted, Content: []acp.ToolCallContent{{
			Type: "content", Content: &acp.Content{Content: acp.ContentBlock{Type: "text", Text: &acp.TextContent{Text: output}}},
		}}},
	}})
}

func (a *agent) Prompt(ctx context.Context, req *acp.PromptRequest) (*acp.PromptResponse, error) {
	dir, workdir, err := a.workdir(string(req.SessionID))
	if err != nil {
		return nil, err
	}
	var text strings.Builder
	for _, b := range req.Prompt {
		if b.Text != nil {
			text.WriteString(b.Text.Text)
		}
	}
	journal, err := os.OpenFile(filepath.Join(dir, "log", "journal.jsonl"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600) //nolint:gosec // the fake's own file, in a test's folder
	if err != nil {
		return nil, err
	}
	defer journal.Close() //nolint:errcheck // written per line
	turn := a.turn(dir)
	log := func(e entry) {
		e.Turn = turn
		raw, _ := json.Marshal(e)
		_, _ = journal.Write(append(raw, '\n'))
	}
	log(entry{Kind: "user", Text: text.String()})
	answer := "You said: " + text.String()
	if strings.Contains(text.String(), "pwd") {
		call := fmt.Sprintf("c%d", turn)
		out := filepath.Join(dir, "log", "outputs", fmt.Sprintf("t%03d_c1.txt", turn))
		if err := os.WriteFile(out, []byte("$ pwd\n"+workdir+"\n"), 0o600); err != nil {
			return nil, err
		}
		a.call(ctx, req.SessionID, call, "pwd")
		log(entry{Kind: "tool_call", Tool: "bash", Call: call, Args: map[string]string{"command": "pwd"}})
		log(entry{Kind: "tool_result", Tool: "bash", Call: call, Output: out})
		a.result(ctx, req.SessionID, call, workdir+"\n")
		answer = "cwd: " + workdir
	}
	if strings.Contains(text.String(), "flaky") {
		for _, t := range []string{"You sa", retryLine, "You said", retryLine} {
			a.say(ctx, req.SessionID, "agent_message_chunk", t)
		}
	}
	a.say(ctx, req.SessionID, "agent_message_chunk", answer)
	log(entry{Kind: "assistant", Text: answer})
	return &acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, a.saveTurn(dir, turn, text.String(), answer)
}

// turn is the number of the session's next turn, from .state/meta.json.
func (a *agent) turn(dir string) int {
	return noted(dir).Turn + 1
}

// noted is the session's .state/meta.json.
func noted(dir string) meta {
	var m meta
	raw, _ := os.ReadFile(filepath.Join(dir, ".state", "meta.json")) //nolint:gosec // the fake's own file, in a test's folder
	_ = json.Unmarshal(raw, &m)
	return m
}

// saveTurn adds the turn to the transcript and the message records, and
// notes it in .state/meta.json.
func (a *agent) saveTurn(dir string, turn int, said, answer string) error {
	var t transcript
	raw, _ := os.ReadFile(filepath.Join(dir, "transcript.json")) //nolint:gosec // the fake's own file, in a test's folder
	_ = json.Unmarshal(raw, &t)
	t.Items = append(t.Items, item{Role: "user", Content: said}, item{Role: "assistant", Content: answer})
	var messages []message
	raw, _ = os.ReadFile(filepath.Join(dir, "messages.json")) //nolint:gosec // the fake's own file, in a test's folder
	_ = json.Unmarshal(raw, &messages)
	messages = append(messages, message{Text: said, Time: time.Now().Unix()})
	was := noted(dir)
	return errors.Join(
		write(filepath.Join(dir, "transcript.json"), t),
		write(filepath.Join(dir, "messages.json"), messages),
		write(filepath.Join(dir, ".state", "meta.json"), meta{Turn: turn, Status: "idle", FinishSummary: "Answered.", ContextTokens: 100 * turn,
			InputTokens: was.InputTokens + 100*turn, CostUSD: was.CostUSD + 0.25, CostKnown: true}),
	)
}

func (a *agent) Cancel(context.Context, *acp.CancelNotification) error { return nil }
