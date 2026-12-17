package assistant

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/gitstore"
	"github.com/afrase/nushi/internal/model"
)

// fakeChats is the chats: it records what was asked of it, and its
// transcript is items, oldest first.
type fakeChats struct {
	mu       sync.Mutex
	started  []string // agent and folder, joined by a space
	stopped  []string
	slept    []string
	rolled   []string
	shown    []bool
	notices  []string // "kind text"
	items    []model.Item
	read     int // Transcript calls
	nextID   string
	startErr error
	starting func() // run by Start before it answers, nil for nothing
	rollFn   func(chatID string) error
	// kept is an assistant's chat the chats hold already, on keptAgent.
	kept, keptAgent string
	// folder is the chat's record's folder (set at Start), session its
	// agent session, and earlier the sessions Rehome kept.
	folder, session string
	earlier         []model.AgentSession
	rehomed         []string
	// projects are Projects' answer.
	projects []string
	// side is the chat's open side chat and sideTodo its item's note;
	// archived its archived focus chats by note, restoreErr what
	// RestoreSide fails with; focusN numbers the focus chats it opens.
	side, sideTodo string
	archived       map[string]string
	restoreErr     error
	focusN         int
	// told are NoteTodoResult's notes, todoNotices AddTodoNotice's
	// ("<status>|<text>|<note>").
	told, todoNotices []string
	// marked are the chats MarkAssistant was asked to mark.
	marked []string
	// records are other chats' records, by id, for Session.
	records map[string]model.ChatRecord
}

func (f *fakeChats) Projects() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.projects)
}

func (f *fakeChats) Session(id string) (model.ChatRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r, ok := f.records[id]; ok {
		return r, nil
	}
	if f.records != nil {
		return model.ChatRecord{}, errors.New("no such chat")
	}
	return model.ChatRecord{Assistant: true, Folder: f.folder, SessionID: f.session, Earlier: slices.Clone(f.earlier)}, nil
}

func (f *fakeChats) Rehome(_, folder string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if filepath.Clean(f.folder) == filepath.Clean(folder) {
		return nil
	}
	if f.session != "" {
		f.earlier = append(f.earlier, model.AgentSession{ID: f.session, Folder: f.folder})
	}
	f.folder, f.session = folder, ""
	f.rehomed = append(f.rehomed, folder)
	return nil
}

func (f *fakeChats) MarkAssistant(chatID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.marked = append(f.marked, chatID)
	return nil
}

func (f *fakeChats) AssistantChat() (string, string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.kept, f.keptAgent, f.kept != ""
}

func (f *fakeChats) Start(_ context.Context, agent, folder string) (string, error) {
	if f.starting != nil {
		f.starting()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return "", f.startErr
	}
	f.started = append(f.started, agent+" "+folder)
	f.folder = folder
	return f.nextID, nil
}

func (f *fakeChats) Transcript(_, before string, want, yield func(model.Item) bool) (model.ChatRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.read++
	end := len(f.items)
	if before != "" {
		end = max(0, slices.IndexFunc(f.items, func(it model.Item) bool { return it.ID == before }))
	}
	for _, it := range slices.Backward(f.items[:end]) {
		if want(it) && !yield(it) {
			break
		}
	}
	return model.ChatRecord{Assistant: true, Folder: f.folder, SessionID: f.session, Earlier: slices.Clone(f.earlier)}, nil
}

func (f *fakeChats) Roll(_ context.Context, chatID string) error {
	f.mu.Lock()
	f.rolled = append(f.rolled, chatID)
	fn := f.rollFn
	f.mu.Unlock()
	if fn != nil {
		return fn(chatID)
	}
	return nil
}

func (f *fakeChats) Stop(_ context.Context, chatID string, _ bool) (*model.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = append(f.stopped, chatID)
	return nil, nil //nolint:nilnil // as chats' Stop with nothing taken back
}

func (f *fakeChats) Sleep(chatID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.slept = append(f.slept, chatID)
	return nil
}

func (f *fakeChats) ArchiveSides(context.Context, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.side, f.sideTodo = "", ""
	return nil
}

func (f *fakeChats) Show(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shown = append(f.shown, on)
}

func (f *fakeChats) RunHidden(context.Context, string, string, func()) (string, error) {
	return "", errors.ErrUnsupported
}

func (f *fakeChats) AddNotice(_, kind, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.notices = append(f.notices, kind+" "+text)
	f.items = append(f.items, model.Item{ID: "notice-" + strconv.Itoa(len(f.items)), Kind: model.Notice, Status: kind, Text: text})
	return nil
}

// fakeGit is git: missing when gone, and a store that records its
// commits' messages.
type fakeGit struct {
	mu      sync.Mutex
	gone    error
	opened  []string // the stores' folders
	exclude []string
	commits []string
}

func (g *fakeGit) Available(context.Context) error { return g.gone }

