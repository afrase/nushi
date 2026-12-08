package knownagents

import (
	"context"
	"errors"
	"sync"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/antigravity"
	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/model"
)

// Gated has each agy a chat starts wait at gate (antigravity.Gate): its
// first session request, its sign-in and its prompts, and its gentle stop.
// It is an Agent's Guard. agy leaves the gate as its process ends, on
// its own too: a turn it ran then is left unclean.
func Gated(gate *antigravity.Gate) func(chats.Agent) chats.Agent {
	return func(a chats.Agent) chats.Agent {
		g := &gated{Agent: a, m: gate.Join()}
		go func() {
			<-a.Done()
			g.m.Leave()
		}()
		return g
	}
}

// gated is a chat's agy behind the daemon's Gate.
type gated struct {
	chats.Agent
	m *antigravity.Member
}

// signIn sends a session request through the gate: the first of the
// process signs it in. own is the session it reopens, if it does.
func signIn[R any](ctx context.Context, a *gated, own string, call func() (R, error)) (R, error) {
	done, err := a.m.SignIn(ctx, own)
	if err != nil {
		var zero R
		return zero, err
	}
	resp, err := call()
	done(!signedOut(err))
	return resp, err
}

// signedOut says whether err is agy's Authentication required: the
// request signed nothing in. Any other answer came from a signed-in agy.
func signedOut(err error) bool {
	e, ok := errors.AsType[*acp.Error](err)
	return err != nil && (!ok || e.Code == acp.ErrorCodeAuthenticationRequired)
}

// The session requests that open one tell the gate agy holds it.

func (a *gated) NewSession(ctx context.Context, req *acp.NewSessionRequest) (*acp.NewSessionResponse, error) {
	resp, err := signIn(ctx, a, "", func() (*acp.NewSessionResponse, error) { return a.Agent.NewSession(ctx, req) })
	if err == nil {
		a.m.Opened(string(resp.SessionID))
	}
	return resp, err
}

func (a *gated) LoadSession(ctx context.Context, req *acp.LoadSessionRequest) (*acp.LoadSessionResponse, error) {
	resp, err := signIn(ctx, a, string(req.SessionID), func() (*acp.LoadSessionResponse, error) { return a.Agent.LoadSession(ctx, req) })
	if err == nil {
		a.m.Opened(string(req.SessionID))
	}
	return resp, err
}

func (a *gated) ListSessions(ctx context.Context, req *acp.ListSessionsRequest) (*acp.ListSessionsResponse, error) {
	return signIn(ctx, a, "", func() (*acp.ListSessionsResponse, error) { return a.Agent.ListSessions(ctx, req) })
}

// ForkSession forks in the session's own folder (agy's chats don't move),
// so its sign-in resumes the session's unclean turn where it ran.
func (a *gated) ForkSession(ctx context.Context, req *acp.ForkSessionRequest) (*acp.ForkSessionResponse, error) {
	resp, err := signIn(ctx, a, string(req.SessionID), func() (*acp.ForkSessionResponse, error) { return a.Agent.ForkSession(ctx, req) })
	if err == nil {
		a.m.Opened(string(resp.SessionID))
	}
	return resp, err
}

func (a *gated) CloseSession(ctx context.Context, req *acp.CloseSessionRequest) (*acp.CloseSessionResponse, error) {
	return signIn(ctx, a, "", func() (*acp.CloseSessionResponse, error) { return a.Agent.CloseSession(ctx, req) })
}

func (a *gated) DeleteSession(ctx context.Context, req *acp.DeleteSessionRequest) (*acp.DeleteSessionResponse, error) {
	return signIn(ctx, a, "", func() (*acp.DeleteSessionResponse, error) { return a.Agent.DeleteSession(ctx, req) })
}

// authenticator is an agent that takes ACP's authenticate (the chats
// feature's sign-in asks for it as this does).
type authenticator interface {
	Authenticate(ctx context.Context, req *acp.AuthenticateRequest) (*acp.AuthenticateResponse, error)
}

// Authenticate is the chats feature's sign-in: it signs agy in as a first
// session request does.
func (a *gated) Authenticate(ctx context.Context, req *acp.AuthenticateRequest) (*acp.AuthenticateResponse, error) {
	auth, ok := a.Agent.(authenticator)
	if !ok {
		return nil, errors.New("agy can't be signed in from here")
	}
	return signIn(ctx, a, "", func() (*acp.AuthenticateResponse, error) { return auth.Authenticate(ctx, req) })
}

// StartPrompt sends a prompt once no other agy is signing in, and counts
// its turn until it is answered; one the agent's end answered is left
// unclean. One whose wait ended with its context's is counted until the
// agent leaves: its turn may still run.
func (a *gated) StartPrompt(ctx context.Context, req *acp.PromptRequest) (func(context.Context) (*acp.PromptResponse, error), error) {
	end, err := a.m.Prompt(ctx, string(req.SessionID))
	if err != nil {
		return nil, err
	}
	wait, err := a.Agent.StartPrompt(ctx, req)
	if err != nil {
		end(false) // never sent
		return nil, err
	}
	return func(ctx context.Context) (*acp.PromptResponse, error) {
		resp, err := wait(ctx)
		if err == nil || ctx.Err() == nil {
			_, answered := errors.AsType[*acp.Error](err)
			end(err != nil && !answered)
		}
		return resp, err
	}, nil
}

// Stop cancels the turns still running, waits for them to end and settle
// (antigravity.Member.Settle), and then stops agy as the chats feature
// asked.
func (a *gated) Stop(grace time.Duration) error {
	var wg sync.WaitGroup
	for _, s := range a.m.Running() {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), grace)
			defer cancel()
			_ = a.Cancel(ctx, &acp.CancelNotification{SessionID: acp.SessionID(s)})
		})
	}
	wg.Wait()
	a.m.Settle()
	defer a.m.Leave()
	return a.Agent.Stop(grace)
}

// StopEnds says whether agy's clean stop ends p (agentproc.Agent's), so
// the chats feature records agy's processes for the next start's sweep as
// it does every agent's.
func (a *gated) StopEnds(p model.Process) bool {
	e, ok := a.Agent.(interface{ StopEnds(p model.Process) bool })
	return ok && e.StopEnds(p)
}

// Close kills agy: a turn still running is left unclean.
func (a *gated) Close() error {
	defer a.m.Leave()
	return a.Agent.Close()
}
