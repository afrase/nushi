package model

import "time"

type ItemKind int

const (
	UserMessage ItemKind = iota + 1
	AgentMessage
	ToolCall
	// Permission is the agent asking to run a tool call. Status is "pending"
	// until it is answered ("answered") or the agent stops waiting ("cancelled").
	Permission
	// Question is a form the agent asks the user to fill in (Claude's
	// AskUserQuestion). Text is its message. Status is "pending" until it is
	// "answered", "declined" or "cancelled".
	Question
	// Thought is the agent's thinking, streamed like a message.
	Thought
	// Plan is the agent's plan as a checklist (Plan), updated in place.
	Plan
	// Notice says how a turn ended when it didn't end normally, or an error.
	// Status is the reason, one of the Notice* statuses below.
	Notice
)

// StoppedBySafeguards is the Status of an agent's message whose response
// the model's safeguards stopped (AgentNotice.Stopped): what streamed of
// it before, which the agent drops from its history.
const StoppedBySafeguards = "stopped_by_safeguards"

// The statuses of a Notice, the one list of them (the proto's
// ITEM_KIND_NOTICE comment lists the same). They are wire values: an
// app matches them, so one is never renamed (ADR 0004). Untyped on
// purpose: Item.Status holds tool calls', prompts' and messages' statuses
// too, and a named type would still take a bare literal.
//
// How a turn ended when it didn't end normally: ACP's stop reasons,
// NoticeTurnFailed the agent answering the prompt with an error, and
// NoticeError anything else that went wrong. A failed reopen's reasons
// (one notice, which goes once the chat runs): NoticeReopenFailed,
// NoticeNotReady, NoticeFolderGone, NoticeSessionGone. The marks a merge
// of the transcript's copy and the agent's replay draws: NoticeCompacted,
// NoticeHistoryDiffers. Then the agent working on its own after a
// background task, the chat's branch named or switched, a command the
// daemon ran in the agent's place, a message the user sent taken back to
// edit, the agent's own notice and warning (AgentNotice), and the
// background tasks the agent's last stop cut short, shown as the chat
// reopens (NoticeUnfinished), a schedule the agent added, changed or
// removed during the turn (NoticeSchedule, ADR 0168), a missed slot of
// a schedule offered to run now (NoticeMissedRun: Scheduled is the
// schedule's name, and its one option {ID: the file, Name: "Run now"}),
// the assistant's home found missing and made again
// (NoticeAssistantHome), what a focus chat did with its To do item,
// told in the assistant's main chat (NoticeTodoDone, NoticeTodoWaiting,
// NoticeTodoResult: its one option {ID: the item's note, Name: "Open"}),
// and where the agent sent its model request again (NoticeRetried: text
// "Retried", or "Retried 3 times" for several in one message). Last, what the
// history of an agent in the daemon's process has (HistoryTold): it makes the
// chat shorter now (NoticeCompacting), it did (NoticeSummary: Title says how
// much, Text is what it goes on from), and it went back (NoticeRewound, with
// Rewindable: a rewind to it undoes it).
const (
	NoticeCancelled       = "cancelled"
	NoticeRefusal         = "refusal"
	NoticeMaxTokens       = "max_tokens"
	NoticeMaxTurnRequests = "max_turn_requests"
	NoticeTurnFailed      = "turn_failed"
	NoticeError           = "error"
	NoticeReopenFailed    = "reopen_failed"
	NoticeNotReady        = "not_ready"
	NoticeFolderGone      = "folder_gone"
	NoticeSessionGone     = "session_gone"
	NoticeCompacted       = "compacted"
	NoticeHistoryDiffers  = "history_differs"
	NoticeOwnTurn         = "own_turn"
	NoticeBranchRenamed   = "branch_renamed"
	NoticeBranchSwitched  = "branch_switched"
	NoticeCommand         = "command"
	NoticeTakenBack       = "taken_back"
	NoticeAgent           = "agent_notice"
	NoticeAgentWarning    = "agent_warning"
	NoticeUnfinished      = "tasks_unfinished"
	NoticeSchedule        = "schedule"
	NoticeMissedRun       = "missed_run"
	NoticeAssistantHome   = "assistant_home"
	NoticeTodoDone        = "todo_done"
	NoticeTodoWaiting     = "todo_waiting"
	NoticeTodoResult      = "todo_result"
	NoticeRetried         = "retried"
	NoticeCompacting      = "compacting"
	NoticeSummary         = "summary"
	NoticeRewound         = "rewound"
)

