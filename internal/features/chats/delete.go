package chats

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/realpath"
)

// DeletePlan is what deleting a chat removes, besides Nushi's record of it.
type DeletePlan struct {
	Sessions []model.AgentSession // the agent's sessions the chat had, oldest first
	History  bool                 // the agent deletes its history of them (ACP session/delete)
	// CantStart says the history stays because the agent couldn't start
	// to delete it, not because it has no way to.
	CantStart bool
	Scratch   string // the chat's scratch folder, if it still has one
	// Worktrees are the chat's worktree, if it has one, then those it moved
	// out of.
	Worktrees []WorktreePlan
}

// WorktreePlan is one of a chat's worktrees: State says what removing it
// and its branch would lose, unless StateErr says why that can't be told.
// Others are the other chats (not archived) working in it, by title:
// while there are any, Delete refuses to remove it.
type WorktreePlan struct {
	Worktree model.Worktree
	State    model.WorktreeState
	StateErr error
	Others   []string
}

// DeleteOptions say what to do with a deleted chat's worktrees and their
// branches, by the worktree's path; the rest stay.
type DeleteOptions map[string]WorktreeOptions

// WorktreeOptions say what to do with a worktree and its branch. Removing a
// worktree with changes, or deleting a branch with commits its base doesn't
// have, needs the matching Force. Detached is how many commits on no branch
// the user agreed to lose with the worktree: a client that doesn't know of
// them says none, and is refused, forced or not.
type WorktreeOptions struct {
	RemoveWorktree, ForceWorktree bool
	Detached                      int
	DeleteBranch, ForceBranch     bool
}

// PlanDelete says what Delete would remove. The first time, it starts the
// agent to learn whether it can delete its history (probeDeletes). A plan
// that says the history stays is remembered for the chat's Delete.
func (s *Service) PlanDelete(ctx context.Context, chatID string) (DeletePlan, error) {
	if err := s.notAssistant(chatID); err != nil {
		return DeletePlan{}, err
	}
	c, err := s.listed(chatID)
	if err != nil {
		return DeletePlan{}, err
	}
	p, err := s.plan(ctx, c, true)
	if err == nil {
		c.mu.Lock()
		c.historyStays = !p.History
		c.mu.Unlock()
	}
	return p, err
}

// plan says what deleting c removes; without probe, its history only goes
// when the agent is known to delete it.
func (s *Service) plan(ctx context.Context, c *chat, probe bool) (DeletePlan, error) {
	c.mu.Lock()
	sess := c.record
	c.mu.Unlock()
	// Every session goes to the chat's own agent to delete. An Earlier
	// entry may name another agent (AgentSession.Agent), but only the
	// assistant's chat switches agent, and it is never deleted.
	p := DeletePlan{Sessions: append(slices.Clone(sess.Earlier), model.AgentSession{ID: sess.SessionID, Folder: sess.Folder})}
	// Only the folder Nushi made for the chat, never one the user picked,
	// nor one a fork of the chat works in (ADR 0067).
	if dir := filepath.Join(s.scratch, c.id); !s.othersWorkIn(c, dir) {
		if fi, err := os.Lstat(dir); err == nil && fi.IsDir() {
			p.Scratch = dir
		}
	}
	for _, wt := range made(sess) {
		st, stErr := s.worktrees.Inspect(ctx, wt)
		others, err := s.othersIn(c, wt.Path)
		if err != nil {
			return DeletePlan{}, err
		}
		p.Worktrees = append(p.Worktrees, WorktreePlan{wt, st, stErr, others})
	}
	s.mu.Lock()
	known := c.kind.deletes
	s.mu.Unlock()
	switch {
	case known != nil:
		p.History = *known
	case probe:
		p.History, p.CantStart = s.probeDeletes(ctx, c)
	}
	return p, nil
}

