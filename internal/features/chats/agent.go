package chats

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// Agent is a connection to a running agent (an *agentproc.Agent).
type Agent interface { //nolint:interfacebloat // the ACP calls a chat makes of its agent, which each Kind fills
	Initialize(context.Context, *acp.InitializeRequest) (*acp.InitializeResponse, error)
	NewSession(context.Context, *acp.NewSessionRequest) (*acp.NewSessionResponse, error)
	LoadSession(context.Context, *acp.LoadSessionRequest) (*acp.LoadSessionResponse, error)
	ResumeSession(context.Context, *acp.ResumeSessionRequest) (*acp.ResumeSessionResponse, error)
	// StartPrompt returns once the prompt is written; wait returns its result.
	StartPrompt(context.Context, *acp.PromptRequest) (wait func(context.Context) (*acp.PromptResponse, error), err error)
	SetSessionConfigOption(context.Context, *acp.SetSessionConfigOptionRequest) (*acp.SetSessionConfigOptionResponse, error)
	SetSessionMode(context.Context, *acp.SetSessionModeRequest) (*acp.SetSessionModeResponse, error)
	ListSessions(context.Context, *acp.ListSessionsRequest) (*acp.ListSessionsResponse, error)
	Cancel(context.Context, *acp.CancelNotification) error
	CanSteer() bool
	Steer(context.Context, acp.SessionID, []acp.ContentBlock) (bool, error)
	CanFork() bool
	ForkSession(context.Context, *acp.ForkSessionRequest) (*acp.ForkSessionResponse, error)
	CloseSession(context.Context, *acp.CloseSessionRequest) (*acp.CloseSessionResponse, error)
	DeleteSession(context.Context, *acp.DeleteSessionRequest) (*acp.DeleteSessionResponse, error)
	Close() error // kills it
	// Stop ends it gently: it gets up to grace to end its sessions, then
	// is killed.
	Stop(grace time.Duration) error
	Done() <-chan struct{} // closed when the agent's process ends
	Pid() int              // its process, the root of the processes it runs; 0 when unknown
	// Why says how its process ended and the line of its stderr that says
	// why ("exit 1: Error: …"), masked; "" when nothing is known. It may
	// wait a moment for the end.
	Why() string
	// Call sends a request for one of the agent's extensions.
	Call(ctx context.Context, method string, params, result any) error
}

// cancelTurn sends session/cancel, waiting at most grace (Timing.StopGrace)
// for the agent to read it.
//
//nolint:contextcheck // a cancel goes out on its own, as its turn ran: a stop outlives the request that asked for it
func cancelTurn(agent Agent, n *acp.CancelNotification, grace time.Duration) error {
	ctx, done := context.WithTimeout(context.Background(), grace)
	defer done()
	return agent.Cancel(ctx, n)
}

// Launch starts an agent; what it sends goes to client, and what happens
// to it to log.
type Launch func(client acp.Client, log *slog.Logger) (Agent, error)

// opened is an agent with a session open.
type opened struct {
	agent  Agent
	sid    string
	config []model.ConfigOption
	images bool                        // the agent takes images in prompts
	load   bool                        // and reopens sessions
	forkAt func(messageID string) Meta // and forks sessions at a message
}

// openHow is how openSession opens an existing session.
type openHow int

const (
	// byLoad replays it (session/load).
	byLoad openHow = iota
	// byFork opens a new one that starts with a copy of it (session/fork).
	byFork
	// byResume opens it without a replay (session/resume): a session the
	// harness moved, whose transcript the chat shows already.
	byResume
)

