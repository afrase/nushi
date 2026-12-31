package model

import "time"

// HarnessInfo is what an agent's harness is, as plain data; what it does
// beyond ACP is the interfaces of internal/features/chats/harness.go. Alone
// it is a harness with nothing beyond ACP.
type HarnessInfo struct {
	Name  string // as chats keep it, such as "claude"
	Title string // as people read it, such as "Claude"
	// Resume is the terminal command that opens one of its sessions, given
	// the session id.
	Resume string
	// ClientMCP says it takes the MCP servers a client names in session/new,
	// so its chats get Nushi's tools (ADR 0043). One in the daemon's process
	// takes only Nushi's own, by the key in its entry, and starts nothing
	// (ADR 0173).
	ClientMCP bool
	// MCPInCode says it calls a client's MCP tools from code of its own,
	// a shell command (Freehand's `freehand mcp call`) or a script
	// (opencode's Code Mode `execute`): one call that may make several and
	// names no file. Such a call can't be read
	// as one of Nushi's tools, so its chats get them with no ToolReader
	// that reads them (ADR 0068's amendment of 2026-12-08).
	MCPInCode bool
	// DeleteArchives says its session/delete archives a session rather
	// than deleting it.
	DeleteArchives bool
	// OneWriter says the agent lets one process at a time write to a
	// session, so one open elsewhere isn't offered: Codex refuses a second
	// one, omp moves it to a new session.
	OneWriter bool
	// Expires says what deletes the agent's sessions on its own, such as
	// "Claude Code deletes sessions after 30 days by default"; "" if
	// nothing does.
	Expires string
	// CacheInInput says the input tokens it reports take in the cache's
	// (what was read from it and written to it): Ante's, whose input is
	// the whole prompt (docs/facts/ante.md). A turn's input is kept
	// without them, as the others report theirs (ADR 0136).
	CacheInInput bool
	// PricesRequests says the agent estimates each request it can price.
	// Don't price the whole turn on top of those estimates (ADR 0136).
	PricesRequests bool
	// NamesSessions says the agent titles a session itself, soon after its
	// first prompt (Claude, with a model call of its own that may end after
	// a short first turn): a worktree's branch waits for that title, a
	// turn at most, rather than take the prompt's line.
	NamesSessions bool
	// OwnTitles says the agent makes a title for a new session with a model
	// call of its own, so Nushi has none generated (ADR 0182). It says more
	// than NamesSessions, which only holds back a branch's name: OpenCode's
	// title comes during the first turn, and Freehand keeps its title to
	// its own list.
	OwnTitles bool
	// SubagentSessions says the agent can show its subagents as sessions
	// of their own (ACP's subagents RFD, which initialize advertises): it
	// then says when each ends, and stops one when its session is
	// cancelled.
	SubagentSessions bool
	// Redelete is how long after deleting a session nobody will see again
	// to delete it once more, for an agent that writes a little of it back
	// as it ends; 0 for once.
	Redelete time.Duration
	// OwnTurnQuiet is how long the agent's own turn (its work after a
	// background task ends) may go without an update before it is taken
	// as over, for an agent that sends nothing to end one: opencode 2.4
	// sends no usage report after such a turn (docs/facts/opencode.md).
	// 0: only a usage report ends it.
	OwnTurnQuiet time.Duration
	// ListsFromAny says any of the agent's processes lists every session of
	// its home (session/list ignores cwd), and that starting another one
	// costs: agy 1.5.25 picks up the conversations other processes left
	// unfinished, another chat's running turn included, and calls the
	// model for them (docs/facts/antigravity.md). The Sessions list then
	// asks a chat's running agent, when one is up, rather than start one.
	ListsFromAny bool
	// TellsUnfinished says that after a stop the agent tells its model,
	// with the user's next message, of the background tasks the stop cut
	// short: Claude Code 2.1.334 adds a note that a command or subagent
	// "didn't finish", and an ended task's result is in its history
	// (docs/facts/claude.md). The notice of such tasks says so only then.
	TellsUnfinished bool
	// LateModels says the models it offers may come after its session has
	// opened, as an update of its options: Freehand's bridge lists them
	// with a program that can take longer than the session may wait, and
	// a new opencode process fetches its catalogue meanwhile. A chat
	// started on a model it doesn't offer yet waits for the list.
	LateModels bool
	// SteerAtOnce says a message sent while a turn runs goes to the agent at
	// once rather than at its next tool call's end: it takes one at any time
	// and gives it to the model as soon as it can.
	SteerAtOnce bool
	// Continues says a turn that failed or was cut off goes on with no new
	// message (chats.Continuer).
	Continues bool
	// RewindsInPlace says a rewind goes back within the session, to a message
	// or to a step of the agent's, and can be undone (chats.Rewinder).
	RewindsInPlace bool
	// LimitsInTurn says the agent can be asked for its account's limits
	// while a turn runs, which neither waits for the other (Codex's service
	// answers beside its threads). Else it is asked between turns
	// (chats.LimitsAsker).
	LimitsInTurn bool
	// InitMeta is its _meta beyond ACP in initialize's client capabilities.
	InitMeta Meta
	// SessionMeta is its _meta beyond ACP in session/new, session/load and
	// session/fork.
	SessionMeta Meta
	// UltracodeMeta joins SessionMeta (merged, key by key) in the sessions
	// of a chat with Ultracode on: the agent's standing multi-agent
	// workflows (Claude Code's ultracode). Nil when the agent has none: the
	// chat then has no Ultracode option.
	UltracodeMeta Meta
	// Moves says a chat's session can move to another folder (ADR 0014),
	// one of three ways: the agent's session/fork with the new folder as
	// its cwd finds the session wherever it is (Claude's Go agent in any
	// folder's history, Codex by its id); a bridge's session/fork does
	// it by the agent's own fork into a folder (the Pi bridge by its
	// file, which pi's --fork copies there; the Ante bridge by its id, the
	// fork's saved folder then set to the new one; the Freehand bridge by
	// its folder, which it copies); or the harness moves it
	// itself, outside ACP, and the chat opens the moved session as the
	// harness says (chats.SessionMover: omp's one-shot `omp --fork`).
	Moves bool
	// QuestionTool is the tool the agent puts its questions to the user with,
	// as its calls name it ("AskUserQuestion"): a form that names such a call
	// is shown in its place (Item.QuestionCall). A form of any other call, such
	// as an MCP server's, stands beside it. "" when it has none, or its calls
	// don't name it.
	QuestionTool string
	// OtherSuffix names the free-text "Other" answer the agent's forms put
	// after a question with choices: the field `<question's id><suffix>`,
	// with no choices of its own ("_custom": Claude's `color_custom`). ""
	// when its forms have none.
	OtherSuffix string
	// OtherNotes says how the agent reads that "Other" field's text beside
	// a pick (docs/facts): as an answer of its own, as a note on the pick
	// (on questions taking one choice, or on all of them), or in place of
	// a one-choice question's pick.
	OtherNotes OtherNotes
}

