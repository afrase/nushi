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

// StartOptions are a new chat's: a worktree of its own (on Branch, else
// a name of Nushi's; from From, a commit or ref, else the folder's HEAD),
// and the Jira issue or GitHub pull request or issue it's on, which it
// remembers. Check, when given, looks at the new worktree before the
// agent starts there: on error, StartOn tries to remove
// the worktree and returns the check's error.
// Assistant makes it the assistant's one chat (ADR 0168), in folder, its
// home: one never archived, moved, forked, rewound or deleted. StartedBy
// is the chat whose agent started it (chat_new, ADR 0170), which it
// remembers. Title is the name it has from the start, as Rename sets one.
// Model and Effort are what it starts on in place of the agent's
// remembered ones, each a value the agent offers or the name it shows it
// under: one the agent doesn't offer or take is a model.PickError, and no
// chat (asked_picks.go). The assistant's chat and one with StartedBy are
// refused the same way when their agent needs a model picked and has none:
// nobody is there to pick it before the first message.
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
}

// ErrStart is a new chat whose agent didn't start: "couldn't start Codex:
// " and why.
var ErrStart = errors.New("couldn't start")

// StartOn opens a chat with agent ("" for the default) in folder, or in a
// new scratch folder of its own when folder is "", as opts say.
func (s *Service) StartOn(ctx context.Context, agent, folder string, opts StartOptions) (string, error) {
	k, err := s.kindOf(agent)
	if err != nil {
		return "", err
	}
	c := s.newChat(k)
	c.id, c.issue = rand.Text(), opts.Issue
	asked := opts.Model != "" || opts.Effort != "" || k.inProcess() && (opts.Assistant || opts.StartedBy != "")
	c.unlisted = asked
	scratch := folder == ""
	var wt *model.Worktree
	switch {
	case scratch:
		folder = filepath.Join(s.scratch, c.id)
		err = os.MkdirAll(folder, 0o700)
	case opts.Worktree:
		if err = checkFolder(folder); err == nil {
			wt, folder, err = s.addWorktree(ctx, folder, opts.Branch, opts.From)
		}
		if err == nil && opts.Check != nil {
			if err = opts.Check(folder); err != nil {
				s.dropWorktree(c, wt)
			}
		}
	default:
		if err = checkFolder(folder); err == nil && s.worktrees != nil {
			wt = s.worktrees.Found(ctx, folder) // a worktree that was there: listed under its repository
		}
	}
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
	c.record.Picks, c.askedModel = picks, opts.Model
	o, err := c.openSession(ctx, "", folder, byLoad, forkCut{})
	if err != nil {
		drop()
		return "", fmt.Errorf("%w %s: %w", ErrStart, k.Title, err)
	}
	c.mu.Lock()
	c.askedModel = ""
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
	if !asked {
		s.register(c)
	} else if picks, err = c.pickAsked(ctx, o, opts, picks); err != nil {
		s.refuseStart(c, o.sid)
		drop()
		return "", fmt.Errorf("%w %s: %w", ErrStart, k.Title, err)
	}
	mode := c.reapply(ctx, o.agent, o.sid, s.remembered.Mode(k.Name), picks)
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
