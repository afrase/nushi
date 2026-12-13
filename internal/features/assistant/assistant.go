// Package assistant is the assistant (ADR 0168): one endless chat in its
// own place, turned on and off from Settings, with a home folder Nushi
// keeps under the data folder. It writes the home's starter files and
// keeps them in a git store outside it, builds the home's AGENTS.md
// (Nushi's instructions, the user's SOUL.md, memory, open items and the
// latest talk), writes each turn to the day files of chat/, and says
// when the chat's agent session should roll. The scheduler reads and
// writes the home through it (Active, Schedules, Write, Before, Changed),
// and the dream runs in it (dream.go).
//
// Locks, in the order they are taken: setMu (one Turn on or off at a
// time), homeMu (the home's files and the git store), saveMu (writing
// assistant.json), then mu (memory) or watchMu (the snapshot RollFirst
// reads, which takes no lock). homeMu is never held across a call
// into the chats, which may call back (PrepareRoll).
package assistant

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// Chats is what the assistant needs of the chats (chats.Service, through
// the daemon's wiring).
type Chats interface {
	// Start makes the assistant's chat on agent in folder, the home.
	Start(ctx context.Context, agent, folder string) (string, error)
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
	// Show shows the assistant's chat in every list, or hides it.
	Show(on bool)
	// RunHidden runs text in a hidden session in the chat's folder.
	RunHidden(ctx context.Context, chatID, text string, updated func()) (string, error)
}

// History is the home's git store (gitstore.Store).
type History interface {
	Commit(ctx context.Context, msg string) (hash string, changed bool, err error)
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
	// Dir is the assistant's folder, <data>/assistant: nothing is
	// written there before the first Turn on.
	Dir string
	// DataPath is the data folder, kept in the state.
	DataPath string
	Chats    Chats
	Git      Git
	// Publish sends an event to every client.
	Publish func(model.Event)
	// Now is the wall clock (time.Now when nil), and Zone the zone day
	// files and AGENTS.md read dates in (time.Local when nil).
	Now  func() time.Time
	Zone func() *time.Location
}

// Service is the assistant.
type Service struct {
	dir, dataPath string
	chats         Chats
	git           Git
	publish       func(model.Event)
	now           func() time.Time
	zone          func() *time.Location

	setMu  sync.Mutex // one Turn on or off at a time
	homeMu sync.Mutex // the home lock: its files and the git store
	saveMu sync.Mutex // writing assistant.json (state.go's update)
	mu     sync.Mutex // st, problem, slots
	st     state
	// problem is why the last Turn on failed, in plain words.
	problem string
	slots   Slots
	// history is the git store, once opened (under homeMu).
	history History

	// watch is the chat as the events last showed it, read without a
	// lock (RollFirst); watchMu orders its writers.
	watchMu sync.Mutex
	watch   atomic.Pointer[watch]

	// work runs what a turn's end calls for (writing the day files)
	// in order, away from the event hub, which a slow subscriber holds up.
	work *worker
}

// watch is what the assistant knows of its chat, for RollFirst to read
// without a lock: its id and whether a roll is pending (the state's),
// and from the events it follows, whether it runs a turn, sleeps or has
// a side chat open, and when its last turn ended (on the service's
// clock; zero when none was seen since the daemon started).
type watch struct {
	chat               string
	pending            bool
	busy, asleep, side bool
	lastEnd            time.Time
}

// New reads the assistant's state from d.Dir. It writes nothing.
func New(d Deps) (*Service, error) {
	s := &Service{dir: d.Dir, dataPath: d.DataPath, chats: d.Chats, git: d.Git, publish: d.Publish, now: d.Now, zone: d.Zone}
	if s.now == nil {
		s.now = time.Now
	}
	if s.zone == nil {
		s.zone = func() *time.Location { return time.Local } //nolint:gosmopolitan // the Mac's own zone, as the app shows a message's time
	}
	if s.publish == nil {
		s.publish = func(model.Event) {}
	}
	st, err := readState(s.path(stateFile))
	if err != nil {
		return nil, err
	}
	s.st = st
	// Not opened since the daemon started: asleep.
	s.watch.Store(&watch{chat: st.Chat, pending: st.RollPending != "", asleep: true})
	s.work = newWorker()
	return s, nil
}

// UseSlots gives the service the scheduler.
func (s *Service) UseSlots(slots Slots) {
	s.mu.Lock()
	s.slots = slots
	s.mu.Unlock()
}

// onStart are steps the package's other files add (an init's append),
// which Start runs in order: the dream's recovery from a crash.
var onStart []func(ctx context.Context, s *Service)

// Start shows the assistant's chat in the lists when the assistant is
// on, as the daemon starts, and writes to chat/ what the last daemon
// left out (a turn a crash cut short, or whose end came after it stopped
// listening), then runs onStart's steps.
func (s *Service) Start(ctx context.Context) {
	if st := s.current(); st.On {
		s.chats.Show(true)
		s.work.add(func() { s.catchUp(st.Chat, "", "", s.now()) })
	}
	for _, step := range onStart {
		step(ctx, s)
	}
}

// State is the assistant as it stands.
func (s *Service) State() model.Assistant {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := model.Assistant{On: s.st.On, ChatID: s.st.Chat, Agent: s.st.Agent, Problem: s.problem}
	if s.st.On || s.st.Chat != "" {
		a.Home = s.homePath()
	}
	return a
}

// Set turns the assistant on, on agent with about as SOUL.md for a home
// made now, or off. A Turn on git can't serve, or whose home can't be
// written, answers the state with its Problem and no error.
func (s *Service) Set(ctx context.Context, on bool, agent, about string) (model.Assistant, error) {
	s.setMu.Lock()
	defer s.setMu.Unlock()
	var err error
	if on {
		err = s.turnOn(ctx, agent, about)
	} else {
		err = s.turnOff(ctx)
	}
	a := s.State()
	s.publish(model.Event{Assistant: &a})
	return a, err
}

