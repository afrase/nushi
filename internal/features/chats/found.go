package chats

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/realpath"
)

// Found is one of an agent's sessions that isn't a chat: started in a
// terminal, say. Opening it (Service.Open) makes it one.
type Found struct {
	SessionID string
	Title     string
	Folder    string    // its cwd, as the agent reports it
	Updated   time.Time // its last activity; zero when the agent doesn't say
	Messages  int       // how many messages it has, when the agent says (_meta.messageCount)
	// OpenIn says where it is open now, outside this daemon ("a terminal"),
	// when the agent's harness can tell (OpenFinder).
	OpenIn     string
	FolderGone bool // its folder no longer exists: it can't be opened
}

// FoundPage is a page of an agent's sessions, newest first.
type FoundPage struct {
	Sessions []Found
	Next     string // the cursor for the next page; "" at the end
	// CanList says the agent lists its sessions and reopens them
	// (session/list and session/load); without, there's no list.
	CanList bool
	// SeesOpen says the agent's harness can tell a session open elsewhere
	// (OpenFinder); OneWriter that such a session can't be opened
	// (model.HarnessInfo.OneWriter).
	SeesOpen, OneWriter bool
}

// findPage is how many sessions a page holds at least, unless the agent's
// list ends first; findCalls bounds the session/list calls one page takes
// (an agent such as Codex pages through every folder's sessions and
// leaves out the other folders' after).
const (
	findPage  = 50
	findCalls = 20
)

