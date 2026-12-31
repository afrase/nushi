package chats

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// A fork is a new chat from a chat's conversation, all of it or up to one
// of the agent's messages, going on separately (ADR 0067): its own agent
// process forks the session, its transcript and copy start with the
// chat's items to there, and the chat itself is left alone. Keep makes a
// side chat such a chat.

// Forkable says a session can be forked at it (as rewind does, at the
// message before one of the user's): one of the agent's own messages, not
// a subagent's, that the agent named (an ACP messageId; Nushi's own ids
// are item-N), and not one its safeguards stopped, of which it keeps
// nothing. For a Rewinder also a call that it can go back to (Rewindable).
// Only while the agent can fork at messages (Status.CanRewind).
func Forkable(it model.Item) bool {
	return it.Kind == model.ToolCall && it.Rewindable ||
		it.Kind == model.AgentMessage && it.Parent == "" && it.Status != model.StoppedBySafeguards && !strings.HasPrefix(it.ID, "item-")
}

// forkCut is where a fork of a session ends: with the agent's message id, ""
// for all of the session, and what of the user's the chat shows after it.
type forkCut struct {
	id   string
	next model.ForkNext
}

// meta is session/fork's _meta for the cut, by the harness's forkAt.
func (at forkCut) meta(forkAt func(string) Meta) Meta {
	return model.Merged(forkAt(at.id), model.ForkNextMeta(at.next))
}

// nextOf is what of the user's comes first in items, those a fork leaves
// out. One the agent's replay named may be a steered message or not: only
// Nushi's own say (model.Item.Steered).
func nextOf(items []model.Item) model.ForkNext {
	i := slices.IndexFunc(items, func(it model.Item) bool { return it.Kind == model.UserMessage })
	switch {
	case i < 0:
		return model.NextPrompt
	case items[i].Steered:
		return model.NextSteered
	case stableID(items[i]):
		return model.NextUnknown
	}
	return model.NextPrompt
}

// ForkAsChat makes a new chat of a chat's conversation and returns its id:
// the same agent and folder (and worktree), the chat's picks, its title
// marked as a fork. With at, one of the agent's messages (Forkable), the
// conversation up to it, it included; else all that has finished.
func (s *Service) ForkAsChat(ctx context.Context, chatID, at string) (string, error) {
	if err := s.notAssistant(chatID); err != nil {
		return "", err
	}
	p, err := s.awakeChat(ctx, chatID)
	if err != nil {
		return "", err
	}
	p.mu.Lock()
	of, sid := p.record, p.sid
	items, from, err := p.forkLocked(at)
	p.mu.Unlock()
	if err == nil { // the fork's copy is in its own folder: the chat's references don't reach it
		err = p.itemsWithBytes(items)
	}
	if err != nil {
		return "", err
	}
	c := s.newChat(p.kind)
	c.id, c.issue, c.costFrom = rand.Text(), of.Issue, p.id
	c.ultracode.Store(of.Ultracode)
	// The fork's session is the new chat's to keep, even if the app went.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	o, err := c.openSession(ctx, sid, of.Folder, byFork, from)
	if err != nil {
		return "", fmt.Errorf("couldn't fork the chat: %w", err)
	}
	s.adoptUploads(c.id, items)
	taken := s.adoptTakenOut(c.id, of.TakenOut)
	c.mu.Lock()
	c.record = forkRecord(c.id, o.sid, of) // with the chat's mode, which reapply puts on it
	c.record.TakenOut = taken
	s.useLocked(c, o)
	c.forkedLocked(items)
	c.beginOpLocked(opFork) // until reapply: no prompt before the chat's picks are on it
	c.mu.Unlock()
	if c.kind.inProcess() { // its history says what of the items it has
		if _, err := o.agent.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: acp.SessionID(o.sid), Cwd: of.Folder}); err != nil {
			c.log().Warn("history after forking", "err", err)
		}
	}
	s.register(c)
	mode := c.reapply(ctx, o.agent, o.sid, of.Mode, of.Picks)
	if mode != nil {
		c.log().Warn("mode after forking", "err", mode)
	}
	c.settled(mode)
	c.log().Info("chat forked", "from", p.id, "at_message", from.id != "")
	return c.id, nil
}