// AgentNotice is a notice of the agent's own that it sends as message
// text (Claude Code's, as agent text to a client without ACP's notices):
// Text without its label; Warning says it warns; Stopped says the model's
// safeguards stopped the response just before it, and the agent goes on;
// Retried says it is the line the agent sends where it tries its model
// request again (Freehand's), shown as a retried mark (NoticeRetried)
// whatever Text says.
type AgentNotice struct {
	Text                      string
	Warning, Stopped, Retried bool
}

// PlanEntry is a step of the agent's plan; Status is ACP's ("pending",
// "in_progress", "completed").
type PlanEntry struct {
	Content, Status string
}

// Item is one entry of a chat's transcript.
type Item struct {
	ID   string // unique in its chat
	Kind ItemKind
	// Text is the message, or a tool call's output as markdown.
	Text string
	// Input is a tool call's input as the agent gave it (rawInput), as
	// indented JSON; RawOutput its result as the agent gave it (rawOutput),
	// as text or indented JSON, kept only while its content shows nothing.
	// Each is cut to about 8 KB.
	Input, RawOutput string
	// LongInput is a command's input, masked as Input is, cut only at
	// 64 KB: what the related worktrees' rule reads (chats' related.go, ADR
	// 0081) when Input was cut, kept only for a subagent's command or one of
	// the chat's own agent's that says worktree; "" otherwise. Not shown.
	LongInput string `json:",omitempty"`
	// CommandDescription is a short, masked hint from an in-process agent.
	// Keep it out of Input: that is the command for copies and worktree matching.
	CommandDescription string `json:",omitempty"`
	// Title, ToolKind and Status describe a tool call, in the agent's words
	// (ToolKind and Status use ACP's values, such as "execute" and "completed").
	Title    string
	ToolKind string
	Status   string
	// Paths are the files a tool call works on, relative to the chat's
	// folder when inside it, and Diffs the edits it makes (Path, Old, New).
	Paths []string
	Diffs []FileChange
	// Plan holds a plan's entries.
	Plan []PlanEntry
	// Options are a permission prompt's choices, and Answer the ID of the one picked.
	Options []Option
	Answer  string
	// Fields are a question's form, in the agent's order.
	Fields []Field
	// QuestionCall is, for a question, the tool call that asks it: the
	// transcript shows the question and not that call.
	QuestionCall string `json:",omitempty"`
	// Images are a message's or a tool call's images.
	Images []Image
	// Parent is the subagent tool call whose subagent made it, if one did.
	Parent string
	// Agent is the subagent's type ("Explore") when the item is a tool call
	// that starts a subagent; Prompt is the task it was given, Model and
	// Effort what it was asked to use ("" when it uses the chat's), and
	// RanModel the model it ran on, once the agent says.
	Agent, Prompt, Model, Effort, RanModel string
	// WorktreePath is the worktree the agent says it gave the subagent, if
	// it says (untrusted: chats' related.go checks it against git's list).
	WorktreePath string `json:",omitempty"`
	// WorksIn is where the main agent's tool call says it works once the
	// call succeeded (the harness's WorkReader): the worktree it entered,
	// or a zero one for its session's folder when it left one; nil for any
	// other call.
	WorksIn *AgentWorktree `json:",omitempty"`
	// AgentID is the agent's id for the subagent, when it can pass it
	// messages; for a call that passes one a message (SubagentMessages.PassesToSubagent in chats),
	// that subagent's.
	AgentID string
	// A message to a subagent is a user message the agent was asked to pass
	// on: ToSubagentName is the subagent's type, and ToSubagent its tool
	// call (Message.To; after a replay, when the agent's id for it is
	// known). ToSubagentState says how it goes: "sending", "relayed" once
	// the agent's call that passes it on (PassedOnBy) completes, "failed"
	// when that call fails or the turn ends without one; "" unknown
	// (replayed). ToSubagentStop says it asked the agent to stop that
	// subagent or background command (ToSubagentName names it), not to pass
	// anything on. Their JSON names, and the state "relayed", are from
	// before the glossary's word (Nushi's copies keep them).
	ToSubagentName  string   `json:"RelayTo"`
	ToSubagent      string   `json:"RelayCall"`
	ToSubagentState string   `json:"RelayState"`
	PassedOnBy      string   `json:"RelayedBy"`
	ToSubagentStop  bool     `json:"RelayStop"`
	Files           []string // a user message's mentioned and attached files (Message.Files)
	// Tool is a tool call's tool, when the agent names it ("Read").
	Tool string
	// MCPServer and MCPTool are, for a call to an MCP server's tool or the
	// ask to make one, the server and the tool, as the agent's harness reads
	// them from its own naming (chats' ToolReader); "" for any other call.
	MCPServer string `json:",omitempty"`
	MCPTool   string `json:",omitempty"`
	// TaskID is the agent's id for the command a tool call left running in
	// the background, when its result says (structured, not its text);
	// InBackground says its input asked for that.
	TaskID       string
	InBackground bool
	// TaskLimit is the longest that command may run, when the agent says it
	// ends by then (a Monitor with a timeout); 0 when nothing says so. Only
	// the daemon has it, for as long as it runs.
	TaskLimit time.Duration `json:"-"`
	// TaskEvents says that command is a watch: each line of its output can
	// start a turn of the agent's own, where any other's end alone does. Only
	// the daemon has it, too.
	TaskEvents bool `json:"-"`
	// Stops is, for a call that stops one of the agent's background tasks
	// (Claude's TaskStop), the task's id: a subagent's AgentID or a
	// background command's BackgroundCommand.ID.
	Stops string
	// ForkAt is, for a user message, the agent's message the conversation
	// before it ends with: where a rewind to it forks the session.
	// Rewindable says a rewind to it can fork there (or it is the first).
	// An agent that goes back in place has no ForkAt, and Rewindable is also
	// for its own messages and calls, to go back to after that step, and for
	// a NoticeRewound, to undo it.
	ForkAt     string
	Rewindable bool
	// TooLong is for a NoticeTurnFailed: the chat may be too long for the
	// model, so that making it shorter without the model may help.
	TooLong bool `json:",omitempty"`
	// Unfinished is for a NoticeRewound: the agent's turn isn't done where the
	// chat now ends, so the agent can go on with it (chats' Continuer).
	Unfinished bool `json:",omitempty"`
	// Steered says a user message was handed into a turn already running
	// (the agent was steered), not the prompt a turn began with. Only
	// Nushi's copy knows it: a replay doesn't say.
	Steered bool `json:",omitzero"`
	// Scheduled is, for a user message a schedule sent (ADR 0168), the
	// schedule's name; "" for any other.
	Scheduled string `json:",omitempty"`
	// FromChat is, for a user message another chat's agent sent (ADR
	// 0170), that chat; with Ended set, the item is the label of a turn
	// the other chat was told ended, with no text. nil for any other.
	FromChat *FromChat `json:",omitempty"`
	// Quiet says the item is part of a scheduled turn that answered only
	// <nushi-quiet/>: the app shows none of it, and find skips it.
	Quiet bool `json:",omitempty"`
	// Compaction says a tool call is the harness's own compaction of the
	// conversation, as its kind reads it: hidden in the assistant's chat.
	Compaction bool `json:",omitempty"`
	// OfMessage says a tool call is no act of the agent's: the user's message
	// before it named what it loaded (a skill by /name), and it is there as soon
	// as the message is.
	OfMessage bool `json:",omitempty"`
	// Sent is when a message was sent: a user message through Nushi, an
	// agent's as it began to arrive, else what the replay (SentMeta, or
	// the harness's own replay meta read by chats' SentReader) or the
	// agent's own files (chats' MessageDater) say. Zero when not known.
	Sent time.Time `json:",omitzero"`
	// Started and Ended are when the daemon saw a tool call start to run
	// (once allowed, when the agent asked permission) and end (Nushi's copy
	// keeps them); zero when it didn't: a call replayed from the agent's
	// history, one denied or still waiting for permission, or one whose end
	// isn't known (its agent was gone when the daemon came back). A call still running at its turn's end
	// takes that end, until one of its own comes.
	Started time.Time `json:",omitzero"`
	Ended   time.Time `json:",omitzero"`
	// Subagent is how the subagent a tool call starts goes.
	Subagent *Subagent
	// Totals is what the agent reported the subagent a tool call started
	// used, once it ended (Claude's totalDurationMs and totalTokens).
	Totals *Totals `json:",omitempty"`
	// Report says the tool call is a subagent's report to its chat: the
	// subagent's result, not one of its steps.
	Report bool
	// BackgroundCommand is the command a tool call left running in the
	// background (its JSON name from before the glossary's word).
	BackgroundCommand *BackgroundCommand `json:"Shell"`
	// Findings is a code review's result, for a tool call that reports one.
	Findings *Findings
	// Workflow is the run a tool call launched (Claude's Workflow), once
	// the daemon follows it; TaskID is then the agent's id for its task.
	Workflow *Workflow `json:",omitempty"`
	// ServerCommand is, for the ask to run Nushi's preview_start tool, the
	// command the named launch file entry runs, as resolved when the ask
	// came, for the card (ADR 0100).
	ServerCommand string `json:",omitempty"`
	// Again is, for a retried mark (NoticeRetried), when the agent tries its
	// model request again, while it waits to; the text then says why.
	Again time.Time `json:",omitzero"`
	// RetriedWhy is, for a retried mark, why the request last went again
	// ("Overloaded"); "" when the agent doesn't say, or before it went.
	RetriedWhy string `json:",omitempty"`
	// Output is a command's output as the agent streams it in its _meta,
	// from which the harness makes Text; only the daemon has it.
	Output string `json:"-"`
}

