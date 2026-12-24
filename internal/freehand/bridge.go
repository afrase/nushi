package freehand

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/model"
)

const (
	modelsCacheTTL  = 30 * time.Second
	modelsWaitLimit = 5 * time.Second
)

// Config is what the bridge needs to proxy `freehand acp` and serve
// model/effort config options.
type Config struct {
	Home       string
	StartChild func(acp.Client) (Child, error)
	ListModels func(context.Context) ([]modelEntry, error)
	// AskWindow says a model's context window from Freehand's own tables,
	// 0 when it knows none (askWindow); nil: it isn't asked.
	AskWindow func(ctx context.Context, model string) (int, error)
	// Compact has Freehand compact the idle session in folder, its summary
	// told what to keep ("": nothing more): runCompactScript.
	Compact func(ctx context.Context, folder, keep string) (compacted, error)
	Problem error
	// ErrOut takes the bridge's own lines (its process's stderr); nil:
	// they go nowhere.
	ErrOut io.Writer
}

type openSession struct {
	mu  sync.Mutex
	cwd string
	// mcp is the MCP servers the client gave the session on session/new or
	// session/load, given again on the bridge's own reload: Freehand drops a
	// client's servers a load leaves out (docs/facts/freehand.md).
	mcp            []acp.MCPServer
	nativeConfig   bool
	busy           bool
	configuring    bool
	suppressReplay bool
	// stopCompact ends the /compact under way, nil without one; under the
	// bridge's orderMu.
	stopCompact context.CancelFunc
	// tell is held while the session's usage is read and sent (tellUsage),
	// and guards told, the last one sent, and estimate, the context's tokens
	// after a /compact, which stand while Freehand's file still says
	// wasUsed: until the model's next call.
	tell              sync.Mutex
	told              sessionUsage
	wasUsed, estimate uint64
}

// bridge is Nushi's ACP wrapper for Freehand (`nushid freehand-acp`):
// it proxies ACP v1 to `freehand acp` and adds what that lacks: `model`
// and `reasoning_effort` config options, how full the context is and what
// the session has cost (usage.go).
type bridge struct {
	acp.UnimplementedAgent
	cfg    Config
	client *acp.ClientConn
	ctx    context.Context //nolint:containedctx // ends with the client's connection
	warn   *agentproc.Log  // the bridge's own lines, to Config.ErrOut, the last one why it ends

	childMu sync.Mutex
	child   *child

	modelsMu      sync.Mutex
	models        []modelEntry
	modelsAt      time.Time
	modelsDone    chan struct{} // closed when an in-flight fetch ends
	modelsWarned  bool
	modelsFetched bool
	modelsStopped bool           // serving has ended: no fetch starts
	modelsFetches sync.WaitGroup // the fetch goroutine, to its end (notifyOptions included)

	windowsMu sync.Mutex
	windows   map[string]int // what Config.AskWindow said, by model (window)

	// orderMu is held while a prompt or a Stop goes on to Freehand, so
	// they reach it in the order the client sent them: acp-go runs a
	// prompt's handler on a goroutine of its own and a Stop's as it reads
	// it, so a Stop sent right behind a prompt would otherwise go first,
	// find nothing to stop, and the turn would run on. stopSeq is where
	// each session's last Stop came among the client's messages
	// (acp.SequenceFromContext), under orderMu: a prompt from before it
	// that hasn't gone yet is answered cancelled instead.
	orderMu sync.Mutex
	stopSeq map[string]uint64

	mu       sync.Mutex
	sessions map[string]*openSession
	closed   bool
	loading  int // Nushi's session/loads, and forks on a bridge of no other session, under way or answered with why Freehand quit (watch)
}

