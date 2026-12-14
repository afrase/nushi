package model

// The assistant's To do list (ADR 0168): TODO.md in its home, which the
// daemon reads and changes one line at a time for the app's To do page.

// The groups of the To do page, in its order.
const (
	TodoToday   = "today"   // one of the day's three picks
	TodoNext    = "next"    // open, not waiting, not put off
	TodoWaiting = "waiting" // waiting on someone
	TodoLater   = "later"   // snoozed past the day, or in Someday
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
	// Question is the day's stale question; nil for none.
	Question *TodoQuestion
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
	Due, From, Project, Today, Step, Waiting, Snooze, Note, Asked, DoneOn string
	// Someday says it is under "## Someday".
	Someday bool
	// Overdue says its due date is before the day.
	Overdue bool
	// Result is its note's newest Result line's text, and ResultOn that
	// line's date; "" for none.
	Result, ResultOn string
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

// TodoQuestion is the day's stale question: an item that has waited
// long, asked about once.
type TodoQuestion struct {
	Index int
	Line  string
	Text  string
	// Since is its from date, and Due its due date.
	Since, Due string
	// Words are the question as the page shows it.
	Words string
}

// TodoChange is one change to the list, naming its item by the list's
// Version, the item's Index and its Line as listed.
type TodoChange struct {
	Version string
	Index   int
	Line    string
	// Op is what to do ("tick", "edit", "snooze", ...) and Value its
	// value.
	Op, Value string
	// Question says the change answers the day's stale question.
	Question bool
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
// Open); Do starts it on the item.
type TodoFocusAsk struct {
	Version string
	Index   int
	Line    string
	Note    string
	Do      bool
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