// probeDeletes starts the chat's agent to learn whether it deletes its
// history. One that can't start now (not installed, or a version too old)
// doesn't: its history stays, as the dialog then says, and the chat can
// still be deleted. Nothing is remembered of a failed start, so
// the next plan asks again. cantStart says it didn't start.
func (s *Service) probeDeletes(ctx context.Context, c *chat) (deletes, cantStart bool) {
	if err := c.kind.ready(); err != nil {
		c.log().Info("the agent can't start to delete its history; it stays", "err", err)
		return false, true
	}
	agent, deletes, err := s.startDeleter(ctx, c)
	if err != nil {
		c.log().Warn("the agent didn't start to delete its history; it stays", "err", err)
		return false, true
	}
	_ = agent.Close() // its process is gone either way
	return deletes, false
}

// othersWorkIn says whether a chat but c, archived or not, has its folder
// in dir; when the chats can't be read, that one might.
func (s *Service) othersWorkIn(c *chat, dir string) bool {
	stored, err := s.sessions.Sessions()
	return err != nil || otherWorksIn(stored, c, dir)
}

// otherWorksIn is othersWorkIn for chats already read.
func otherWorksIn(stored []model.ChatRecord, c *chat, dir string) bool {
	return slices.ContainsFunc(stored, func(sess model.ChatRecord) bool { return sess.ID != c.id && realpath.Within(sess.Folder, dir) })
}

// startDeleter starts the chat's agent with no session, to delete sessions
// with, and remembers whether it can.
func (s *Service) startDeleter(ctx context.Context, c *chat) (Agent, bool, error) {
	agent, init, err := initialize(ctx, c.kind, c, c.log().With("for", "deleting"))
	if err != nil {
		return nil, false, err
	}
	deletes := init.AgentCapabilities != nil && init.AgentCapabilities.SessionCapabilities != nil &&
		init.AgentCapabilities.SessionCapabilities.Delete != nil
	s.mu.Lock()
	c.kind.deletes = &deletes
	s.mu.Unlock()
	return agent, deletes, nil
}

// Delete deletes a chat: its agent stops, its worktrees and branches go
// as opts say, the agent deletes its history of each of the chat's sessions
// (when it can), the chat's scratch folder goes, then Nushi's record of
// it, then its transcript's copy. If the worktree, the agent's history or
// the record can't go, the chat stays, its copy with it.
// Removing a worktree another chat works in is refused. Once checked, it
// goes on when the request is gone (detached). When the chat's last plan
// said its history stays, the dialog told the user so, and it stays even if
// the agent could start by now; a Delete with no plan before it probes.
//
//nolint:contextcheck // a deletion shouldn't stop halfway because the app went away
func (s *Service) Delete(ctx context.Context, chatID string, opts DeleteOptions) error {
	_, err := s.deleteChat(ctx, chatID, opts, nil)
	return err
}

// errCopyStays is Delete's failure once the chat is gone and only its copy
// isn't.
var errCopyStays = errors.New("the chat was deleted. You can still clear its saved transcript in Settings › Chat history")

