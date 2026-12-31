//go:build unix

package deshi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

// Agent is what a chat has for an agent (chats.Agent): the chat's sessions
// of the library's, which run in this process. The types are ACP's since
// the chats feature asks every agent in them; nothing is sent anywhere.
type Agent struct {
	host *Host
	lib  *harness.Harness
	home string
	tell func(session string, e model.AgentEvent)
	ask  Ask
	log  *slog.Logger

	mu       sync.Mutex
	sessions map[string]*session
	closing  bool
	work     sync.WaitGroup // a goroutine a session, that ends with it
	done     chan struct{}
}

var (
	errClosed  = errors.New("the chat was closed")
	errNoModel = errors.New("no model is picked. Pick a model, then try again")
)

// Initialize says what it can do. There is nothing to connect.
func (a *Agent) Initialize(context.Context, *acp.InitializeRequest) (*acp.InitializeResponse, error) {
	return &acp.InitializeResponse{ProtocolVersion: acp.LatestProtocolVersion, AgentCapabilities: &acp.AgentCapabilities{
		LoadSession:        true,
		PromptCapabilities: &acp.PromptCapabilities{Image: true},
		SessionCapabilities: &acp.SessionCapabilities{List: &acp.SessionListCapabilities{}, Delete: &acp.SessionDeleteCapabilities{},
			Close: &acp.SessionCloseCapabilities{}},
	}}, nil
}

// NewSession makes a chat whose commands run in the request's folder.
func (a *Agent) NewSession(ctx context.Context, req *acp.NewSessionRequest) (*acp.NewSessionResponse, error) {
	return a.NewSessionWithModel(ctx, req, nil)
}

// NewSessionWithModel picks from the local list before Deshi saves the prompt.
//
//nolint:contextcheck // its events are read until it is closed, past this request
func (a *Agent) NewSessionWithModel(ctx context.Context, req *acp.NewSessionRequest, choose func([]model.ConfigValue) string) (*acp.NewSessionResponse, error) {
	var pick harness.Options
	if choose != nil {
		values := options(a.lib, a.log, harness.Options{})[0].Values
		pick.Connection, pick.Model, _ = strings.Cut(choose(values), "/")
	}
	chat, err := a.lib.Create(ctx, req.Cwd, pick)
	if err != nil {
		return nil, said(err)
	}
	s, err := a.adopt(chat, func(s *session) error {
		s.view = newView(s.tell)
		s.view.later, s.view.pictures = s.later, s.pictures
		return nil
	})
	if err != nil {
		return nil, err
	}
	id := acp.SessionID(chat.Info().ID)
	s.serve(id, a.ask, req.MCPServers)
	s.listCommands(false)
	return &acp.NewSessionResponse{SessionID: id, ConfigOptions: asACP(s.options())}, nil
}

// LoadSession opens a chat again and tells its history before it returns; one
// that is open here only tells it.
//
//nolint:contextcheck // its events are read until it is closed, past this request
func (a *Agent) LoadSession(ctx context.Context, req *acp.LoadSessionRequest) (*acp.LoadSessionResponse, error) {
	id := string(req.SessionID)
	if s, err := a.session(req.SessionID); err == nil {
		defer s.listCommands(false)
		s.serve(req.SessionID, a.ask, req.MCPServers)
		s.show.Lock()
		defer s.show.Unlock()
		if err := s.history(ctx); err != nil {
			return nil, said(err)
		}
		return &acp.LoadSessionResponse{ConfigOptions: asACP(s.options())}, nil
	}
	chat, err := a.lib.Open(ctx, id)
	if err != nil {
		return nil, a.notOpened(id, err)
	}
	s, err := a.adopt(chat, func(s *session) error { return s.history(ctx) })
	if err != nil {
		return nil, err
	}
	s.serve(req.SessionID, a.ask, req.MCPServers)
	s.listCommands(false)
	return &acp.LoadSessionResponse{ConfigOptions: asACP(s.options())}, nil
}

// notOpened is why chat id didn't open: gone when deshi's folder of chats is
// there and has no such chat.
func (a *Agent) notOpened(id string, err error) error {
	all := filepath.Join(a.home, "sessions")
	if _, serr := os.Stat(all); serr != nil || !filepath.IsLocal(id) {
		return said(err)
	}
	if _, serr := os.Lstat(filepath.Join(all, id)); errors.Is(serr, fs.ErrNotExist) {
		return errGone
	}
	return said(err)
}