// Serve runs the bridge on r and w until the client disconnects or the
// child `freehand acp` exits. Nothing it started writes to cfg.ErrOut
// once it has returned: a models fetch under way is cancelled and waited
// for (stopModels), and the client's connection ends only once its
// handlers have (acp-go's conn).
func Serve(r io.Reader, w io.Writer, cfg Config) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	warn := agentproc.NewLog(cfg.ErrOut, Command)
	defer warn.Close()
	b := &bridge{cfg: cfg, ctx: ctx, warn: warn, sessions: map[string]*openSession{}, stopSeq: map[string]uint64{}}
	conn := acp.NewClientConn(
		r, w,
		func(c *acp.ClientConn) acp.Agent {
			b.client = c
			return b
		},
		acp.WithWriteLimit(model.MaxAgentMessage),
		acp.WithReadLimit(agentproc.MaxRead),
	)
	<-conn.Done()
	cancel()
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	b.stopModels()
	b.closeChild()
}

func (b *bridge) Initialize(ctx context.Context, req *acp.InitializeRequest) (*acp.InitializeResponse, error) {
	child, err := b.childConn()
	if err != nil {
		return nil, err
	}
	b.warmModels()
	resp, err := child.Initialize(ctx, req)
	if err != nil {
		return nil, err
	}
	// The bridge forks a session it can load (ForkSession).
	if caps := resp.AgentCapabilities; caps != nil && caps.LoadSession {
		if caps.SessionCapabilities == nil {
			caps.SessionCapabilities = &acp.SessionCapabilities{}
		}
		caps.SessionCapabilities.Fork = &acp.SessionForkCapabilities{}
	}
	return resp, nil
}

func (b *bridge) NewSession(ctx context.Context, req *acp.NewSessionRequest) (*acp.NewSessionResponse, error) {
	child, err := b.childConn()
	if err != nil {
		return nil, err
	}
	resp, err := child.NewSession(ctx, req)
	if err != nil {
		return nil, err
	}
	sid := string(resp.SessionID)
	native := len(resp.ConfigOptions) > 0
	if !native {
		resp.ConfigOptions = b.buildOptions(ctx, sid)
	}
	b.mu.Lock()
	b.sessions[sid] = &openSession{cwd: req.Cwd, mcp: req.MCPServers, nativeConfig: native}
	b.mu.Unlock()
	acp.AfterResponse(ctx, func() { b.tellCommands(sid) }) // the client learns the id from the answer
	return resp, nil
}

// LoadSession loads a session in `freehand acp`. Freehand quitting under
// it, the answer says why (quitLoading), and the bridge stays up for it
// to be read: the load counts as under way for good (watch).
func (b *bridge) LoadSession(ctx context.Context, req *acp.LoadSessionRequest) (*acp.LoadSessionResponse, error) {
	child, err := b.childConn()
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	b.loading++
	b.mu.Unlock()
	resp, err := child.LoadSession(ctx, req)
	if b.quit(child, err) {
		why := b.quitLoading("")
		b.warn.Warnf("%s", why)
		return nil, &acp.Error{Code: acp.ErrorCodeInternalError, Message: why + "."}
	}
	b.mu.Lock()
	b.loading--
	b.mu.Unlock()
	if err != nil {
		return nil, err
	}
	sid := string(req.SessionID)
	native := len(resp.ConfigOptions) > 0
	if !native {
		resp.ConfigOptions = b.buildOptions(ctx, sid)
	}
	b.mu.Lock()
	b.sessions[sid] = &openSession{cwd: req.Cwd, mcp: req.MCPServers, nativeConfig: native}
	b.mu.Unlock()
	b.tellCommands(sid)
	b.tellUsage(sid, nil) // as the session stands: a terminal may have added turns
	return resp, nil
}