// deleteChat is Delete for the user (b nil), or for an agent (DeleteBy), and
// gives the plan it went by.
//
//nolint:contextcheck // as Delete
func (s *Service) deleteChat(ctx context.Context, chatID string, opts DeleteOptions, b *byAgent) (DeletePlan, error) {
	if err := s.notAssistant(chatID); err != nil {
		return DeletePlan{}, err
	}
	c, err := s.listed(chatID)
	if err != nil {
		return DeletePlan{}, err
	}
	c.mu.Lock()
	stays := c.historyStays
	c.mu.Unlock()
	p, err := s.plan(ctx, c, !stays)
	if err != nil {
		return p, err
	}
	if stays {
		p.History = false
	}
	if err := othersInWorktrees(p.Worktrees, opts); err != nil {
		return p, err
	}
	ctx, ended := detached(ctx)
	defer ended("deleting a chat")
	if c, err = s.halt(chatID, b); err != nil {
		return p, err
	}
	b.countFiles(p.Scratch)
	// Every worktree is checked, its agent stopped, before any goes: a
	// refusal leaves them all.
	states := make([]model.WorktreeState, len(p.Worktrees))
	for i, wt := range p.Worktrees {
		if err == nil {
			states[i], err = s.checkRemoval(ctx, wt.Worktree, opts[wt.Worktree.Path])
		}
	}
	// The chat's terminals end before their folders go, not after.
	if err == nil && s.terminals != nil && slices.ContainsFunc(p.Worktrees, func(w WorktreePlan) bool { return opts[w.Worktree.Path].RemoveWorktree }) {
		s.terminals.CloseChat(chatID)
	}
	for i, wt := range p.Worktrees {
		if err == nil {
			err = s.deleteWorktree(ctx, wt.Worktree, states[i], opts[wt.Worktree.Path])
		}
	}
	if err == nil && p.History {
		err = s.deleteHistory(ctx, c, c.historyOf(p))
	}
	if err == nil && p.Scratch != "" {
		err = os.RemoveAll(p.Scratch)
	}
	if err == nil {
		err = s.removeUploads(c.id)
	}
	if err == nil {
		err = s.forget(c)
	}
	if err != nil {
		c.mu.Lock()
		c.unhaltLocked() // it may reopen
		c.mu.Unlock()
		return p, err
	}
	c.kind.deleted(p.Sessions)
	c.log().Info("chat deleted", "history", p.History, "worktrees", len(p.Worktrees), "scratch", p.Scratch != "", "by", b.asker())
	// The copy goes last, once the chat is gone: a chat that stayed would
	// hold items it let go, and images by reference (ADR 0105), from a copy
	// that's gone. One that can't go is left for Settings to list and clear.
	if s.copies != nil {
		if err := s.copies.Delete(c.id); err != nil {
			return p, fmt.Errorf("%w: %w", errCopyStays, err)
		}
	}
	return p, nil
}

// historyOf is the sessions the agent deletes with the halted chat c: those
// thrown away, its side chat's, which the chat keeps until it is gone itself,
// and the chat's own.
func (c *chat) historyOf(p DeletePlan) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	ids := slices.Clone(c.record.Throwaway)
	if c.record.Side != nil {
		ids = append(ids, c.record.Side.SessionID)
	}
	for i, sess := range p.Sessions {
		if !c.sessionGone || i < len(p.Sessions)-1 { // a session the agent deleted has nothing left to delete
			ids = append(ids, sess.ID)
		}
	}
	return ids
}

// deleted tells the kind the sessions of a chat Delete removed
// (Kind.Deleted).
func (k *kind) deleted(sessions []model.AgentSession) {
	if k.Deleted == nil {
		return
	}
	for _, sess := range sessions {
		k.Deleted(sess.ID)
	}
}

// othersInWorktrees refuses removing a worktree another chat works in, as
// RemoveWorktree does: it would take that chat's folder.
func othersInWorktrees(wts []WorktreePlan, opts DeleteOptions) error {
	for _, wt := range wts {
		if opts[wt.Worktree.Path].RemoveWorktree && len(wt.Others) > 0 {
			return fmt.Errorf("keep the worktree when deleting this chat. %s is also used by “%s”", wt.Worktree.Path, strings.Join(wt.Others, "”, “"))
		}
	}
	return nil
}

// deleteHistory has a new agent delete its history of sessions. When it
// won't start, what Nushi knew of its deleting is forgotten, so the next
// plan asks again and, if it still won't start, says the history stays.
func (s *Service) deleteHistory(ctx context.Context, c *chat, sessions []string) error {
	agent, deletes, err := s.startDeleter(ctx, c)
	if err != nil {
		s.mu.Lock()
		c.kind.deletes = nil
		s.mu.Unlock()
		name := cmp.Or(c.kind.Title, c.kind.Name)
		return fmt.Errorf("%s couldn't start, so Nushi kept the chat. If the agent still can't start, choosing Delete again removes the chat but leaves the agent's history: %w", name, err)
	}
	defer agent.Close() //nolint:errcheck // a deleter, stopped when done
	if !deletes {
		return errors.New("the agent can't delete its history")
	}
	for _, sess := range sessions {
		if _, err := agent.DeleteSession(ctx, &acp.DeleteSessionRequest{SessionID: acp.SessionID(sess)}); err != nil {
			return err
		}
	}
	return nil
}