// forkLocked says what a fork of the chat starts with: its items up to and
// with the agent's message at (what followed in its turn left out, as a
// rewind does), or, for "", all that has finished; and the message its
// session forks at. While a turn runs, that is the agent's message before
// the turn's when the agent can fork at messages, so the fork and its
// transcript agree; else the whole session forks, and the transcript stops
// before the turn's message.
func (c *chat) forkLocked(at string) ([]model.Item, forkCut, error) {
	switch {
	case c.agent == nil || !c.canFork || c.parent != nil:
		return nil, forkCut{}, errors.New("the agent can't fork this chat")
	case c.sessionOpLocked():
		return nil, forkCut{}, fmt.Errorf("%s; fork it once that's done", c.stillLocked())
	case !c.record.HasMessages:
		return nil, forkCut{}, errors.New("the chat has no messages to fork")
	}
	if at == "" {
		items, from := c.finishedLocked()
		return items, from, nil
	}
	i := c.indexLocked(at)
	switch {
	case c.forkAt == nil:
		return nil, forkCut{}, errors.New("the agent can't fork at a message")
	case i < 0 || !Forkable(c.items[i]):
		return nil, forkCut{}, errors.New("no such message of the agent's")
	case i == len(c.items)-1 && !c.started.IsZero():
		return nil, forkCut{}, errors.New("the message isn't finished yet")
	}
	items := c.items[: i+1 : i+1]
	if c.kind.inProcess() {
		// Its fork takes at's whole step, with a question of that step. Which
		// of those that follow it is, the fork's history says (historyLocked).
		for _, it := range c.items[i+1:] {
			if it.QuestionCall != "" {
				items = append(items, it)
			}
		}
	}
	return kept(items), forkCut{at, nextOf(c.items[i+1:])}, nil
}

// finishedLocked is the chat's transcript without the running turn, if
// one runs, and where a fork of it should be cut (nowhere for the whole
// session): see forkLocked.
func (c *chat) finishedLocked() ([]model.Item, forkCut) {
	if c.kind.inProcess() && (c.ownTurn || !c.started.IsZero()) { // its fork has nothing of a turn that runs
		return kept(c.items[:min(c.turnFrom, len(c.items))]), forkCut{}
	}
	if c.started.IsZero() {
		return kept(c.items), forkCut{}
	}
	u := min(c.turnFrom, len(c.items)-1) // about: items may have gone since
	for u >= 0 && c.items[u].Kind != model.UserMessage {
		u--
	}
	if u < 0 {
		return kept(c.items), forkCut{}
	}
	if p := c.items[u].ForkAt; p != "" && c.forkAt != nil {
		if j := c.indexLocked(p); j >= 0 && j < u {
			return kept(c.items[:j+1]), forkCut{p, nextOf(c.items[u:])}
		}
	}
	return kept(c.items[:u]), forkCut{}
}

// kept is a copy of items without those that are a chat's state rather
// than its history (shownOnly), what was under way ended. A workflow that
// runs ends too, unlike in a copy read back (ended): it runs on in the
// chat it came from, whose own agent runs it and says its end, so the new
// chat never shows it running or waits on it.
func kept(items []model.Item) []model.Item {
	out := make([]model.Item, 0, len(items))
	for _, it := range items {
		if !shownOnly(it) {
			ended(&it)
			if w := it.Workflow; w != nil && !w.State.Ended() { // "" too: launched, not read yet
				it.Workflow = elsewhere(*w, time.Now()) // never in place: the chat's item shares it
			}
			out = append(out, it)
		}
	}
	return out
}

// elsewhere is w, a run of another chat's, as a copy of its call shows it:
// ended without saying how, as nothing of the copy's follows it.
func elsewhere(w model.Workflow, now time.Time) *model.Workflow {
	return over(w, model.RunUnknown, "followed in the chat it came from", now)
}