// adopt makes an opened chat one of the agent's: ready shows what it has so
// far, and what comes then is told.
func (a *Agent) adopt(chat *harness.Session, ready func(*session) error) (*session, error) {
	id := chat.Info().ID
	s := &session{host: a.host, lib: a.lib, chat: chat, dir: filepath.Join(a.home, "sessions", id), log: a.log.With("session", id),
		tell: func(e model.AgentEvent) { a.tell(id, e) }, asks: make(chan string, 1)}
	s.show.Lock()
	err := ready(s)
	from := s.last
	s.show.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing {
		err = errClosed
	}
	if err != nil {
		go chat.Close(context.Background()) //nolint:errcheck // nothing runs in it
		return nil, said(err)
	}
	a.sessions[id] = s
	a.host.add(id, s)
	a.work.Go(func() { s.follow(from) })
	return s, nil
}

func (a *Agent) session(id acp.SessionID) (*session, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s := a.sessions[string(id)]; s != nil {
		return s, nil
	}
	return nil, fmt.Errorf("deshi has no chat %q open", id)
}

// StartPrompt sends a message. It returns once the message is in the chat's
// log, or, while a turn runs that deshi began by itself, at once: the
// message then goes into that turn.
func (a *Agent) StartPrompt(ctx context.Context, req *acp.PromptRequest) (func(context.Context) (*acp.PromptResponse, error), error) {
	s, err := a.session(req.SessionID)
	if err != nil {
		return nil, err
	}
	if s.chat.Options().Model == "" {
		return nil, errNoModel
	}
	p, err := prompt(req.Prompt)
	if err != nil { // over an image
		return nil, messageError{err}
	}
	s.addIssue(&p)
	wait, err := s.send(ctx, p, nil)
	if err != nil {
		return nil, s.refused(err)
	}
	return answered(wait), nil
}

// Continue goes on after a turn that failed or was cut off, with no new
// message (chats' Continuer).
func (a *Agent) Continue(ctx context.Context, id acp.SessionID) (func(context.Context) (*acp.PromptResponse, error), error) {
	s, err := a.session(id)
	if err != nil {
		return nil, err
	}
	w, err := s.begin("", nil, func() error { return s.chat.Continue(ctx) })
	if err != nil {
		return nil, said(err)
	}
	return answered(w.wait), nil
}

// answered is a turn's end as a prompt's answer.
func answered(wait func(context.Context) (ending, error)) func(context.Context) (*acp.PromptResponse, error) {
	return func(ctx context.Context) (*acp.PromptResponse, error) {
		e, err := wait(ctx)
		if err != nil {
			return nil, said(err)
		}
		stop := acp.StopReasonEndTurn
		switch e.how {
		case "stopped":
			stop = acp.StopReasonCancelled
		case "refused":
			stop = acp.StopReasonRefusal
		case "length":
			stop = acp.StopReasonMaxTokens
		case "interrupted": // the chat was closed; its history says so when it is next open
			return nil, acp.ErrClosed
		case "failed":
			err := mendable(failed(failure(e.why), e.used), e.why)
			if e.long { // both, when a summary failed over the key
				err = tooLongError{err}
			}
			return nil, err
		}
		return &acp.PromptResponse{StopReason: stop, Usage: usage(e.used)}, nil
	}
}

// Free says whether Nushi can work in the chat, so no other program does:
// nil when it can, an InUseError when not (chats' Freer).
func (a *Agent) Free(ctx context.Context, id acp.SessionID) error {
	s, err := a.session(id)
	if err != nil {
		return err
	}
	// The same options again change nothing, but need the chat.
	return said(s.chat.SetOptions(ctx, s.chat.Options()))
}

// Cancel stops the turn that runs. It returns at once.
func (a *Agent) Cancel(_ context.Context, n *acp.CancelNotification) error {
	s, err := a.session(n.SessionID)
	if err != nil {
		return err
	}
	s.stop() //nolint:contextcheck // it doesn't wait for the turn's end
	return nil
}

func (a *Agent) CanSteer() bool { return true }

// Steer puts a message into the turn that runs; false when it was over
// first.
func (a *Agent) Steer(ctx context.Context, id acp.SessionID, blocks []acp.ContentBlock) (bool, error) {
	s, err := a.session(id)
	if err != nil {
		return false, err
	}
	p, err := prompt(blocks)
	if err != nil {
		return false, err
	}
	taken, err := s.steer(ctx, p)
	return taken, s.refused(err)
}

func (a *Agent) SetSessionConfigOption(ctx context.Context, req *acp.SetSessionConfigOptionRequest) (*acp.SetSessionConfigOptionResponse, error) {
	s, err := a.session(req.SessionID)
	if err != nil {
		return nil, err
	}
	if req.ValueID == nil {
		return nil, fmt.Errorf("deshi has no switch %q", req.ConfigID)
	}
	if err := s.set(ctx, string(req.ConfigID), string(req.ValueID.Value)); err != nil {
		return nil, said(err)
	}
	return &acp.SetSessionConfigOptionResponse{ConfigOptions: asACP(s.options())}, nil
}