// openSession launches an agent and opens a session in folder: a new one,
// or, given its id, an existing one as how says: replayed through
// session/load, resumed without a replay through session/resume, or forked,
// a new one that starts with a copy of it (session/fork): all of it, or up
// to and with the agent's message at names (Forker). The agent stops if that
// fails.
func (c *chat) openSession(ctx context.Context, sid, folder string, how openHow, at forkCut) (opened, error) {
	c.mu.Lock()
	clear(c.children) // the last agent's: a replay announces them again
	clear(c.tasks)    // and its word on background commands, which a replay tells again (ADR 0130)
	c.opening, c.agentBegan = true, time.Now()
	c.ownTold, c.promptTold = false, false // the agent before's word: the new one's can come before its session is open
	c.mu.Unlock()
	if err := c.svc.scratchBack(folder); err != nil { // an archived chat's, removed while empty
		c.notOpeningLocked()
		return opened{}, err
	}
	// The agent's lines name the sessions it opens (see internal/agentproc).
	agent, init, err := initialize(ctx, c.kind, c, c.logger("", folder))
	if err != nil {
		c.notOpeningLocked()
		return opened{}, c.kind.explain(err)
	}
	o := opened{agent: agent, sid: sid}
	if c.kind.forker != nil && agent.CanFork() {
		o.forkAt = c.kind.forker.ForkAt(init)
	}
	if caps := init.AgentCapabilities; caps != nil {
		o.load = caps.LoadSession
		o.images = caps.PromptCapabilities != nil && caps.PromptCapabilities.Image
	}
	c.kind.noLoad.Store(!o.load)
	switch {
	case sid == "":
		o.sid, o.config, err = c.newSession(ctx, agent, folder)
	case how == byFork && !agent.CanFork():
		err = errors.New("the agent can't fork sessions")
	case how == byFork && at.id != "" && o.forkAt == nil:
		err = errors.New("the agent can't fork at a message")
	case how == byFork:
		var meta Meta
		if at.id != "" {
			meta = at.meta(o.forkAt)
		}
		o.sid, o.config, err = c.forkSession(ctx, agent, sid, folder, meta)
	case how == byResume && !resumes(init):
		err = errors.New("the agent can't resume sessions")
	case how == byResume:
		var resp *acp.ResumeSessionResponse
		if resp, err = agent.ResumeSession(ctx, &acp.ResumeSessionRequest{SessionID: acp.SessionID(sid), Cwd: folder, MCPServers: c.mcpServers(), Meta: c.sessionMeta(nil)}); err == nil {
			o.config = c.configFrom(resp.ConfigOptions, resp.Modes)
		}
	case init.AgentCapabilities == nil || !init.AgentCapabilities.LoadSession:
		err = errors.New("the agent can't reopen sessions")
	default:
		var resp *acp.LoadSessionResponse
		if resp, err = agent.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: acp.SessionID(sid), Cwd: folder, MCPServers: c.mcpServers(), Meta: c.sessionMeta(nil)}); err == nil {
			o.config = c.configFrom(resp.ConfigOptions, resp.Modes)
		}
	}
	if err != nil {
		err = withWhy(agent, err)
		_ = agent.Close() // its start failed; that error is the one to return
		c.notOpeningLocked()
		return opened{}, c.kind.explain(c.kind.signInError(init, err))
	}
	return o, nil
}

// resumes says the agent advertised session/resume when it was initialized.
func resumes(init *acp.InitializeResponse) bool {
	caps := init.AgentCapabilities
	return caps != nil && caps.SessionCapabilities != nil && caps.SessionCapabilities.Resume != nil
}

// notOpeningLocked gives up on the session being opened, and what it sent.
func (c *chat) notOpeningLocked() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.opening, c.early, c.earlyListed = false, nil, nil
}

// newSession has agent start a session in folder.
func (c *chat) newSession(ctx context.Context, agent Agent, folder string) (string, []model.ConfigOption, error) {
	return c.newSessionWith(ctx, agent, folder, c.mcpServers())
}

// newSessionWith is newSession with servers its MCP servers.
func (c *chat) newSessionWith(ctx context.Context, agent Agent, folder string, servers []acp.MCPServer) (string, []model.ConfigOption, error) {
	req := &acp.NewSessionRequest{Cwd: folder, MCPServers: servers, Meta: c.sessionMeta(nil)}
	var resp *acp.NewSessionResponse
	var err error
	if starter, ok := agent.(ModelStarter); ok {
		resp, err = starter.NewSessionWithModel(ctx, req, c.initialModel)
	} else {
		resp, err = agent.NewSession(ctx, req)
	}
	if err != nil {
		return "", nil, err
	}
	return string(resp.SessionID), c.configFrom(resp.ConfigOptions, resp.Modes), nil
}

