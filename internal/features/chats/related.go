package chats

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/model"
)

// A chat's related worktrees (ADR 0081) are the worktrees its subagents
// work in, and its workflows' subagents (related_workflow.go). git says what exists: its list of the chat's repository. The
// chat's tool calls say whose a worktree is. Neither is trusted for more
// than that, as both are the agent's to write (.git/worktrees/*/gitdir
// included): a path counts only if git lists it and it is the top of a work
// tree of the chat's repository, by real path (verified), and nothing
// here adds to what a chat may read (Roots) or runs more of git than
// rev-parse, worktree list, merge-base and rev-list, so no look runs a
// filter or a hook, whoever asks for it.

const (
	// maxRelated is the most worktrees a chat keeps of its subagents', the
	// most of its workflows' and the most of its own agent's commands'
	// (counted): each costs a run of git at every look, and an agent can
	// list as many as it likes. Each kind has its own, so a big run can't
	// keep a subagent's worktree out, nor many subagents the one the
	// chat's own agent made, nor the other way round.
	maxRelated = 64
	// relatedEvery is how often a subagent's finished steps bring a look;
	// its end always does.
	relatedEvery = 5 * time.Second
	// relatedTimeout bounds a look the chat starts on its own.
	relatedTimeout = 30 * time.Second
)