// OtherNotes is how an agent reads a question's "Other" text beside a
// pick (HarnessInfo.OtherNotes).
type OtherNotes int

// How a question's "Other" text is read beside a pick.
const (
	NotesOnNone   OtherNotes = iota // an answer of its own
	NotesOnOne                      // a note on a one-choice question's pick; with several, one more answer
	NotesOnAll                      // a note on the pick of any question with choices
	ReplacesOnOne                   // in place of a one-choice question's pick, which is dropped; with several, one more answer
)

// On says whether the "Other" text of a question of type t is a note on
// its pick.
func (n OtherNotes) On(t FieldType) bool {
	switch n {
	case NotesOnOne:
		return t == Choice
	case NotesOnAll:
		return t == Choice || t == Choices
	case NotesOnNone, ReplacesOnOne:
	}
	return false
}

// Replaces says whether the "Other" text of a question of type t, when
// not blank, takes the place of its pick.
func (n OtherNotes) Replaces(t FieldType) bool {
	return n == ReplacesOnOne && t == Choice
}

// Info is i itself, so a HarnessInfo is a harness.
func (i HarnessInfo) Info() HarnessInfo { return i }

// MovedSession is a session a harness moved to another folder itself
// (chats.SessionMover): its new id, and how the chat opens it there.
type MovedSession struct {
	ID string
	// Replays says the session opens with session/load, which replays its
	// transcript; else with session/resume, which doesn't.
	Replays bool
	// Drop removes what the move made, for a move that fails after it
	// (the moved session wouldn't open); nil when there's nothing to
	// remove.
	Drop func()
}

// AgentRun is what starting an agent takes: its CLI, and the environment
// it starts with.
type AgentRun struct {
	CLI string
	Env []string
}