// forkSession has agent fork session sid with folder as the fork's cwd:
// a copy of the whole conversation, or as meta asks (see Forker).
// It goes on when ctx ends (the app went): a fork the agent made would be
// a copy of the conversation nobody knows of.
func (c *chat) forkSession(ctx context.Context, agent Agent, sid, folder string, meta Meta) (string, []model.ConfigOption, error) {
	return c.forkSessionWith(ctx, agent, sid, folder, meta, c.mcpServers())
}

// forkSessionWith is forkSession with servers the fork's MCP servers.
func (c *chat) forkSessionWith(ctx context.Context, agent Agent, sid, folder string, meta Meta, servers []acp.MCPServer) (string, []model.ConfigOption, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	resp, err := agent.ForkSession(ctx, &acp.ForkSessionRequest{SessionID: acp.SessionID(sid), Cwd: folder, Meta: c.sessionMeta(meta), MCPServers: servers})
	if nothingToFork(err) {
		return c.newSessionWith(ctx, agent, folder, servers)
	}
	if err != nil {
		return "", nil, err
	}
	return string(resp.SessionID), c.configFrom(resp.ConfigOptions, resp.Modes), nil
}

// nothingToFork says an agent refused a fork because the conversation is
// empty, its only prompt taken back (claude-acp-go's NothingToFork): a new
// session is what the copy would be.
func nothingToFork(err error) bool {
	e, ok := errors.AsType[*acp.Error](err)
	var d struct {
		Kind string `json:"errorKind"`
	}
	return ok && json.Unmarshal(e.Data, &d) == nil && d.Kind == "nothing_to_fork"
}

// sessionMeta is a session request's _meta: the harness's (SessionMeta,
// and UltracodeMeta merged in when the chat has Ultracode on), with also's
// keys.
func (c *chat) sessionMeta(also Meta) Meta {
	meta := c.kind.SessionMeta
	if c.ultracode.Load() {
		meta = model.Merged(meta, c.kind.UltracodeMeta)
	}
	if meta == nil {
		return also
	}
	meta = maps.Clone(meta)
	maps.Copy(meta, also)
	return meta
}

// Tools are the MCP servers of Nushi's own tools a chat's sessions get
// (internal/tools): its id, its agent, its issue, and which of its
// sessions they are for; a side or a hidden session's key is its own.
type Tools func(chat, agent string, issue *model.ChatIssue, session Session) []acp.MCPServer

// Session is which of a chat's sessions its tools are for.
type Session uint8

const (
	// OwnSession is the chat's own: the one the user sees and writes in.
	OwnSession Session = iota
	// SideSession is a side or focus session of the chat's.
	SideSession
	// HiddenSession is one of Nushi's own that nobody sees: a hidden turn
	// (the assistant's dream) or a commit message's fork.
	HiddenSession
)

// mcpServers are the MCP servers of Nushi's own tools for the chat, if
// any; the agent's own come from its config. A harness that doesn't read
// its tool calls (ToolReader) gets none: which call is Nushi's is its to
// say, and an ask for one nobody knew wouldn't name the file it opens or
// the command it starts (ADR 0068). One that calls them from code of its
// own (MCPInCode) needs none: that call is a plain command. Nor does one in
// the daemon's process, whose calls come with their server and tool.
func (c *chat) mcpServers() []acp.MCPServer { return c.mcpServersFor(OwnSession) }

// sideMCPServers are mcpServers for a side or focus session of the chat:
// its calls are the chat's, under a key of their own (tools.Grant.Side).
func (c *chat) sideMCPServers() []acp.MCPServer { return c.mcpServersFor(SideSession) }

// hiddenMCPServers are mcpServers for a session of Nushi's own that
// nobody sees: its calls are the chat's, under a key of their own
// (tools.Grant.Hidden) that no tool acting beyond the chat comes with.
func (c *chat) hiddenMCPServers() []acp.MCPServer { return c.mcpServersFor(HiddenSession) }

func (c *chat) mcpServersFor(session Session) []acp.MCPServer {
	if c.kind.tools == nil || !c.kind.ClientMCP || c.kind.toolReader == nil && !c.kind.MCPInCode && !c.kind.inProcess() {
		return nil
	}
	return c.kind.tools(c.id, c.kind.Name, c.issue, session)
}