// RelatedWorktrees looks at the chat's related worktrees, recording their
// heads, and returns them. A chat with none that has no subagents costs
// no run of git.
func (s *Service) RelatedWorktrees(ctx context.Context, chatID string) ([]model.RelatedWorktree, error) {
	c, err := s.find(chatID) // its steps are read from the copy while its items are let go
	if err != nil {
		return nil, err
	}
	if c.parent != nil {
		return nil, fmt.Errorf("%q is a side chat", chatID)
	}
	c.lookRelated(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	return visible(c.record.RelatedWorktrees), nil
}

// presentRelatedLocked is the paths of the chat's related worktrees still
// there, as last looked at.
func (c *chat) presentRelatedLocked() []string {
	var paths []string
	for _, k := range c.record.RelatedWorktrees {
		if k.State == model.RelatedPresent {
			paths = append(paths, k.Path)
		}
	}
	return paths
}

// KnownRelated is the chat's folder and its related worktrees as last
// looked at, as the app is sent them (visible): no run of git, for what asks
// often.
func (s *Service) KnownRelated(chatID string) (string, []model.RelatedWorktree, error) {
	c, err := s.find(chatID)
	if err != nil {
		return "", nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.record.Folder, visible(c.record.RelatedWorktrees), nil
}

// plainText says a worktree's path and branch are valid UTF-8. git takes
// any bytes for both, so an agent chooses them, and the API's strings
// can't hold what isn't: one such string in an event fails its marshalling,
// which ends the client's Events stream, and in a stored record would do
// so again at each reconnect. They're left out rather than mended, as a
// mended path no longer reads the worktree.
func plainText(path, branch string) bool {
	return utf8.ValidString(path) && utf8.ValidString(branch)
}

// sendable is what of a stored chat's related worktrees can reach a
// client. The log doesn't say the bytes: they are the agent's.
func sendable(chatID string, list []model.RelatedWorktree) []model.RelatedWorktree {
	return slices.DeleteFunc(slices.Clone(list), func(r model.RelatedWorktree) bool {
		if plainText(r.Path, r.Branch) {
			return false
		}
		slog.Warn("dropping a related worktree that isn't valid UTF-8", "chat", chatID)
		return true
	})
}

// ownedWorktrees lists what a look must leave alone for chat id: the
// worktrees chats run in or ran in, the folders of the others, and the
// related worktrees still present of the others. A worktree found in one
// of those is that chat's, not a subagent's here.
func (s *Service) ownedWorktrees(id string) ([]string, error) {
	stored, err := s.sessions.Sessions()
	if err != nil {
		return nil, err
	}
	var owned []string
	for _, sess := range stored {
		if wt := sess.Worktree; wt != nil {
			owned = append(owned, wt.Path)
		}
		for _, wt := range sess.EarlierWorktrees {
			owned = append(owned, wt.Path)
		}
		if sess.ID == id {
			continue
		}
		owned = append(owned, sess.Folder)
		for _, r := range sess.RelatedWorktrees {
			if r.State == model.RelatedPresent {
				owned = append(owned, r.Path)
			}
		}
	}
	return owned, nil
}

// lookRelatedLocked has the chat look at its related worktrees, off the
// chat's lock, unless it is a side chat or replaying: one look at a time,
// and one more if asked during it.
//
//nolint:contextcheck // a look runs on the chat's own life, not a caller's: a subagent's end comes with no request
func (c *chat) lookRelatedLocked() {
	if c.worktrees == nil || c.parent != nil || c.replaying {
		return
	}
	c.relatedAt = time.Now()
	if c.relating {
		c.relateAgain = true
		return
	}
	c.relating = true
	go func() {
		for again := true; again; {
			ctx, cancel := context.WithTimeout(c.svc.ctx, relatedTimeout)
			c.lookRelated(ctx)
			cancel()
			c.mu.Lock()
			again = c.relateAgain
			c.relating, c.relateAgain = again, false
			c.mu.Unlock()
		}
	}()
}

// relatedStepLocked is a subagent's step ending, or a command of the
// chat's own agent that says worktree: a look, unless one started just
// now. A subagent's end looks anyway.
func (c *chat) relatedStepLocked() {
	if time.Since(c.relatedAt) >= relatedEvery {
		c.lookRelatedLocked()
	}
}

// workflowLookLocked is a workflow's read bringing a claim that could make
// a record (fresh), or following one the limiter dropped: a look, unless
// one started just now, and then one is owed, asked for again at the
// follower's next read (it reads about once a second), so a claim isn't
// lost when its run goes quiet. A look that reads the chat's calls pays it.
func (c *chat) workflowLookLocked(fresh bool) {
	if !fresh && !c.relatedOwed {
		return
	}
	if time.Since(c.relatedAt) < relatedEvery {
		c.relatedOwed = true
		return
	}
	c.lookRelatedLocked()
}

// relatedStep is what one tool call says about the worktree its subagent
// works in, or the chat's own agent's command about the one it made.
type relatedStep struct {
	id      string   // its item's: where it is in the chat's order
	call    string   // the tool call that started the subagent
	paths   []string // the files it worked on
	shell   string   // its command, for one that runs one
	running bool     // it ran (or waited for a permission) when read: its status says so and its end isn't stamped
	ended   int64    // when it ended (Unix nanoseconds), 0 if not stamped
	own     bool     // a command of the chat's own agent (related_main.go): call is its own
}

// runningAt says the step hadn't ended at the look that read the chat's
// steps at (Unix nanoseconds): it still runs, or it ended after. A step
// whose end wasn't stamped (a replayed one) ended before; at 0 (a point
// kept before this was) says none did.
func (st relatedStep) runningAt(at int64) bool {
	return st.running || at != 0 && st.ended > at
}

// relatedCallsLocked is what the chat's subagents' tool calls and its own
// agent's commands that say worktree (related_main.go) name, in the order
// they came, and what its workflows claim; of a chat whose items were let
// go, only those calls are read from the copy, picked from its heads
// (which opening it read, and which carry such a command's input), and
// the workflows' claims come from the heads, which carry them.
func (c *chat) relatedCallsLocked() ([]relatedStep, []workflowClaim) {
	if !c.inCopy {
		return relatedSteps(c.items), workflowClaims(c.items, c.record.Folder)
	}
	heads, err := c.headsLocked()
	if err != nil {
		c.logLocked().Warn("transcript copy not read", "err", err)
		return nil, nil
	}
	claims := workflowClaims(heads, c.record.Folder)
	calls, err := c.wholeLocked(slices.DeleteFunc(heads, func(it model.Item) bool {
		return it.Kind != model.ToolCall || it.WorktreePath == "" && it.Parent == "" && !ownWorktreeCommand(&it)
	}))
	if err != nil {
		c.logLocked().Warn("transcript copy not read", "err", err)
	}
	return relatedSteps(calls), claims
}

// relatedSteps is what the subagents' tool calls among items name, and
// the chat's own agent's commands that say worktree.
func relatedSteps(items []model.Item) []relatedStep {
	var steps []relatedStep
	for i := range items {
		it := &items[i]
		switch {
		case it.Kind != model.ToolCall:
		case it.WorktreePath != "":
			steps = append(steps, relatedStep{id: it.ID, call: it.ID, paths: []string{it.WorktreePath}, running: callRuns(it), ended: endedAt(it)})
		case it.Parent != "":
			st := relatedStep{id: it.ID, call: it.Parent, paths: slices.Clone(it.Paths), running: callRuns(it), ended: endedAt(it)}
			for _, d := range it.Diffs {
				st.paths = append(st.paths, d.Path)
			}
			if it.ToolKind == "execute" {
				st.shell = shellOf(it)
			}
			steps = append(steps, st)
		case ownWorktreeCommand(it):
			steps = append(steps, ownStep(it)) // related_main.go
		}
	}
	return steps
}

// callRuns says the tool call it runs: its status says so, and its end
// isn't stamped. A call its turn's end left running (endCallsLocked: its
// end stamped, the agent's status kept) is over, or it would count as
// running for as long as the agent lives.
func callRuns(it *model.Item) bool {
	return callRunning(it.Status) && it.Ended.IsZero()
}

// endedAt is when the tool call it ended, in Unix nanoseconds; 0 if it
// hasn't, or its end wasn't stamped.
func endedAt(it *model.Item) int64 {
	if it.Ended.IsZero() {
		return 0
	}
	return it.Ended.UnixNano()
}

// lookRelated brings the chat's related worktrees up to date and, when they
// changed, stores them and tells the app. What can't be read leaves them
// as they are: nothing is called removed for an error of git's.
func (c *chat) lookRelated(ctx context.Context) {
	c.looking.Lock()
	defer c.looking.Unlock()
	c.mu.Lock()
	if c.worktrees == nil || c.parent != nil || c.record.Archived || c.halting {
		c.mu.Unlock()
		return
	}
	folder, sid, known := c.record.Folder, c.sid, slices.Clone(c.record.RelatedWorktrees)
	since := c.record.Since
	if since.IsZero() {
		since = c.record.Created
	}
	base := ""
	if wt := c.record.Worktree; wt != nil {
		base = wt.Base
	}
	steps, claims := c.relatedCallsLocked()
	readNano := time.Now().UnixNano()
	c.relatedOwed = false
	if c.rewound {
		known = c.rewoundPointsLocked(steps)
	}
	c.mu.Unlock()
	if len(known) == 0 && len(steps) == 0 && !c.gate.couldCount(claims, folder) {
		return
	}
	var given map[string]string
	if c.kind.worktreeFinder != nil && sid != "" {
		given = c.kind.worktreeFinder.SubagentWorktrees(sid, folder)
	}
	next, err := c.related(ctx, folder, known, relatedRead{steps, claims, readNano}, given)
	if err != nil {
		c.log().Debug("looking at related worktrees", "err", err)
		return
	}
	c.markMerged(ctx, folder, base, next)
	c.askPulls(ctx, folder, since, next)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.halting || slices.Equal(next, c.record.RelatedWorktrees) {
		return
	}
	was := visible(c.record.RelatedWorktrees)
	c.saveLocked(func(r *model.ChatRecord) { r.RelatedWorktrees = next })
	if list := visible(next); !slices.Equal(list, was) {
		c.publish(model.Event{ChatID: c.id, Related: &list})
	}
}

// madeAgain is what may own a new record at a path whose latest record
// went (issue #118): only the steps after the one it went after (after),
// and those before it still running at the look that took it (at), and of
// the agent's word what names none of the path's records before (their
// calls, before), whose steps go last too. A step whose end was stamped
// before the new worktree's .git file was written (made) can only have
// seen the old one, or none: it doesn't count, wherever it stands. A
// record removed before that was kept (after "") is judged by every step
// as it was, a call that had none of those first.
type madeAgain struct {
	after  string
	at     int64
	before []string
	made   int64
}

// over says st ended before the worktree at the path was made again: an
// end stamped before its .git file's time. A step with no end stamped (a
// replayed one, or one still running), or a time not read, is judged as
// before this was kept.
func (m madeAgain) over(st relatedStep) bool {
	return m.made != 0 && st.ended != 0 && st.ended < m.made
}

// whose is whose (related_text.go) for a path made again, or for one seen the
// first time (a zero madeAgain). A point gone from the chat was cut by a
// rewind that kept no step: a rewind that keeps one moves the point back
// to it (rewoundLocked), so then every step there now came after
// the rewind, and all count.
func (m madeAgain) whose(path string, at where, steps []relatedStep, given map[string]string, of func(string) string) string {
	mine := given
	if m.after != "" {
		mine = map[string]string{}
		for call, p := range given {
			if !slices.Contains(m.before, call) {
				mine[call] = p
			}
		}
	}
	return whose(path, at, m.counting(steps, false), mine, m.before, of)
}

// rewoundLocked is a rewind that keeps kept: the related worktrees' points
// it cut (a removed record's RemovedAfter) moved back to the last step it
// kept, the list the rewind saves with the record, so a restart before the
// next look keeps them. It also notes the rewind, so the next look moves
// what a look in flight during it read before the cut (its records and its
// last step) back the same way (rewoundPointsLocked). Of two rewinds before
// a look, the one that cut further back holds.
func (c *chat) rewoundLocked(kept []model.Item) []model.RelatedWorktree {
	steps := relatedSteps(kept)
	to := ""
	if len(steps) > 0 {
		to = steps[len(steps)-1].id
	}
	if !c.rewound || c.rewoundTo != "" && !slices.ContainsFunc(steps, func(st relatedStep) bool { return st.id == c.rewoundTo }) {
		c.rewoundTo = to
	}
	c.rewound = true
	list, _ := movePoints(c.record.RelatedWorktrees, steps, to)
	return list
}

// rewoundPointsLocked moves the points a rewind cut (a removed record's
// RemovedAfter, the last look's step) back to the last step it kept, and
// returns the records as they are then: what a look in flight during the
// rewind read and saved from before it. Every step kept came before the
// cut point, so a reader of the old worktree stays before it, and the
// steps after the rewind count. A rewind that kept no step leaves them,
// and madeAgain counts every step. It runs under looking.
func (c *chat) rewoundPointsLocked(steps []relatedStep) []model.RelatedWorktree {
	to := c.rewoundTo
	c.rewound, c.rewoundTo = false, ""
	if cutBy(c.lookedStep, steps, to) {
		c.lookedStep = to
	}
	list, moved := movePoints(c.record.RelatedWorktrees, steps, to)
	if moved {
		c.saveLocked(func(r *model.ChatRecord) { r.RelatedWorktrees = list })
	}
	return list
}

// movePoints is list with each removed record's point that steps no longer
// hold moved back to step to, and whether any moved; with to "" (a rewind
// that kept no step) none moves.
func movePoints(list []model.RelatedWorktree, steps []relatedStep, to string) ([]model.RelatedWorktree, bool) {
	list = slices.Clone(list)
	moved := false
	for i := range list {
		if cutBy(list[i].RemovedAfter, steps, to) {
			list[i].RemovedAfter, moved = to, true
		}
	}
	return list, moved
}

// cutBy says a rewind to step to cut the step id: it isn't among steps.
func cutBy(id string, steps []relatedStep, to string) bool {
	return id != "" && to != "" && !slices.ContainsFunc(steps, func(st relatedStep) bool { return st.id == id })
}
