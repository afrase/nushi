package chats

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// StartOptions configures a new chat. Title sets its initial name as Rename
// would. The chat remembers its Jira issue or GitHub issue or pull request.
//
// Worktree creates a worktree on Branch from the commit or ref in From.
// By default, Nushi names the branch and starts it at the folder's HEAD.
// If supplied, Check inspects the new worktree before the agent starts.
// On failure, StartOn tries to remove the worktree and returns Check's error.
//
// Assistant starts the assistant's only chat in its home folder (ADR 0168).
// Nobody can archive, move, fork, rewind or delete that chat. StartedBy
// records which chat's agent requested the new chat (chat_new, ADR 0170).
//
// Model and Effort override remembered choices. StartOn normally accepts
// an option's value or display name (chat_new, ADR 0170). It applies the
// model first because the model determines the available effort levels.
//
// Draft starts a user's chat in an existing folder. The caller must supply
// Check to confirm trust before the agent starts. Draft cannot be combined
// with Worktree, Assistant or StartedBy. Each explicit choice must match
// the agent's raw value exactly. A stale value can name a different option.
// StartOn rechecks those choices after it restores remembered settings.
//
// If a choice is unavailable or the agent refuses it, StartOn returns a
// wrapped *model.PickError without listing the chat. The same applies to
// Draft, Assistant and StartedBy when the agent needs a model and has none.
// For drafts, PickError.Offered contains the agent's current raw choices.
type StartOptions struct {
	Worktree     bool
	Branch, From string
	Issue        *model.ChatIssue
	GitHub       *model.ChatGitHub
	Check        func(folder string) error
	Assistant    bool
	StartedBy    string
	Title        string
	Model        string
	Effort       string
	Draft        bool
}

// ErrStart is a new chat whose agent didn't start: "couldn't start Codex:
// " and why.
var ErrStart = errors.New("couldn't start")

// StartOn opens a chat without sending a prompt. An empty agent selects
// the default. Drafts require an absolute path to an existing folder.
// For other starts, an empty folder requests a new scratch folder.
func (s *Service) StartOn(ctx context.Context, agent, folder string, opts StartOptions) (string, error) {
	k, err := s.kindOf(agent)
	if err != nil {
		return "", err
	}
	c := s.newChat(k)
	c.id, c.issue = rand.Text(), opts.Issue
	asked := opts.Draft || opts.Model != "" || opts.Effort != "" || k.inProcess() && (opts.Assistant || opts.StartedBy != "")
	c.unlisted = asked
	scratch := folder == ""
	folder, wt, err := s.startFolder(ctx, c, folder, opts)
	if err != nil {
		return "", err
	}
	drop := func() {
		if scratch {
			_ = os.Remove(folder) // a scratch folder: empty, or left for the user
		}
		s.dropWorktree(c, wt)
	}
	// A ModelStarter needs the same selection before it renders the prompt.
	picks := s.remembered.Picks(k.Name)
	c.record.Picks, c.askedModel = picks, askedPick{opts.Model, opts.Draft}
	o, err := c.openSession(ctx, "", folder, byLoad, forkCut{})
	if err != nil {
		drop()
		return "", fmt.Errorf("%w %s: %w", ErrStart, k.Title, err)
	}
	c.mu.Lock()
	c.askedModel = askedPick{}
	c.record = model.ChatRecord{ID: c.id, SessionID: o.sid, Agent: k.Name, Folder: folder, Created: time.Now(), Worktree: wt, Scratch: scratch, Issue: opts.Issue, GitHub: opts.GitHub, Assistant: opts.Assistant,
		StartedBy: opts.StartedBy, Name: strings.TrimSpace(opts.Title), UserStarted: !opts.Assistant && opts.StartedBy == ""}
	if opts.Assistant {
		// Named, never renamed: "Assistant" in chats_list and in its side
		// chats' titles, not its first message's words, whichever agent.
		c.record.Name = assistantName
	}
	s.useLocked(c, o)
	c.beginOpLocked(opStart) // until reapply: no prompt before its picks are on it
	c.mu.Unlock()
	refuse := func(err error) (string, error) {
		if opts.Draft {
			err = cutShort(ctx, o.agent, err)
		}
		s.refuseStart(c, o.sid)
		drop()
		return "", fmt.Errorf("%w %s: %w", ErrStart, k.Title, err)
	}
	if !asked {
		s.register(c)
	} else if picks, err = c.pickAsked(ctx, o, opts, picks); err != nil {
		return refuse(err)
	}
	mode, closed := c.restore(ctx, o.agent, o.sid, s.remembered.Mode(k.Name), picks)
	if opts.Draft {
		if err := c.checkDraftPicks(ctx, o, opts, closed); err != nil {
			return refuse(err)
		}
	}
	if asked {
		s.register(c)
	}
	if mode != nil {
		c.log().Warn("starting mode", "err", mode) // the chat keeps the agent's default
	}
	c.settled(mode)
	c.log().Info("chat created", "scratch", scratch, "worktree", wt != nil)
	return c.id, nil
}

// startFolder prepares the chat folder and identifies its worktree, if any.
// Drafts use the existing folder and never create a scratch folder or worktree.
func (s *Service) startFolder(ctx context.Context, c *chat, folder string, opts StartOptions) (string, *model.Worktree, error) {
	switch {
	case opts.Draft:
		if err := checkDraftFolder(folder, opts); err != nil {
			return "", nil, err
		}
	case folder == "":
		folder = filepath.Join(s.scratch, c.id)
		return folder, nil, os.MkdirAll(folder, 0o700)
	default:
		if err := checkFolder(folder); err != nil {
			return "", nil, err
		}
	}
	if opts.Worktree {
		wt, in, err := s.addWorktree(ctx, folder, opts.Branch, opts.From)
		if err == nil && opts.Check != nil {
			if err = opts.Check(in); err != nil {
				s.dropWorktree(c, wt)
			}
		}
		return in, wt, err
	}
	if s.worktrees == nil {
		return folder, nil, nil
	}
	return folder, s.worktrees.Found(ctx, folder), nil // List existing worktrees under their repository.
}

// settled ends a new chat's reapply (mode, its error): it stores the mode
// its session is on, when reapply put it there or the chat had none yet
// (a refused one leaves the record's, as a reopen does), and takes
// prompts, a queued one first.
func (c *chat) settled(mode error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if mode == nil || c.record.Mode == "" {
		c.saveLocked(c.modeLocked)
	}
	c.endOpLocked()
}