// initialize launches k and initializes the connection, with what its
// harness asks of the client's capabilities; the agent stops if that fails.
func initialize(ctx context.Context, k *kind, h acp.Client, log *slog.Logger) (Agent, *acp.InitializeResponse, error) {
	agent, err := k.launch(h, log)
	if err != nil {
		log.Warn("agent not started", "err", err)
		if k.inProcess() {
			return nil, nil, err // whole as it is: nothing was started
		}
		return nil, nil, fmt.Errorf("start agent: %w", err)
	}
	init, err := agent.Initialize(ctx, InitializeRequest(k.HarnessInfo))
	if err != nil {
		err = withWhy(agent, err)
		_ = agent.Close() // as above
		return nil, nil, err
	}
	return agent, init, nil
}

// QuitError is a start that failed because the agent quit first: Why is
// how it ended and the line of its stderr that says why (Agent.Why).
type QuitError struct {
	Why string
	Err error // the call's, acp.ErrClosed
}

func (e *QuitError) Error() string { return e.Err.Error() + " (" + e.Why + ")" }

func (e *QuitError) Unwrap() error { return e.Err }

// withWhy is err, a call of a start that failed, with why the agent quit
// when it did (the connection ended: acp.ErrClosed). Not when Nushi ended
// it on a timeout or a refusal: its stderr then would mislead.
func withWhy(agent Agent, err error) error {
	if !errors.Is(err, acp.ErrClosed) {
		return err
	}
	if why := agent.Why(); why != "" {
		return &QuitError{Why: why, Err: err}
	}
	return err
}

// InitializeRequest is what Nushi first sends an agent of info's: forms
// it can answer, info's _meta, subagent sessions when info has them, and
// Nushi's name. claude-record sends the same.
func InitializeRequest(info model.HarnessInfo) *acp.InitializeRequest {
	caps := &acp.ClientCapabilities{
		Elicitation: &acp.ElicitationCapabilities{Form: &acp.ElicitationFormCapabilities{}},
		Meta:        info.InitMeta,
	}
	if info.SubagentSessions {
		caps.Subagents = &acp.SubagentCapabilities{}
	}
	return &acp.InitializeRequest{
		ProtocolVersion:    acp.LatestProtocolVersion,
		ClientCapabilities: caps,
		ClientInfo:         &acp.Implementation{Name: "nushi", Title: "Nushi"},
	}
}

// useLocked makes an opened session the chat's, on a new agent, whose
// record it has by now: what came ahead of the session's id goes in first.
// What the agent sends from then on is live, not a replay (kept). The
// record keeps what the agent takes (tookLocked); it says whether that
// changed, for a caller whose chat is stored already to store it.
func (s *Service) useLocked(c *chat, o opened) (tookChanged bool) {
	c.agent, c.canFork, c.steer, c.canImage, c.sid, c.config = o.agent, o.agent.CanFork(), o.agent.CanSteer(), o.images, o.sid, o.config
	c.forkAt, c.held, c.outlived, c.reopenFailed = o.forkAt, false, false, false
	if took := c.tookLocked(); c.record.Took == nil || *c.record.Took != *took {
		c.record.Took, tookChanged = took, true
	}
	c.endOwnTurnLocked(model.NotEnded, "")                  // the old agent's, which orphanLocked ended
	c.canLoad, c.asleep, c.reapplying = o.load, false, true // until reapply
	c.mcpChanged = false                                    // the new agent has the MCP servers as they are now
	c.unsendLocked(c.failure)                               // it runs: why it couldn't is stale
	c.emitLocked(model.Event{ChatID: c.id, Config: c.configShownLocked()})
	go s.watch(c, o.agent)
	early, listed := c.early, c.earlyListed[o.sid]
	c.opening, c.early, c.earlyListed = false, nil, nil
	for _, n := range early {
		if string(n.SessionID) == o.sid {
			c.updateLocked(n, nil)
		}
	}
	c.offerCompactLocked(listed)
	return tookChanged
}