// Find lists the agent's sessions in folder ("" for every folder) that
// aren't chats yet and aren't forks, newest first, from cursor on (the
// last page's Next).
// It starts the agent to ask, and stops it after, or for a kind any of
// whose processes lists every session (ListsFromAny) asks a chat's running
// agent (runningAgent). An agent that won't list
// for want of a sign-in Nushi can run fails with a SignInError.
func (s *Service) Find(ctx context.Context, agent, folder, cursor string) (FoundPage, error) {
	k, err := s.kindOf(agent)
	if err != nil {
		return FoundPage{}, err
	}
	if folder != "" {
		if err := checkFolder(folder); err != nil {
			return FoundPage{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	a, init, stop, err := s.lister(ctx, k)
	if err != nil || a == nil {
		return FoundPage{}, err
	}
	defer stop()
	ours, err := s.ownSessions()
	if err != nil {
		return FoundPage{}, err
	}
	resolved := realpath.Of(folder)
	paths := map[string]string{} // a cwd's real path, once looked up
	page := FoundPage{CanList: true, SeesOpen: k.openFinder != nil, OneWriter: k.OneWriter}
	for calls := 1; ; calls++ {
		resp, err := a.ListSessions(ctx, &acp.ListSessionsRequest{Cwd: resolved, Cursor: cursor})
		if err != nil { // agy signed out refuses a list too: it says how to sign in, as a start does
			return FoundPage{}, k.explain(k.signInError(init, err))
		}
		for _, info := range resp.Sessions {
			id := string(info.SessionID)
			if _, ok := paths[info.Cwd]; !ok {
				paths[info.Cwd] = realpath.Of(info.Cwd)
			}
			if ours[id] || id == "" || folder != "" && paths[info.Cwd] != resolved {
				continue
			}
			page.Sessions = append(page.Sessions, found(info))
		}
		cursor = resp.NextCursor
		if cursor == "" || len(page.Sessions) >= findPage || calls >= findCalls {
			break
		}
	}
	page.Next = cursor
	ids := make([]string, len(page.Sessions))
	for i, f := range page.Sessions {
		ids[i] = f.SessionID
	}
	if k.forkFinder != nil {
		forks := k.forkFinder.Forked(ids)
		page.Sessions = slices.DeleteFunc(page.Sessions, func(f Found) bool { return forks[f.SessionID] })
	}
	if k.openFinder != nil {
		open := k.openFinder.OpenElsewhere(ids)
		for i := range page.Sessions {
			page.Sessions[i].OpenIn = open[page.Sessions[i].SessionID]
		}
	}
	slices.SortStableFunc(page.Sessions, func(a, b Found) int { return b.Updated.Compare(a.Updated) })
	return page, nil
}

// lister is an agent to list k's sessions with, its initialize's answer
// and what stops it when done: a chat's running agent (runningAgent, no
// answer, never stopped), else one started for it. Nil, and no error, for
// an agent that doesn't list.
func (s *Service) lister(ctx context.Context, k *kind) (Agent, *acp.InitializeResponse, func(), error) {
	if a := s.runningAgent(k); a != nil {
		return a, nil, func() {}, nil
	}
	a, init, err := initialize(ctx, k, quiet{}, slog.With("agent", k.Name, "for", "listing"))
	if err != nil {
		return nil, nil, nil, fmt.Errorf("couldn't start %s: %w", k.Title, k.explain(err))
	}
	if !lists(init) {
		_ = a.Close()
		return nil, nil, nil, nil
	}
	return a, init, func() { _ = a.Close() }, nil
}

// runningAgent is a chat's running agent of kind k to list its sessions
// with, for a kind any of whose processes lists them all (ListsFromAny):
// nil for any other kind, or with none running. It opened a session, so it
// lists (its kind does) and is signed in.
func (s *Service) runningAgent(k *kind) Agent {
	if !k.ListsFromAny {
		return nil
	}
	for _, c := range s.openChats() {
		c.mu.Lock()
		a := c.agent
		c.mu.Unlock()
		if c.kind == k && a != nil {
			return a
		}
	}
	return nil
}

// found reads what the agent tells of a session; its title without
// Nushi's notes, which an agent may name a session by (its first prompt).
func found(info acp.SessionInfo) Found {
	f := Found{SessionID: string(info.SessionID), Title: unnotedText(info.Title), Folder: info.Cwd}
	f.Updated, _ = time.Parse(time.RFC3339, info.UpdatedAt)
	if n, ok := info.Meta["messageCount"].(float64); ok && n > 0 {
		f.Messages = int(n)
	}
	_, err := os.Stat(info.Cwd)
	f.FolderGone = errors.Is(err, fs.ErrNotExist)
	return f
}

// lists says whether the agent lists sessions and reopens them.
func lists(init *acp.InitializeResponse) bool {
	caps := init.AgentCapabilities
	return caps != nil && caps.LoadSession && caps.SessionCapabilities != nil && caps.SessionCapabilities.List != nil
}

// ownSessions returns the agent sessions that are Nushi's: every chat's,
// those it had before a move or rewind, side chats and the throwaway forks
// not yet deleted.
func (s *Service) ownSessions() (map[string]bool, error) {
	stored, err := s.sessions.Sessions()
	if err != nil {
		return nil, err
	}
	own := map[string]bool{}
	for _, sess := range stored {
		own[sess.SessionID] = true
		for _, e := range sess.Earlier {
			own[e.ID] = true
		}
		for _, id := range sess.Throwaway {
			own[id] = true
		}
		if sess.Side != nil {
			own[sess.Side.SessionID] = true
		}
	}
	chats := s.openChats()
	for _, c := range chats {
		c.mu.Lock()
		own[c.sid] = true
		for id := range c.sides {
			own[id] = true
		}
		for id := range c.probes {
			own[id] = true
		}
		c.mu.Unlock()
	}
	return own, nil
}

// quiet answers an agent that has no session open: there's nothing to ask
// the user about.
type quiet struct{ acp.UnimplementedClient }

func (quiet) RequestPermission(context.Context, *acp.RequestPermissionRequest) (*acp.RequestPermissionResponse, error) {
	return nil, errors.New("no session is open")
}

func (quiet) CreateElicitation(context.Context, *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
	return nil, errors.New("no session is open")
}
