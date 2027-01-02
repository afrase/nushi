package model

// Event is a change to one chat, or, with ChatID "", to remote access,
// the update check, the assistant or account limits. Exactly one of Record, Item, Status,
// Config, Commands, Removed, Usage, Queue, Cut, Dropped, Terminals,
// Remote, Update, Show, Servers, Assistant, SchedulesChanged,
// TodoChanged and LimitsChanged is set.
type Event struct {
	ChatID string
	// Seq numbers the chat's events from 1; a Chat snapshot says which
	// events it already includes.
	Seq    int64
	Record *ChatRecord // the chat was opened, or its title or mode changed
	Item   *Item
	// Append means Item.Text continues the item's text rather than replacing it.
	Append bool
	// WorkflowEnded says Item is a workflow the chat's agent ran that the
	// daemon saw end just now: done, failed or stopped. Only that one
	// event says so, never a replay or a reload, so it notifies once
	// (ADR 0141).
	WorkflowEnded bool
	// Index is the item's place in the chat (not with Append).
	Index  int
	Status *Status
	// Config is the chat's whole set of config options.
	Config []ConfigOption
	// Commands, when not nil, are the agent's slash commands, all of them.
	Commands []Command
	Removed  bool   // the chat was removed
	Usage    *Usage // the chat's usage, all of it
	// Queue, when not nil, is every message waiting for the agent.
	Queue *[]Message
	// Cut is the item the transcript was cut back before: it and every
	// item after it are gone.
	Cut string
	// Dropped is an item that's gone (a message the agent never got); the
	// rest stay.
	Dropped string
	// Terminals, when not nil, are the chat's terminals, all of them. These
	// events aren't numbered (Seq is 0).
	Terminals *[]Terminal
	// Related, when not nil, are the chat's related worktrees, all of them.
	// These events aren't numbered (Seq is 0).
	Related *[]RelatedWorktree
	// Show is a file the chat's agent asked to show in the preview pane
	// (its show tool, ADR 0068), as the agent named it. These events aren't
	// numbered (Seq is 0).
	Show string
	// ShowURL is a page the chat's agent asked to show in a browser tab:
	// its show tool's url, or a dev server it started once that answers
	// (ADR 0100); loopback http or https only. Not numbered either.
	ShowURL string
	// Servers is a folder whose dev servers changed (ADR 0098): one
	// started, answered, failed or ended; ChatID is "".
	Servers string
	// Remote, when not nil, is remote access as it stands; ChatID is "".
	Remote *Remote
	// Update, when not nil, is what the check for a newer release found,
	// as it stands; ChatID is "".
	Update *Update
	// Assistant, when not nil, is the assistant as it stands, once it
	// changed (turned on or off, its agent, a problem); ChatID is "".
	Assistant *Assistant
	// SchedulesChanged says the assistant's schedules or their runs
	// changed: a client that shows them lists them again; ChatID is "".
	SchedulesChanged bool
	// TodoChanged says the assistant's To do list changed: a client that
	// shows it lists it again; ChatID is "".
	TodoChanged bool
	// LimitsChanged says what is known of the agents' account limits
	// changed, or an ask for them ended: a client that shows them reads
	// them again (ADR 0183); ChatID is "".
	LimitsChanged bool
}

// Terminal is a shell the user runs beside a chat, in the daemon.
type Terminal struct {
	ID, ChatID string
	Folder     string // where it started
	Name       string // the name the user gave it, if any
	Shell      string // the shell's name, such as "zsh"
	// Program is the foreground program's command line while it isn't the
	// shell.
	Program  string
	Exited   bool
	ExitCode int // -1: killed by a signal
	// Command is what it runs, for one opened to run a command: it ends
	// when the command does. "" for a shell.
	Command string
}

// TerminalOutput is a piece of a terminal's output and its place: places
// count every byte the terminal has printed since it started, so the
// kept output's trim never moves one.
type TerminalOutput struct {
	At   int64 // the place of Data's first byte
	Data []byte
	// Cleared is the place of the terminal's clear (ClearTerminal), on an
	// attach's first piece; -1 on later pieces and when it has none.
	Cleared int64
}