// forkedLocked starts a new chat's transcript with a fork's items, and its
// copy with them; of the pins its record took from its chat's (forkRecord),
// those of the messages it keeps stay. The caller stores the record.
func (c *chat) forkedLocked(items []model.Item) {
	for _, it := range items {
		c.noteID(it.ID)
		c.unsaved[it.ID] = true
	}
	c.items = items
	c.record.Pins = pinsIn(c.record.Pins, items)
	c.copyLocked(true)
}

// forkRecord is the record of a fork, id on session sid, of the chat of:
// where it works (a chat with no folder forks into one with none), what
// it's on and its picks are the chat's; its titles are
// marked " (fork)", as Claude marks a fork's (claude.ForkTitle), so the
// agent's own title for it changes nothing. A worktree's branch is shared,
// never renamed after either chat.
func forkRecord(id, sid string, of model.ChatRecord) model.ChatRecord {
	r := model.ChatRecord{ID: id, SessionID: sid, Agent: of.Agent, Folder: of.Folder, Title: forkTitle(of.Title), GeneratedTitle: forkTitle(of.GeneratedTitle), Name: forkTitle(of.Name),
		Mode: of.Mode, Created: time.Now(), HasMessages: true, Issue: of.Issue, GitHub: of.GitHub, Pull: of.Pull, Pulls: slices.Clone(of.Pulls), NoPulls: slices.Clone(of.NoPulls),
		Pushed: slices.Clone(of.Pushed), Since: cmp.Or(of.Since, of.Created),
		Color: of.Color, Pins: slices.Clone(of.Pins), Ultracode: of.Ultracode, Picks: maps.Clone(of.Picks),
		Scratch: of.Scratch} // the chat's scratch folder is the fork's too: it has no folder either
	if of.Worktree != nil {
		wt := *of.Worktree
		wt.AutoName = false
		r.Worktree = &wt
	}
	if of.Took != nil { // the same agent: a kept side chat says so until it opens
		took := *of.Took
		r.Took = &took
	}
	return r
}

func forkTitle(title string) string {
	if title == "" {
		return ""
	}
	return title + " (fork)"
}

// KeepSide makes a side chat a chat of its own, a fork of its chat (see
// ForkAsChat), and returns its id: its session is no longer thrown away
// but closed on the chat's agent, and the chat's own agent reopens it
// when it's next shown. Its transcript is the chat's as it was when the
// side chat opened, then the side chat's. Only between turns, and for an
// agent that can reopen sessions.
func (s *Service) KeepSide(ctx context.Context, id string) (string, error) {
	return s.keepSide(ctx, id, false)
}