// BackgroundCommand is a command the agent runs in the background. State is
// "running" while the daemon sees it run, then "done", "failed" or "stopped";
// "started" when its end can't be known (its agent is gone, or it started
// before the chat reopened, and it hasn't said it ended). Started and Ended
// are when the daemon saw that; Output is what it wrote (the end of it),
// End how it ended, in the agent's words ("exited with code 0").
type BackgroundCommand struct {
	ID             string
	State          RunState
	Started, Ended time.Time
	Output, End    string
}

// Process is one of the processes an agent runs: its id, its process
// group's, when it started (with the id, which process it is) and its
// command line (nil when unreadable).
type Process struct {
	Pid, Pgid int
	Started   time.Time
	Args      []string
}

// Findings is a code review's result as the agent reports it (Claude's
// ReportFindings): the effort level the review ran at, if it says, and
// what it found, most severe first.
type Findings struct {
	Level string
	Items []Finding
}

// Finding is one thing a review found: its file (relative to the
// repository) and line (from 1; 0 when not given), a sentence saying what's
// wrong and a short label for it (up to 60 characters, maybe empty), how it
// fails, and, when given, its kind ("correctness"), the verdict of a check
// of it ("CONFIRMED", "PLAUSIBLE") and, after fixes, what came of it
// ("fixed", "skipped", "no_change_needed").
type Finding struct {
	File, Summary, ShortSummary, FailureScenario string
	Line                                         int
	Category, Verdict, Outcome                   string
}