// turnOn makes the home (only its missing files), commits it as
// "Start", starts the chat or takes up the kept one on its kept agent,
// and shows it.
func (s *Service) turnOn(ctx context.Context, agent, about string) error {
	st := s.current()
	if st.On {
		return nil
	}
	if err := s.git.Available(ctx); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.setProblem(err.Error()) // nothing is written
		return nil
	}
	if st.Chat != "" {
		agent = st.Agent // kept until the agent switch (beta 2)
	}
	if agent == "" {
		return errors.New("no agent was picked for the assistant")
	}
	if err := s.makeHome(ctx, about, st.Chat == ""); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.setProblem("Can't make the assistant's home: " + err.Error())
		return nil
	}
	chat, fresh := st.Chat, false
	if chat == "" {
		// A chat the last Turn on made before it could keep its id (a crash,
		// a failed write) is taken up: one left would be listed for good,
		// and refuse Delete as the assistant's.
		if id, kept, ok := s.chats.AssistantChat(); ok {
			slog.Info("assistant chat taken up", "chat", id)
			chat, agent, fresh = id, kept, true
		} else {
			id, err := s.chats.Start(ctx, agent, s.homePath())
			if err != nil {
				return fmt.Errorf("starting the assistant's chat: %w", err)
			}
			chat, fresh = id, true
		}
	}
	soul := ""
	if fresh {
		soul = s.soulHash()
	}
	if err := s.update(func(st *state) {
		st.On, st.Chat, st.Agent, st.DataPath = true, chat, agent, s.dataPath
		if fresh {
			st.SoulHash, st.Written = soul, fromStart
		}
	}); err != nil {
		return err
	}
	s.setProblem("")
	s.chats.Show(true)
	if slots := s.scheduler(); slots != nil {
		if err := slots.TurnedOn(); err != nil {
			slog.Warn("the assistant's schedules didn't start", "err", err)
		}
	}
	slog.Info("assistant on", "chat", chat, "agent", agent)
	return nil
}

// makeHome writes the home's missing starter files, AGENTS.md for a new
// chat or when it is missing, and commits the home as "Start", under the
// home lock.
func (s *Service) makeHome(ctx context.Context, about string, fresh bool) error {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	if err := s.writeStartersLocked(about); err != nil {
		return err
	}
	// A kept chat's session keeps the AGENTS.md of its last roll: one
	// written now would reach it at its next reopen and repeat the
	// latest talk it has already (ADR 0168).
	if _, err := os.Lstat(filepath.Join(s.homePath(), agentsFile)); fresh || errors.Is(err, fs.ErrNotExist) {
		if err := s.writeAgentsLocked(); err != nil {
			return err
		}
	}
	return s.commitLocked(ctx, "Start")
}

// turnOff stops a running turn, the scheduler and the chat's agent, and
// hides the chat. The home, its chat and the state stay.
func (s *Service) turnOff(ctx context.Context) error {
	st := s.current()
	if !st.On {
		return nil
	}
	// The scheduler first: it waits out a tick in flight, so a prompt that
	// tick sent is stopped below rather than run unseen.
	live := false
	if slots := s.scheduler(); slots != nil {
		live = slots.TurnedOff()
	}
	// Stop reopens an asleep chat to stop it: only a busy one is stopped.
	// The watch hears of a turn a tick just sent only later: live says it.
	if s.watch.Load().busy || live {
		if _, err := s.chats.Stop(ctx, st.Chat, false); err != nil {
			slog.Warn("the assistant's turn didn't stop", "err", err)
		}
	}
	s.chats.Show(false)
	if err := s.chats.Sleep(st.Chat); err != nil {
		slog.Debug("the assistant's chat didn't sleep", "err", err) // asleep already, as it often is
	}
	if err := s.update(func(st *state) { st.On = false }); err != nil {
		return err
	}
	slog.Info("assistant off", "chat", st.Chat)
	return nil
}

// Follow sees every event (the hub's subscriber): what it says of the
// assistant's chat.
func (s *Service) Follow(e model.Event) {
	if e.ChatID == "" || e.ChatID != s.current().Chat {
		return
	}
	switch {
	case e.Status != nil:
		s.saw(e.Status)
		if e.Status.Ended != model.NotEnded {
			st, ended := *e.Status, s.now()
			s.see(func(w *watch) { w.lastEnd = ended })
			s.work.add(func() {
				s.writeTurn(e.ChatID, st, ended)
				if s.current().On {
					s.checkSoul()
				}
			})
		}
	case e.Usage != nil:
		s.sawUsage(*e.Usage)
	}
}

// Close runs what the turns' ends left to do, then stops. Calling it
// again does nothing.
func (s *Service) Close() { s.work.close() }

// saw keeps what a status of the chat says: busy, asleep, a side chat
// open.
func (s *Service) saw(st *model.Status) {
	s.see(func(w *watch) { w.busy, w.asleep, w.side = st.Busy, st.Asleep, st.Side != "" })
}

// see changes the snapshot with fn: a new one, so a reader holds a
// whole one.
func (s *Service) see(fn func(*watch)) {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	w := *s.watch.Load()
	fn(&w)
	s.watch.Store(&w)
}

// setProblem keeps why the last Turn on failed.
func (s *Service) setProblem(p string) {
	s.mu.Lock()
	s.problem = p
	s.mu.Unlock()
}

// scheduler is the scheduler, once given.
func (s *Service) scheduler() Slots {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.slots
}