// keepSide is KeepSide, or with archive what ArchiveSide keeps: the chat
// archived, titled for the chat it came from, with where it came from
// (model.SideOf), its running turn stopped rather than refused.
func (s *Service) keepSide(ctx context.Context, id string, archive bool) (string, error) {
	s.mu.Lock()
	side := s.chats[id]
	s.mu.Unlock()
	if side == nil || side.parent == nil {
		return "", fmt.Errorf("no side chat %q", id)
	}
	p := side.parent
	p.mu.Lock()
	of, canLoad := p.record, p.canLoad
	p.mu.Unlock()
	side.mu.Lock()
	working := side.workingLocked("keep it")
	base := slices.Clone(side.base)
	todo, todoTitle := side.record.Todo, side.record.Title
	side.mu.Unlock()
	switch {
	case of.Assistant && !archive:
		// A chat of its own would be the fork of the assistant's chat that
		// ForkAsChat refuses; closing it keeps it archived (ADR 0168).
		return "", ErrAssistant
	case !canLoad:
		return "", errors.New("the agent can't reopen sessions, so the side chat can't be kept")
	case working != nil && !archive:
		return "", working
	}
	// The side chat's base is the chat's items, which may hold images as
	// references to the chat's copy; the new chat's copy is its own.
	if err := p.itemsWithBytes(base); err != nil {
		return "", fmt.Errorf("couldn't keep the side chat: %w", err)
	}
	// Whoever takes it out of its chat's side chats has it: this, its close
	// (CloseSide) or its chat's agent stopping (dropSides), which delete
	// its session.
	p.mu.Lock()
	mine := p.sides[id] == side
	if mine {
		delete(p.sides, id)
		p.throwawayLocked([]string{id}, true) // kept: no longer one to delete
		p.statusChangedLocked()               // names no side chat now, as CloseSide's
	}
	p.mu.Unlock()
	if !mine {
		return "", fmt.Errorf("no side chat %q", id)
	}
	s.mu.Lock()
	delete(s.chats, id)
	s.mu.Unlock()
	side.mu.Lock()
	_ = side.cancelLocked() // a turn begun since it was looked at: it was kept as it was
	// A workflow of the side chat's own stops as its session closes below.
	own := slices.Clone(side.items)
	for i := range own {
		if w := own[i].Workflow; w != nil && !w.State.Ended() {
			own[i].Workflow = quit(*w, time.Now(), side.kind.Title)
		}
	}
	// The base is the chat's, raw when the side chat came back after a
	// restart (sideBackLocked): its state notices go, and everything after
	// counts from what is kept.
	base = kept(base)
	items := slices.Concat(base, kept(own))
	// Its first message came with no agent's before it, in the side chat;
	// kept, rewinding to it forks after the conversation it follows, or
	// a new session would forget that.
	if i := slices.IndexFunc(items[len(base):], func(it model.Item) bool { return it.Kind == model.UserMessage }); i >= 0 {
		first := &items[len(base)+i]
		first.ForkAt = forkPoint(base)
		first.Rewindable = first.ForkAt != ""
	}
	agent, sid, lastItem := side.agent, side.sid, side.lastItem
	// What was picked in the side chat wins over the chat's picks.
	mode, picks := cmp.Or(side.record.Mode, of.Mode), maps.Clone(of.Picks)
	for id, v := range side.record.Picks {
		picks = withPick(picks, id, v)
	}
	side.agent = nil // what still follows it stops
	side.emitLocked(model.Event{ChatID: id, Removed: true})
	side.mu.Unlock()
	if agent != nil {
		if _, err := agent.CloseSession(ctx, &acp.CloseSessionRequest{SessionID: acp.SessionID(sid)}); err != nil {
			side.log().Warn("closing the kept side chat's session", "err", err)
		}
	}

	c := s.newChat(p.kind)
	c.id, c.sid, c.issue, c.costFrom = rand.Text(), sid, of.Issue, id // its session's cost was the side chat's (usage.go)
	c.ultracode.Store(of.Ultracode)
	s.adoptUploads(c.id, items)
	taken := s.adoptTakenOut(c.id, of.TakenOut)
	c.mu.Lock()
	c.record = forkRecord(c.id, sid, of)
	c.record.TakenOut = taken
	c.record.Mode, c.record.Picks = mode, picks
	if archive {
		c.record.Archived, c.record.ArchivedAt, c.record.Name, c.record.Title = true, time.Now(), "", sideTitle(of.WrittenTitle())
		if c.record.GeneratedTitle = ""; of.Name == "" && of.GeneratedTitle != "" {
			c.record.GeneratedTitle = sideTitle(of.GeneratedTitle)
		}
		c.record.SideOf = &model.SideOf{Chat: p.id, Base: len(base)}
		if todo != "" { // a focus chat stays its item's, to come back when it is opened
			c.record.Title, c.record.GeneratedTitle, c.record.Todo = todoTitle, "", todo
		}
	}
	c.lastItem = lastItem
	c.forkedLocked(items)
	c.mu.Unlock()
	if archive && of.Assistant {
		s.hideSide(c.id)
	}
	s.register(c)
	c.log().Info("side chat kept", "from", p.id, "archived", archive)
	return c.id, nil
}

// sideTitle is an archived side chat's title: it names the chat it came
// from by of, its title.
func sideTitle(of string) string {
	if of != "" {
		return "Side chat of " + of
	}
	return "Side chat"
}
