package ante

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/realpath"
)

// openTimeout bounds a host's start, and a resume's replay.
var openTimeout = time.Minute

// opening is what a session's open is for: what the client has of it.
type opening int

const (
	fresh    opening = iota // a new session, named in the answer
	loaded                  // a saved one, replayed to the client
	reopened                // one whose host died, which the client still shows (live)
)

// open starts a host in cwd and opens a session on it with op
// (StartSession or ResumeSession), and returns it with its options; a
// loaded one's saved conversation goes to the client first.
func (b *bridge) open(ctx context.Context, cwd string, o op, how opening) (*session, []acp.SessionConfigOption, error) {
	// A provider added or signed in to since shows in its options. First,
	// so a change goes to the sessions open already, not to this one before
	// the answer that names it.
	b.look()
	h, err := startHost(b.spawn, cwd, b.warn)
	if err != nil {
		return nil, nil, fmt.Errorf("couldn't start ante: %w", err)
	}
	s, err := b.start(ctx, h, o, how == loaded)
	if err != nil {
		h.abandon()
		return nil, nil, err
	}
	// A new session's commands go once the answer that names it has gone
	// (acp.AfterResponse): the client drops updates of a session it
	// doesn't know. A resumed one's id is the client's already; a
	// reopened one's options go too, as no answer carries them.
	first := func() {
		b.commands(s)
		if how == reopened {
			s.sendConfig()
		}
	}
	if how != fresh || !acp.AfterResponse(ctx, first) {
		go first()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s, b.options(s.info), nil
}

// start sends op to h and waits for the session it starts, then for the
// replay, which Ante ends with no marker: a ContextReport sent right after
// op marks it, since the host answers ops in order. The replayed events
// go to the client when replay, else only their turns are noted.
func (b *bridge) start(ctx context.Context, h *host, o op, replay bool) (*session, error) {
	opid, fence := opID(), opID()
	if err := h.write(opid, o); err != nil {
		return nil, err
	}
	if err := h.write(fence, opContextReport); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	var s *session
	for {
		var ev event
		var ok bool
		select {
		case ev, ok = <-h.events:
		case <-ctx.Done():
			return nil, errors.New("Ante didn't open the session in time")
		}
		switch {
		case !ok:
			return nil, errors.New("ante stopped before the session opened")
		case ev.Name == "Error" && (s == nil || ev.Parent == fence):
			msg := said(ev.Payload)
			return nil, errors.New(msg)
		case ev.Name == "SessionStart" && s == nil:
			var in info
			_ = json.Unmarshal(ev.Payload, &in)
			s = newSession(b, h, in)
		case s == nil:
		case ev.Name == "ContextReport" && ev.Parent == fence:
			var c struct {
				Used  int64 `json:"used_tokens"`
				Limit int64 `json:"limit_tokens"`
			}
			_ = json.Unmarshal(ev.Payload, &c)
			s.mu.Lock()
			s.turn, s.tools, s.steps = nil, map[string]string{}, map[string]int{} // the saved turns are over
			s.fill = contextUse{c.Used, c.Limit}
			s.mu.Unlock()
			b.mu.Lock()
			b.sessions[s.id] = s
			b.mu.Unlock()
			if replay && c.Limit > 0 {
				b.update(s.id, usageUpdate(c.Used, c.Limit, s.info.Model.ID))
			}
			go s.pump()
			return s, nil
		default:
			var log []event
			if replay { // before the lock: it reads a file
				log = s.subagentLog(ev)
			}
			s.mu.Lock()
			out := s.replayLocked(ev, log)
			s.mu.Unlock()
			for _, u := range out {
				if replay {
					b.update(s.id, u)
				}
			}
		}
	}
}

// replayLocked turns a saved event into what the client shows of the
// conversation: the user's inputs (each under its op's id), the replies,
// the calls, with a subagent's steps; not what was asked or reported along
// the way. log is the event log of the subagent whose call ev ends.
func (s *session) replayLocked(ev event, log []event) []acp.SessionUpdate {
	switch ev.Name {
	case "TurnStart":
		var p struct {
			TurnID string `json:"turn_id"`
		}
		_ = json.Unmarshal(ev.Payload, &p)
		s.turn = &turn{id: p.TurnID, started: true, result: make(chan turnResult, 1)}
		s.turns, s.msg = append(s.turns, p.TurnID), 0
	case "TurnEnd":
		s.turn = nil
	case "UserInput":
		var text string
		_ = json.Unmarshal(ev.Payload, &text)
		text = withoutFolder(text)
		if text != "" {
			c := &acp.ContentChunk{Content: acp.ContentBlock{Type: "text", Text: &acp.TextContent{Text: text}}, MessageID: acp.MessageID(ev.Parent)}
			return []acp.SessionUpdate{{SessionUpdate: "user_message_chunk", UserMessageChunk: c}}
		}
	case "AgentMessage", "Thinking":
		return s.textLocked(ev)
	case "CompactStart", "CompactEnd", "InfoBlockStart", "InfoBlockAppend":
		out, _ := s.compactionLocked(ev)
		return out
	case "ExtensionRefreshed":
		s.refreshedLocked(ev)
	case "ToolStart", "ToolEnd":
		return s.toolLocked(ev, nil, log)
	case "ToolUpdate": // a subagent's steps, if Ante saved its lines; another call's progress is over
		var p struct {
			ID string `json:"tool_use_id"`
		}
		_ = json.Unmarshal(ev.Payload, &p)
		if s.tools[p.ID] == agentTool {
			return s.toolLocked(ev, nil, nil)
		}
	}
	return nil
}

// fork copies a session into a new one, whole or up to the end of the
// turn that has message after, and opens it: on a host of its own, which
// first opens the source when this bridge doesn't have it open. A cwd
// other than the source's moves the fork there (setDir), and the fork
// must then open in cwd, or it is removed and the fork fails; the source
// is never written by the bridge. A whole session whose folder is gone,
// which Ante won't open, moves as the bridge's copy (moveGone).
func (b *bridge) fork(ctx context.Context, from acp.SessionID, cwd, after string) (*acp.ForkSessionResponse, error) {
	if !isSessionID(string(from)) {
		return nil, fmt.Errorf("%q isn't one of Ante's sessions", from)
	}
	src, err := b.session(from)
	if err != nil { // not open here: open it, unseen
		if dir, gone := b.goneFolder(string(from)); gone && after == "" && moving(dir, cwd) {
			return b.moveGone(ctx, from, cwd)
		}
		h, err := startHost(b.spawn, cwd, b.warn)
		if err != nil {
			return nil, fmt.Errorf("couldn't start ante: %w", err)
		}
		if src, err = b.start(ctx, h, resume(from), false); err != nil {
			h.abandon()
			return nil, err
		}
		defer func() { src.h.stop(stopGrace); <-src.ended }()
	}
	src.mu.Lock()
	var at forkAt
	if t := turnOf(after); t != "" {
		i := slices.Index(src.turns, t)
		if i < 0 {
			src.mu.Unlock()
			return nil, fmt.Errorf("no message %q in the session", after)
		}
		if i+1 < len(src.turns) {
			at.At = src.turns[i+1]
		}
	}
	src.mu.Unlock()
	ev, err := src.await(ctx, forkSession{at}, "SessionForked")
	if err != nil {
		return nil, fmt.Errorf("Ante couldn't fork the session: %w", err)
	}
	var forked struct {
		ID string `json:"session_id"`
	}
	_ = json.Unmarshal(ev.Payload, &forked)
	if !isSessionID(forked.ID) {
		return nil, fmt.Errorf("Ante forked the session as %q, not one of its sessions", forked.ID)
	}
	id := acp.SessionID(forked.ID)
	// What fails from here removes the fork: Nushi asked for it, and a
	// copy left would be one more session in Ante's --resume list.
	if moving(src.cwd, cwd) {
		if err := b.setDir(forked.ID, cwd); err != nil {
			_ = b.delete(id)
			return nil, fmt.Errorf("couldn't move the session to %s: %w", cwd, err)
		}
	}
	s, opts, err := b.open(ctx, cwd, resume(id), fresh)
	if err != nil {
		_ = b.delete(id)
		return nil, err
	}
	// The fork must run in cwd: a later Ante that kept the folder elsewhere
	// too would run it in the old folder while the chat says the new one.
	if moving(s.cwd, cwd) {
		_ = b.delete(id)
		return nil, fmt.Errorf("Ante opened the moved session in %s, not %s, so nothing was moved", s.cwd, cwd)
	}
	return &acp.ForkSessionResponse{SessionID: id, ConfigOptions: opts}, nil
}

// list reads Ante's saved sessions (it has no op for them): each one's
// meta.json, newest first, only those in cwd when given (links resolved on
// both sides: a terminal's Ante keeps the real path), with how many
// messages each has. A folder not named for its session (a moved one
// being copied, moveGone) isn't one.
func (b *bridge) list(cwd string) acp.ListSessionsResponse {
	out := acp.ListSessionsResponse{Sessions: []acp.SessionInfo{}}
	cwd = realpath.Of(cwd)
	dirs, _ := os.ReadDir(filepath.Join(b.home, "sessions"))
	for _, d := range dirs {
		raw, err := os.ReadFile(filepath.Join(b.home, "sessions", d.Name(), "meta.json"))
		var m struct {
			ID, Dir, Title string
			First          string `json:"first_user_message"`
			Messages       int    `json:"message_count"`
			Active         string `json:"last_active_time"`
		}
		if err != nil || json.Unmarshal(raw, &m) != nil || !isSessionID(m.ID) || m.ID != d.Name() || cwd != "" && realpath.Of(m.Dir) != cwd {
			continue
		}
		info := acp.SessionInfo{SessionID: acp.SessionID(m.ID), Cwd: m.Dir, Title: cmp.Or(m.Title, firstLine(skillRun(m.First))), UpdatedAt: m.Active}
		if m.Messages > 0 {
			info.Meta = model.ListedMeta(m.Messages)
		}
		out.Sessions = append(out.Sessions, info)
	}
	slices.SortFunc(out.Sessions, func(a, b acp.SessionInfo) int { return strings.Compare(b.UpdatedAt, a.UpdatedAt) })
	return out
}

// firstLine is a message's first line: Ante adds the folder's files to the
// first one.
func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

// skillRun is a message that ran a skill as the user's command: Ante
// keeps the skill's instructions (`<skill>\n<name>…</name>…`) as the
// message, so it reads as the command.
func skillRun(text string) string {
	rest, ok := strings.CutPrefix(text, "<skill>\n<name>")
	if name, _, found := strings.Cut(rest, "</name>"); ok && found && !strings.Contains(name, "\n") {
		return "/" + name
	}
	return text
}

// withoutFolder is a message without the list of the folder's files Ante's
// own front end adds to a session's first message (Nushi's prompts have
// none): what the user typed.
func withoutFolder(text string) string {
	if before, list, ok := strings.Cut(text, "\n\n<folder-structure>\n"); ok && strings.HasSuffix(strings.TrimSpace(list), "</folder-structure>") {
		return before
	}
	return text
}

// delete removes a saved session: its folder, as Ante has no op for it,
// after its host (if open here) has ended, which would save it again.
func (b *bridge) delete(id acp.SessionID) error {
	if !isSessionID(string(id)) {
		return fmt.Errorf("%q isn't one of Ante's sessions", id)
	}
	if s, err := b.session(id); err == nil {
		s.h.stop(stopGrace)
		<-s.ended
	}
	return os.RemoveAll(filepath.Join(b.home, "sessions", string(id)))
}