func (g *fakeGit) Open(_ context.Context, gitDir, _ string, exclude []string) (History, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := os.MkdirAll(gitDir, 0o700); err != nil { // as a store's Open makes its folder
		return nil, err
	}
	g.opened, g.exclude = append(g.opened, gitDir), exclude
	return g, nil
}

func (g *fakeGit) Commit(_ context.Context, msg string) (string, bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.commits = append(g.commits, msg)
	return "c1", true, nil
}

// The store's reads: an empty store, for tests that need none; a
// package's tests of them run on a real one (gitstore.Open).

func (g *fakeGit) Head(context.Context) (string, time.Time, error) { return "", time.Time{}, nil }

func (g *fakeGit) Show(context.Context, string, string) ([]byte, bool, error) { return nil, false, nil }

func (g *fakeGit) Log(context.Context, string, int) ([]string, error) { return nil, nil }

func (g *fakeGit) Changes(context.Context, string, string, int) ([]gitstore.Change, error) {
	return nil, nil
}

func (g *fakeGit) Lines(context.Context, string, ...string) (int, error) { return 0, nil }

func (g *fakeGit) MergeFile(_ context.Context, ours, _, _ []byte) ([]byte, bool, error) {
	return ours, true, nil
}

func (g *fakeGit) Deleted(context.Context) (int, int, error) { return 0, 0, nil }

func (g *fakeGit) RestoreTree(context.Context, string) error { return nil }

func (g *fakeGit) messages() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.commits)
}

// fakeSlots is the scheduler: it counts Turn on and off.
type fakeSlots struct {
	mu      sync.Mutex
	on, off int
	live    bool // TurnedOff's answer: a prompt it sent still runs
}

func (f *fakeSlots) TurnedOn() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.on++
	return nil
}

func (f *fakeSlots) TurnedOff() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.off++
	return f.live
}

// clock is a fake wall clock a test moves.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// zone is the fixed zone the tests' dates are read in.
var zone = time.FixedZone("Test", 9*3600)

// rig is a service on fakes in a temp folder, with what it published.
type rig struct {
	s      *Service
	dir    string
	chats  *fakeChats
	git    *fakeGit
	slots  *fakeSlots
	clock  *clock
	mu     sync.Mutex
	events []model.Event
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{dir: filepath.Join(t.TempDir(), "assistant"), chats: &fakeChats{nextID: "chat-a1"}, git: &fakeGit{}, slots: &fakeSlots{},
		clock: &clock{t: time.Date(2026, 12, 14, 9, 0, 0, 0, zone)}}
	r.open(t)
	return r
}

// open makes the rig's service again on its folder, as a daemon start
// does.
func (r *rig) open(t *testing.T) {
	t.Helper()
	s, err := New(Deps{Dir: r.dir, DataPath: "/data", Chats: r.chats, Git: r.git, Now: r.clock.now,
		Zone:    func() *time.Location { return zone },
		Publish: func(e model.Event) { r.mu.Lock(); r.events = append(r.events, e); r.mu.Unlock() }})
	if err != nil {
		t.Fatal(err)
	}
	s.UseSlots(r.slots)
	t.Cleanup(s.Close)
	r.s = s
}

// on turns the assistant on, failing the test on an error.
func (r *rig) on(t *testing.T, about string) model.Assistant {
	t.Helper()
	a, err := r.s.Set(t.Context(), true, "claude", about)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// ended sends the service the end of the turn from first to last of
// the rig's chat, and waits until it is written.
func (r *rig) ended(first, last string, quiet bool) {
	r.s.Follow(model.Event{ChatID: "chat-a1", Status: &model.Status{Ended: model.TurnDone, TurnFirst: first, TurnLast: last, Quiet: quiet}})
	r.s.work.settle()
}

// say puts items at the end of the rig's chat.
func (r *rig) say(items ...model.Item) {
	r.chats.mu.Lock()
	defer r.chats.mu.Unlock()
	r.chats.items = append(r.chats.items, items...)
}

func (f *fakeChats) SideNow(context.Context, string) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.side, f.sideTodo, nil
}

func (f *fakeChats) OpenFocus(_ context.Context, _, note, _ string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.side != "" {
		return "", errors.New("the chat has another side chat open")
	}
	f.focusN++
	f.side, f.sideTodo = fmt.Sprintf("focus-%d", f.focusN), note
	return f.side, nil
}

func (f *fakeChats) RestoreSide(_ context.Context, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.restoreErr != nil {
		return "", f.restoreErr
	}
	for note, a := range f.archived {
		if a == id {
			delete(f.archived, note)
			f.side, f.sideTodo = "back-"+id, note
			return f.side, nil
		}
	}
	return "", errors.New("no such archived chat")
}

func (f *fakeChats) ArchivedFocus(string) map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.archived)
}

func (f *fakeChats) NoteTodoResult(_, note string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.told = append(f.told, note)
	return nil
}

func (f *fakeChats) AddTodoNotice(_, status, text, note string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.todoNotices = append(f.todoNotices, status+"|"+text+"|"+note)
	return nil
}