func (b *bridge) Prompt(ctx context.Context, req *acp.PromptRequest) (*acp.PromptResponse, error) {
	// Said before the answer, however the turn ends, with what the session
	// had cost before it: where the meter starts for one it hasn't counted.
	sid := string(req.SessionID)
	_, spent, _ := b.readUsage(sid)
	defer b.tellUsage(sid, spent)
	before := b.readMeta(sid)
	child, err := b.childConn()
	if err != nil {
		return nil, err
	}
	s := b.getSession(sid)
	if s != nil {
		s.mu.Lock()
		if s.configuring {
			s.mu.Unlock()
			return nil, &acp.Error{Code: -32000, Message: "Cannot start a prompt while updating session configuration."}
		}
		s.busy = true
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			s.busy = false
			s.mu.Unlock()
		}()
	}
	seq, _ := acp.SequenceFromContext(ctx)
	b.orderMu.Lock()
	if seq < b.stopSeq[sid] { // a Stop came after it, and went first
		b.orderMu.Unlock()
		return &acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
	}
	if keep, ok := asksCompact(req.Prompt); ok && s != nil {
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		s.stopCompact = stop
		b.orderMu.Unlock()
		defer func() {
			b.orderMu.Lock()
			s.stopCompact = nil
			b.orderMu.Unlock()
		}()
		return b.compact(ctx, s, sid, keep), nil
	}
	wait, err := child.StartPrompt(ctx, req) // returns once written: a Stop after it goes after it
	b.orderMu.Unlock()
	if err != nil {
		return nil, err
	}
	resp, err := wait(ctx)
	return resp, b.whyFailed(sid, before, err)
}

func (b *bridge) Cancel(ctx context.Context, n *acp.CancelNotification) error {
	child, err := b.childConn()
	if err != nil {
		return err
	}
	seq, _ := acp.SequenceFromContext(ctx)
	b.orderMu.Lock()
	defer b.orderMu.Unlock()
	b.stopSeq[string(n.SessionID)] = max(b.stopSeq[string(n.SessionID)], seq)
	if s := b.getSession(string(n.SessionID)); s != nil && s.stopCompact != nil { // Freehand itself runs nothing
		s.stopCompact()
		return nil
	}
	return child.Cancel(ctx, n)
}

func (b *bridge) SetSessionConfigOption(ctx context.Context, req *acp.SetSessionConfigOptionRequest) (*acp.SetSessionConfigOptionResponse, error) {
	child, err := b.childConn()
	if err != nil {
		return nil, err
	}
	sid := string(req.SessionID)
	s := b.getSession(sid)
	if s == nil {
		return nil, &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: "Unknown sessionId; create or load the session first."}
	}
	if s.nativeConfig {
		return child.SetSessionConfigOption(ctx, req)
	}
	if req.ValueID == nil {
		return nil, &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: "value must be a string."}
	}
	key := string(req.ConfigID)
	value := strings.TrimSpace(string(req.ValueID.Value))
	if value == "" || (key != "model" && key != "reasoning_effort") {
		return nil, &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: fmt.Sprintf("unsupported config option %q", key)}
	}
	if err := validateSessionID(sid); err != nil {
		return nil, &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: "Invalid sessionId."}
	}

	s.mu.Lock()
	switch {
	case s.configuring: // the reload of an earlier pick is still under way
		s.mu.Unlock()
		return nil, &acp.Error{Code: -32000, Message: "A model or effort change is already being applied; try again once it's done."}
	case s.busy:
		s.mu.Unlock()
		return nil, &acp.Error{Code: -32000, Message: "Cannot change model or effort while a prompt is running."}
	}
	s.configuring = true
	cwd, servers := s.cwd, s.mcp
	s.mu.Unlock()
	if servers == nil {
		servers = []acp.MCPServer{} // ACP requires the list
	}
	defer func() {
		s.mu.Lock()
		s.configuring = false
		s.mu.Unlock()
	}()

	file, prev, next, err := b.prepareSessionConfig(sid, key, value)
	if err != nil {
		return nil, err
	}
	defer file.close()
	if err := file.write(next); err != nil {
		return nil, fmt.Errorf("write session config: %w", err)
	}

	s.mu.Lock()
	s.suppressReplay = true
	s.mu.Unlock()
	_, loadErr := child.LoadSession(ctx, &acp.LoadSessionRequest{
		SessionID:  req.SessionID,
		Cwd:        cwd,
		MCPServers: servers,
	})
	s.mu.Lock()
	s.suppressReplay = false
	s.mu.Unlock()
	if loadErr != nil {
		_ = file.write(prev)
		if b.quit(child, loadErr) { // the bridge ends (watch), and its last line is the chat's why
			why := b.quitLoading(", so the " + changeWord(key) + " change wasn't applied")
			b.warn.Last(why)
			return nil, &acp.Error{Code: acp.ErrorCodeInternalError, Message: why + "."}
		}
		return nil, loadErr
	}
	b.tellUsage(sid, nil) // another model, another window
	return &acp.SetSessionConfigOptionResponse{ConfigOptions: b.buildOptions(ctx, sid)}, nil
}