// Usage is the chat’s latest usage, kept with its last turn.
type Usage struct {
	// Context tokens in use, and the context window's size.
	Used, Size int64
	// The session's cost so far.
	Cost     float64
	Estimate *float64 `json:",omitempty"` // USD estimate for requests with no reported cost
	Currency string
	// The last turn's tokens.
	Input, Output, CachedRead, CachedWrite int64
}

// ContextUsage is what the agent says fills its context: its answer as
// markdown, and the categories read from it (none when they couldn't be).
type ContextUsage struct {
	Markdown   string
	Categories []ContextCategory
	// Lists are what the agent lists beside its categories (the MCP tools,
	// skills, memory files it loaded…), in its order.
	Lists []ContextList
	// AutoCompact is when the agent compacts on its own, as it said; nil
	// when it didn't.
	AutoCompact *AutoCompact
}

// AutoCompact is the window an agent compacts its context at on its own,
// as its answer about the context says it (Claude's get_context_usage).
type AutoCompact struct {
	// Enabled is false when auto-compact is off.
	Enabled bool
	// Window is the size it compacts at now.
	Window int64
	// Auto says the window is the agent's own pick for the model, not
	// one the user set.
	Auto bool
	// AutoWindow is the window the agent's own pick gives the model; 0
	// when it didn't say.
	AutoWindow int64
	// Limit is the model's whole window, when the answer shows it (the
	// window when the agent picks it from the model alone); 0 when not.
	Limit int64
	// FixedBy names what holds the window that a choice can't change
	// ("env": an environment variable); "" when a choice can.
	FixedBy string
}

// ContextList is one of the lists beside the categories: "MCP tools" and
// a row for each.
type ContextList struct {
	Name string
	Rows []ContextRow
}

// ContextRow is one thing in a ContextList and its tokens.
type ContextRow struct {
	Name   string
	Tokens int64
}

// ContextCategory is one kind of thing in the context: "Messages", 15,900
// tokens, 1.6%.
type ContextCategory struct {
	Name    string
	Tokens  int64
	Percent float64
	Kind    string // "free" for free space, "deferred" for what loads on demand, else ""
	// Part is which part of the context it is, as the agent's harness
	// reads it: PartMessages, PartBuffer or "".
	Part string
}

// The parts of the context a category can be (ContextCategory.Part).
const (
	PartMessages = "messages" // the conversation
	PartBuffer   = "buffer"   // the room the agent keeps to compact into
)

// Command is a slash command the agent offers.
type Command struct {
	Name, Description, Hint string
}

// OptionCommand is a prompt that is one of the agent's slash commands which
// Nushi runs itself by setting one of the chat's options, as its menu does:
// the option of Category to Value, with the notice Set, then Prompt sent as
// the message, unless it is "". When the option has Value already, Prompt
// goes alone, or with none the chat gets the notice Already.
type OptionCommand struct {
	Category, Value, Prompt string
	Set, Already            string
}

// ConfigOption is one of the agent's session settings (mode, model, ...).
// Category is ACP's ("mode", "model", "thought_level", ...); Type is
// "select" or "boolean", whose Current is "true" or "false". Pending is
// the value a change waits to set once the chat can take it (a turn or
// the agent's other work running; ADR 0060), "" when none waits.
type ConfigOption struct {
	ID, Name, Description, Category, Type, Current string
	Pending                                        string
	Values                                         []ConfigValue
	Note                                           OptionNote
	// Assumed says Current was set and the agent hasn't listed its options
	// since, so those that depend on it may still be as they were before.
	Assumed bool
}

// OptionNote is a line for an option's menu on the values it has now, as that
// nobody has confirmed them, and More about it. Empty for none. Page is one that goes
// with it (ToPage), if any.
type OptionNote struct {
	Text string `json:"text"`
	More string `json:"more,omitempty"`
	Page Option `json:"page,omitzero"`
}

// ConfigValue is one value of a select option; Group names its group, if any.
type ConfigValue struct {
	Value, Name, Description, Group string
	Default                         bool // the agent's "use the default" choice
}
