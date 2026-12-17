package assistant

import (
	"context"
	"time"

	"github.com/afrase/nushi/internal/gitstore"
	"github.com/afrase/nushi/internal/model"
)

// Chats is what the assistant needs of the chats (chats.Service, through
// the daemon's wiring).
type Chats interface { //nolint:interfacebloat // what the assistant asks of the chats, which the daemon's wiring fills
	// Start makes the assistant's chat on agent in folder, the home.
	Start(ctx context.Context, agent, folder string) (string, error)
	// MarkAssistant marks the chat the assistant's again when its record
	// lost the mark (a downgrade to a release from before it).
	MarkAssistant(chatID string) error
	// AssistantChat is an assistant's chat the chats hold already, and
	// its agent: one a Turn on made but couldn't keep the id of.
	AssistantChat() (chatID, agent string, ok bool)
	// Transcript gives yield the chat's items that want picks, newest
	// first, before the item of id before ("" for the end).
	Transcript(id, before string, want, yield func(model.Item) bool) (model.ChatRecord, error)
	// Roll swaps the chat's agent session for a fresh one now.
	Roll(ctx context.Context, chatID string) error
	// Stop stops the chat's running turn.
	Stop(ctx context.Context, chatID string, takeBack bool) (*model.Message, error)
	// Sleep stops the chat's agent, keeping the chat.
	Sleep(chatID string) error
	// ArchiveSides ends the chat's side chats as their x does: one with
	// messages is kept archived, which a Sleep would throw away.
	ArchiveSides(ctx context.Context, chatID string) error
	// Show shows the assistant's chat in every list, or hides it.
	Show(on bool)
	// RunHidden runs text in a hidden session in the chat's folder.
	RunHidden(ctx context.Context, chatID, text string, updated func()) (string, error)
	// Rehome moves the assistant's chat to folder, its home's place now,
	// with no session: the next prompt opens a fresh one there.
	Rehome(chatID, folder string) error
	// Session is what Nushi keeps of a listed chat, without opening it:
	// The To do tool names the chat an item came from by its title and
	// project.
	Session(id string) (model.ChatRecord, error)
	// AddNotice adds a notice item of kind (a model.Notice* status) with
	// text after the chat's last item.
	AddNotice(chatID, kind, text string) error
	// Projects are the folders of the chats' projects, open or archived,
	// the most recently used first.
	Projects() []string
	// SideNow is the chat's side chat, open or kept (brought back), and
	// its item's note when it is a focus chat; "" for none.
	SideNow(ctx context.Context, chatID string) (id, todo string, err error)
	// OpenFocus opens a focus chat beside the chat for the item of note
	// and text: a fresh session of its agent.
	OpenFocus(ctx context.Context, chatID, note, text string) (string, error)
	// RestoreSide brings an archived side chat back beside its chat.
	RestoreSide(ctx context.Context, id string) (string, error)
	// ArchivedFocus is the chat's newest archived focus chat by note.
	ArchivedFocus(chatID string) map[string]string
	// NoteTodoResult tells the chat's agent, before its next prompt, that
	// a focus chat wrote a result to note.
	NoteTodoResult(chatID, note string) error
	// AddTodoNotice adds what a focus chat did to the chat: a notice of
	// status with text and Open for note.
	AddTodoNotice(chatID, status, text, note string) error
}

// History is the home's git store (gitstore.Store): its commits, and the
// reads the Memory page, Undo, Restore and the missing-home check make.
type History interface {
	Commit(ctx context.Context, msg string) (hash string, changed bool, err error)
	// Head is the last commit and its time; "" for a store with none.
	Head(ctx context.Context) (hash string, when time.Time, err error)
	// When is when commit was committed.
	When(ctx context.Context, commit string) (time.Time, error)
	// Show is path's content at commit; ok is false where it has none.
	Show(ctx context.Context, commit, path string) (data []byte, ok bool, err error)
	// Log is the commits that touched path ("" for any), newest first,
	// limit of them at most.
	Log(ctx context.Context, path string, limit int) ([]string, error)
	// Changes is every file that differs between from and to, with at
	// most maxLines of each one's added and removed lines.
	Changes(ctx context.Context, from, to string, maxLines int) ([]gitstore.Change, error)
	// Lines counts the lines of the files tracked at commit, those under
	// skip left out.
	Lines(ctx context.Context, commit string, skip ...string) (int, error)
	// MergeFile is git merge-file of the three versions; clean is false
	// on a conflict.
	MergeFile(ctx context.Context, ours, base, theirs []byte) (merged []byte, clean bool, err error)
	// Deleted counts the tracked files gone from the home, and those
	// tracked.
	Deleted(ctx context.Context) (deleted, tracked int, err error)
	// RestoreTree writes the home's tracked files as commit holds them,
	// making the home first when it is gone.
	RestoreTree(ctx context.Context, commit string) error
}

// Git is git for the home's history: whether it can run, and the store.
type Git interface {
	// Available says why git can't run, in words the user reads; nil
	// when it can.
	Available(ctx context.Context) error
	// Open opens the store at gitDir for the folder tree, never
	// committing what exclude matches.
	Open(ctx context.Context, gitDir, tree string, exclude []string) (History, error)
}

// Slots is the scheduler, told when the assistant turns on and off.
type Slots interface {
	TurnedOn() error
	// TurnedOff stops the scheduler once what it was doing is done; live
	// says a scheduled prompt it sent hasn't ended.
	TurnedOff() (live bool)
}

// Deps are what the service is built on.
type Deps struct {
	// Dir is the assistant's folder, <data>/assistant, which holds its
	// state and its git store: nothing is written there before the
	// first Turn on.
	Dir string
	// Home is where the home should be (HomeFolder); "" is
	// <Dir>/home. MoveHome moves one from <Dir>/home to it.
	Home string
	// OwnFolder makes ~/.nushi the user's alone where mode bits can't
	// (Windows' access list); nil elsewhere.
	OwnFolder func(dir string) error
	// DataPath is the data folder, kept in the state.
	DataPath string
	Chats    Chats
	Git      Git
	// Switcher moves the chat to another agent kind (agent.go); nil: the
	// agent can't be switched.
	Switcher Switcher
	// Publish sends an event to every client.
	Publish func(model.Event)
	// Now is the wall clock (time.Now when nil), and Zone the zone day
	// files and AGENTS.md read dates in (time.Local when nil).
	Now  func() time.Time
	Zone func() *time.Location
}