func (b *bridge) getSession(sid string) *openSession {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sessions[sid]
}

func (b *bridge) warmModels() {
	if b.cfg.ListModels == nil {
		return
	}
	b.modelsMu.Lock()
	if b.modelsStopped || b.modelsDone != nil || (b.modelsFetched && time.Since(b.modelsAt) < modelsCacheTTL) {
		b.modelsMu.Unlock()
		return
	}
	done := make(chan struct{})
	b.modelsDone = done
	b.modelsFetches.Add(1) // under modelsMu, so never after stopModels's Wait has begun
	b.modelsMu.Unlock()

	go func() {
		defer b.modelsFetches.Done()
		defer close(done)
		models, err := b.cfg.ListModels(b.ctx)
		b.modelsMu.Lock()
		b.modelsDone = nil
		b.modelsAt = time.Now()
		b.modelsFetched = true
		if err != nil {
			if !b.modelsWarned && b.ctx.Err() == nil { // cancelled, the bridge is ending: nothing to say
				b.modelsWarned = true
				b.warn.Warnf("could not list models: %v", err)
			}
			b.modelsMu.Unlock()
			return
		}
		changed := !slices.Equal(b.models, models)
		b.models = models
		b.modelsWarned = false
		b.modelsMu.Unlock()
		if changed {
			b.notifyOptions()
		}
	}()
}

// stopModels keeps fetches from starting and waits for the one under
// way to end, which is soon: Serve has cancelled b.ctx, which ListModels
// is given (`freehand models` is killed with its group).
func (b *bridge) stopModels() {
	b.modelsMu.Lock()
	b.modelsStopped = true
	b.modelsMu.Unlock()
	b.modelsFetches.Wait()
}

func (b *bridge) discoveredModels(ctx context.Context) []modelEntry {
	b.warmModels()
	b.modelsMu.Lock()
	done := b.modelsDone
	cached := b.models
	b.modelsMu.Unlock()
	if len(cached) == 0 && done != nil {
		waitCtx, cancel := context.WithTimeout(ctx, modelsWaitLimit)
		defer cancel()
		select {
		case <-done:
		case <-waitCtx.Done():
		}
		b.modelsMu.Lock()
		cached = b.models
		b.modelsMu.Unlock()
	}
	return cached
}

func (b *bridge) notifyOptions() {
	b.mu.Lock()
	if b.closed || b.client == nil {
		b.mu.Unlock()
		return
	}
	var sids []string
	for sid, s := range b.sessions {
		if !s.nativeConfig {
			sids = append(sids, sid)
		}
	}
	b.mu.Unlock()
	for _, sid := range sids {
		if opts := b.buildOptions(b.ctx, sid); len(opts) > 0 {
			_ = b.client.SessionUpdate(b.ctx, &acp.SessionNotification{
				SessionID: acp.SessionID(sid),
				Update: acp.SessionUpdate{
					SessionUpdate:      "config_option_update",
					ConfigOptionUpdate: &acp.ConfigOptionUpdate{ConfigOptions: opts},
				},
			})
		}
	}
}