// watch notices the agent's process ending on its own: the chat lets go of
// it and says so, its side chats end, and the next message (or opening the
// chat) reopens the session through session/load. An agent Nushi stopped or
// replaced is no longer the chat's by then.
func (s *Service) watch(c *chat, agent Agent) {
	<-agent.Done()
	why := agent.Why() // not under the lock: it can wait for the stderr's end
	c.mu.Lock()
	if c.retiring == agent {
		// Don't hold a closed agent (including a built-in one's sessions
		// and command output) for the whole time the chat sleeps.
		c.retiring = nil
	}
	if c.agent != agent {
		c.mu.Unlock()
		return
	}
	c.agent, c.outlived = nil, true
	c.logLocked().Error("the chat's agent quit unexpectedly", "pid", agent.Pid())
	c.dropPromptsLocked()
	c.orphanLocked(false)
	quit := "The agent quit unexpectedly."
	if why != "" {
		quit = "The agent quit unexpectedly (" + why + ")."
	}
	if !s.ending() { // Close killed it
		c.noticeLocked(model.NoticeError, quit+" Your next message reopens the chat.")
	}
	c.statusChangedLocked()
	c.mu.Unlock()
	s.discard(c, s.dropSides(c))
}

// orphanLocked fails what can't finish once the agent that ran it is gone:
// tool calls still pending or running (also as a replay brings them back,
// when the agent died before their results), subagents running in the
// background, which are "stopped" when Nushi stopped the agent, and
// prompts and questions no agent waits on, "cancelled".
func (c *chat) orphanLocked(stopped bool) {
	c.pokeWorkflowsLocked()  // they went with the agent
	c.workCutLocked(stopped) // before the answers it waits for are forgotten
	c.answeredLocked()       // no answer can come now
	c.wish = nil             // nor the end of one (self_archive.go)
	for i, it := range c.items {
		running := callRunning(it.Status) || it.Subagent != nil && it.Subagent.State == model.RunRunning
		if it.Kind == model.ToolCall && running {
			c.items[i].Status = "failed"
			if it.Ended.IsZero() { // else its turn's end ended it
				c.timeCallLocked(&c.items[i], it.Status)
			}
			if sa := c.items[i].Subagent; sa != nil && sa.Said == model.RunRunning {
				ended := *sa
				ended.Said = "" // its session went with the agent
				c.items[i].Subagent = &ended
			}
			c.subagentLocked(&c.items[i])
			if sa := c.items[i].Subagent; sa != nil && stopped { // a new one: a copy of the call handed out keeps its own
				ended := *sa
				ended.State = model.RunStopped
				c.items[i].Subagent = &ended
			}
			c.publishLocked(c.items[i])
		}
	}
	c.endPromptsLocked()
	if stopped { // its own turn, if it ran one, ends as one of Nushi's would (run)
		c.endOwnTurnLocked(model.TurnStopped, "")
	} else {
		c.endOwnTurnLocked(model.TurnFailed, "The agent quit mid-turn.")
	}
	c.copyLocked(true) // what the agent left is as it stays
}

// disconnect stops the chat's agent, gently (Agent.Stop), and not under
// the lock: its last updates need it. The transcript stays as it is: a
// reopen doesn't replay into it (kept).
func (c *chat) disconnect() {
	c.mu.Lock()
	agent := c.disconnectLocked()
	c.mu.Unlock()
	c.stopAgent(agent)
}

// disconnectLocked is the one way an agent leaves a chat: the chat lets go
// of it, what the agent can't finish now fails (orphanLocked), and it is
// the chat's retiring agent, which the next reopen waits to have ended
// (retire). The caller stops it, outside the lock (stopAgent).
func (c *chat) disconnectLocked() Agent {
	agent := c.agent
	c.agent, c.outlived = nil, len(c.items) > 0
	if agent != nil {
		c.retiring = agent
	}
	c.dropPromptsLocked() // the agent can't take an answer once stopped
	c.orphanLocked(true)
	return agent
}

// stopAgent waits up to StopGrace for agent (nil: none) to stop. An
// external process can then be killed. A library session may still be
// closing; the next open waits for Done either way (retire).
func (c *chat) stopAgent(agent Agent) {
	if agent != nil {
		_ = agent.Stop(c.svc.timing.stopGrace())
	}
}