// Subagent is how a subagent goes: State is "running", "done", "failed"
// or "stopped"; Started and Ended are when the daemon saw that (zero when
// it didn't: a replayed chat); Result is what it found, once it ended.
// Said is its state as the agent last said it, for one the agent shows
// as a session of its own (ACP's subagents): "running", "done",
// "stopped", "failed"; "" when it never said. Session is that session,
// through which it can be stopped.
//
// Worked is how long it worked before Working, when it began to work
// again (zero while it waits: for a message, or between the runs a
// message to it starts); the two make its time, which stops while it
// waits. Tokens are those the agent reported it used (Item.Totals), 0
// when not known; Reported says those totals were taken (once: they are
// its first run's).
type Subagent struct {
	State          RunState
	Started, Ended time.Time
	Result         string
	Said           RunState
	Session        string
	Worked         time.Duration `json:",omitzero"`
	Working        time.Time     `json:",omitzero"`
	Tokens         int64         `json:",omitzero"`
	Reported       bool          `json:",omitzero"`
}

// Totals is what an agent reported a subagent used once it ended: how
// long it worked and its tokens.
type Totals struct {
	Duration time.Duration
	Tokens   int64
}

// Image is an image in a message or a tool call's output. Hash is the
// lowercase hex SHA-256 of Data, taken once as the image comes in (or read
// from the transcript copy's file name), so what names an image by it
// (ADR 0099) never reads Data again; "" when not taken. Data is never
// changed in place, so the two stay one. Size is Data's length, Width and
// Height its pixels when its header says (else 0), taken with Hash.
//
// An image of a chat's transcript copy past SmallImage is held as a
// reference (Ref): Hash and Size without Data, its bytes read back from
// the copy only when something needs them (ADR 0105).
type Image struct {
	MimeType      string
	Data          []byte
	Hash          string `json:"-"`
	Size          int64  `json:"-"`
	Width, Height int    `json:"-"`
}