// ListSessions lists the chats of the request's folder, or all, at once.
func (a *Agent) ListSessions(ctx context.Context, req *acp.ListSessionsRequest) (*acp.ListSessionsResponse, error) {
	chats, err := a.lib.List(ctx, req.Cwd)
	if err != nil && len(chats) == 0 {
		return nil, said(err)
	}
	out := &acp.ListSessionsResponse{Sessions: []acp.SessionInfo{}}
	for _, c := range chats {
		out.Sessions = append(out.Sessions, acp.SessionInfo{SessionID: acp.SessionID(c.ID), Cwd: c.Folder, Title: c.Title, UpdatedAt: c.Updated.Format(time.RFC3339)})
	}
	return out, nil
}

// CloseSession ends a session, the turn and the commands that run in it.
func (a *Agent) CloseSession(ctx context.Context, req *acp.CloseSessionRequest) (*acp.CloseSessionResponse, error) {
	a.mu.Lock()
	s := a.sessions[string(req.SessionID)]
	delete(a.sessions, string(req.SessionID))
	a.mu.Unlock()
	if s != nil {
		a.host.remove(s)
		if err := s.chat.Close(ctx); err != nil {
			return nil, said(err)
		}
	}
	return &acp.CloseSessionResponse{}, nil
}

// DeleteSession deletes a chat with all its files, open here or not.
func (a *Agent) DeleteSession(ctx context.Context, req *acp.DeleteSessionRequest) (*acp.DeleteSessionResponse, error) {
	id := string(req.SessionID)
	if err := a.lib.Delete(ctx, id); err != nil && !errors.Is(a.notOpened(id, err), errGone) {
		return nil, said(err)
	}
	a.mu.Lock()
	s := a.sessions[id]
	delete(a.sessions, id)
	a.mu.Unlock()
	if s != nil {
		a.host.remove(s)
	}
	return &acp.DeleteSessionResponse{}, nil
}

// Call takes stopCommand and a request for context counts.
func (a *Agent) Call(ctx context.Context, method string, params, result any) error {
	if method == contextCounts {
		id, ok := params.(string)
		out, valid := result.(*model.ContextUsage)
		if !ok || !valid || out == nil {
			return errors.New("invalid context request")
		}
		s, err := a.session(acp.SessionID(id))
		if err != nil {
			return err
		}
		c, err := s.chat.Inspect(ctx, 0)
		if err != nil {
			return said(err)
		}
		*out = counts(c)
		return nil
	}
	p, ok := params.(stopParams)
	if method != stopCommand || !ok {
		return fmt.Errorf("deshi has no %s", method)
	}
	s, err := a.session(acp.SessionID(p.Session))
	if err != nil {
		return err
	}
	return said(s.chat.StopCommand(ctx, p.Call))
}

// What deshi has no way to do.

func (a *Agent) ResumeSession(context.Context, *acp.ResumeSessionRequest) (*acp.ResumeSessionResponse, error) {
	return nil, errors.New("deshi opens a chat only with its history")
}

func (a *Agent) SetSessionMode(context.Context, *acp.SetSessionModeRequest) (*acp.SetSessionModeResponse, error) {
	return nil, errors.New("deshi has no modes")
}

// closeLimit is how long the library may take to end what a chat runs: it
// kills a command after two seconds.
const closeLimit = time.Minute

// Close ends every session, and what runs in it, without waiting.
func (a *Agent) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing {
		return nil
	}
	a.closing = true
	open := make([]*session, 0, len(a.sessions))
	for _, s := range a.sessions {
		open = append(open, s)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), closeLimit)
		defer cancel()
		var all sync.WaitGroup
		for _, s := range open {
			all.Go(func() {
				defer a.host.remove(s)
				if err := s.chat.Close(ctx); err != nil {
					s.log.Warn("deshi's chat didn't close cleanly", "err", err)
				}
			})
		}
		all.Wait()
		a.work.Wait()
		close(a.done) // only now: another Agent may open these chats
	}()
	return nil
}

// Stop is Close, and waits for it for at most grace.
func (a *Agent) Stop(grace time.Duration) error {
	_ = a.Close() // it never fails
	select {
	case <-a.done:
		return nil
	case <-time.After(grace):
		return errors.New("deshi's chats are still closing")
	}
}

// Done is closed once every session is closed.
func (a *Agent) Done() <-chan struct{} { return a.done }

// Pid is 0: it has no process.
func (a *Agent) Pid() int { return 0 }

// Why is empty: it never ends by itself.
func (a *Agent) Why() string { return "" }
