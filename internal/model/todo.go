package model

// The assistant's To do list (ADR 0168): TODO.md in its home, which the
// daemon reads and changes one line at a time for the app's To do page.

// The groups of the To do page, in its order.
const (
	TodoNext    = "next"    // open, not waiting, not put off
	TodoWaiting = "waiting" // waiting on someone
	TodoLater   = "later"   // in Someday
	TodoDone    = "done"
)

// TodoList is the list as the To do page shows it.
type TodoList struct {
	// Version is "sha256:<hex>" of TODO.md as read; a change names it.
	Version string
	// Day is the list's day, YYYY-MM-DD: the date, until 04:00 the day
	// before.
	Day string
	// Entries are every item, in the page's order.
	Entries []TodoEntry
	// Problem says why the list can't be read now (the home is held); ""
	// when it reads.
	Problem string
}

// TodoEntry is one item of the list.
type TodoEntry struct {
	// Index is its line in TODO.md from 0, and Line the line as written.
	Index int
	Line  string
	Text  string
	Done  bool
	// Group is one of the Todo* groups.
	Group string
	// Its keys as written (dates YYYY-MM-DD).
	Due, From, Project, Waiting, Note, DoneOn string
	// Someday says it is under "## Someday".
	Someday bool
	// Overdue says its due date is before the day.
	Overdue bool
	// Summary is the first line of prose of its note's body, else of its
	// quote, cut to 160 characters; "" for none.
	Summary string
	// Body is its note's body, the user's Markdown, and Quote the chat's
	// text the note quotes, for an open item; "" for none, for a done
	// item, and with BodyLong, which says its note is over 32 KiB.
	Body, Quote string
	BodyLong    bool
	// BodyVersion is "sha256:<hex>" of its note file as read: a save of
	// the body names it. "" when it has no note to read.
	BodyVersion string
	// FromChat is the project chat it came from (its note's From line),
	// and FromTitle that chat's title as its from key has it.
	FromChat, FromTitle string
	// ProjectFolder is its project resolved to a folder Nushi knows, and
	// ProjectWhy why a chat can't be opened there ("" when it can).
	ProjectFolder, ProjectWhy string
	// FocusChat is its focus chat open beside the assistant's chat, and
	// ArchivedFocus its newest archived one; "" for none.
	FocusChat, ArchivedFocus string
}

// TodoChange is one change to the list, naming its item by the list's
// Version, the item's Index and its Line as listed.
type TodoChange struct {
	Version string
	Index   int
	Line    string
	// Op is what to do ("tick", "edit", "body", ...) and Value its
	// value.
	Op, Value string
	// BodyVersion is, with op body, the item's note's version as listed.
	BodyVersion string
}

// TodoOutcome is what an add or a change did.
type TodoOutcome struct {
	// List is the list after it.
	List TodoList
	// Index is an added item's line; Undo the change's id for an Undo
	// ("" when nothing was written).
	Index int
	Undo  string
	// Duplicate says an open item with the same text was there already:
	// nothing was added, and Index is its line.
	Duplicate bool
	// Changed says the change was refused because its item can't be
	// found as it was: List is the list as it is now.
	Changed bool
	// Refused says why the change was refused, in words the app shows.
	Refused string
}

// TodoFocusAsk asks for an item's focus chat: the item named as a change
// names it (Version, Index, Line), or by its Note alone (a notice's
// Open).
type TodoFocusAsk struct {
	Version string
	Index   int
	Line    string
	Note    string
}

// TodoFocus is the focus chat an ask opened or showed.
type TodoFocus struct {
	// ChatID is the side chat's id.
	ChatID string
	// Picked says it is a fresh one though an archived one was there
	// (its agent can't bring that back): it picks up from the item's
	// notes.
	Picked bool
	// Changed says the item can't be found as it was listed: List is
	// the list as it is now, and nothing opened.
	Changed bool
	List    TodoList
}