// SmallImage is the largest image always held and sent with its bytes: a
// reference and a call of its own would cost more (ADR 0099, 0105).
const SmallImage = 64 << 10

// Ref says the image is held as a reference: its bytes are in its chat's
// transcript copy, under Hash, not here.
func (img Image) Ref() bool { return img.Data == nil && img.Size > 0 }

// Option is a choice the agent offers. Kind is ACP's hint for a permission
// option, such as "allow_once" or "reject_always".
type Option struct {
	ID, Name, Kind, Description string
	// Preview is Markdown that shows what a question's option means.
	Preview string `json:",omitempty"`
}

// ToConnections is the one option of a NoticeTurnFailed, or of a NoticeError
// for a /compact that didn't begin, that is over a key or an address:
// Settings › Model providers, where that is mended.
func ToConnections() []Option { return []Option{{ID: "connections", Name: "Model providers"}} }

// ToPage is an option of such a notice, or of an OptionNote, that opens a web page
// in the user's browser: name is what its button says.
func ToPage(name, address string) Option { return Option{ID: address, Name: name, Kind: "link"} }

// FieldType is how a question's field is answered.
type FieldType int

const (
	Text    FieldType = iota + 1
	Choice            // one of Options
	Choices           // any of Options
	Number
	Integer
	Boolean
)

// Field is one entry of a question's form. Values holds the answer: one value,
// or several for Choices.
type Field struct {
	ID, Title, Description string
	Type                   FieldType
	Options                []Option
	Required               bool
	Values                 []string
	OtherFor               string // the field this free-text one is the "Other" answer of
	// Note says the agent takes this "Other" field's text, beside a pick of
	// the field it is for, as a note on that pick rather than an answer of
	// its own (HarnessInfo.OtherNotes).
	Note bool `json:",omitempty"`
	// Replaces says the agent takes this "Other" field's text, when not
	// blank, in place of a pick of the field it is for, and drops the pick
	// (HarnessInfo.OtherNotes).
	Replaces bool `json:",omitempty"`
}

// Message is what the user sends: text, the files it mentions or attaches
// (relative to the chat's folder, or absolute for one outside it) and
// images. Uploads are files a device sent whole, which the chat saves and
// adds to Files before anything else. ID names one waiting in a chat's
// queue.
type Message struct {
	ID      string
	Text    string
	Files   []string
	Images  []Image
	Uploads []Upload
	// To is the tool call of a subagent the message is for: the agent is
	// asked to pass it on. ToSubagent is that subagent, once the chat found
	// it.
	To         string
	ToSubagent *ToSubagent
	// FromChat is, for a message another chat's agent sent (ADR 0170),
	// that chat, as its queue entry shows it; nil for the user's.
	FromChat *FromChat
}

// FromChat is the chat a message came from (ADR 0170): its id, and its
// title when the message was sent, the fallback for its live one. Ended
// is, on the label of a turn a chat was told ended (notify), how it
// ended there: "done" or "failed"; "" on a message. Background is then how
// many of the commands it started still ran as it was told.
type FromChat struct {
	ID, Title  string
	Ended      string `json:",omitempty"`
	Background int    `json:",omitempty"`
}

// The ends a FromChat label says.
const (
	ChatEndedDone   = "done"
	ChatEndedFailed = "failed"
)

// Upload is a file sent whole with a message: its name and its bytes.
type Upload struct {
	Name string
	Data []byte
}

// ToSubagent is a subagent a message goes to through the agent: its type
// and the agent's id for it. With Stop, the message asks the agent to stop it, or
// the background command it names (Agent is the command then, AgentID its
// task's id).
type ToSubagent struct {
	Agent, AgentID string
	Stop           bool
}
