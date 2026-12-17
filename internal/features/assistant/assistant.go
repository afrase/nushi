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
// time), undo.mu (a dream run, an Undo or a chat/ Restore), homeMu
// (the home's files and the git store), saveMu (writing
// assistant.json), then mu (memory) or watchMu (the snapshot RollFirst
// reads, which takes no lock). homeMu is never held across a call
// into the chats, which may call back (PrepareRoll). focus.mu (the
// flow-back's memory) is taken before homeMu, and held across the chats'
// calls that tell the main chat, which never call back into it.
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

// Service is the assistant.
type Service struct {
	dir, dataPath string
	// home is the home in effect (homeFor), which MoveHome sets before
	// anything of the assistant runs; target is where it should be
	// (Deps.Home), and nushi the ~/.nushi that holds target ("" when the
	// home stays in the data folder).
	home          atomic.Pointer[homeIn]
	target, nushi string
	ownFolder     func(string) error
	// hooks are the move's seams, the tests' (move.go).
	hooks moveHooks
	// unclaim lets go of ~/.nushi's lock once claimLocked took it (under
	// homeMu).
	unclaim  func()
	chats    Chats
	switcher Switcher
	git      Git
	publish  func(model.Event)
	now      func() time.Time
	zone     func() *time.Location

	setMu  sync.Mutex // one Turn on or off at a time
	homeMu sync.Mutex // the home lock: its files and the git store
	saveMu sync.Mutex // writing assistant.json (state.go's update)
	mu     sync.Mutex // st, problem, agentProblem, offersProblem, offersKept, slots
	st     state
	// problem is why the last Turn on failed, in plain words.
	problem string
	// agentProblem is why the switch the settings file asked for didn't
	// happen (filewant.go).
	agentProblem string
	// offersProblem is why options.json didn't read at the last check
	// (offers.go); "" when it read.
	offersProblem string
	// offersKept takes a new value of the switch to the settings file
	// (KeepOffersIn); nil for none.
	offersKept func(on bool)
	slots      Slots
	// agentNext is the agent the chat switches to once it is free
	// (filewant.go); "" for none. agentNextSide says it waits on an
	// open side chat.
	agentNext     string
	agentNextSide bool

	// wantMu guards want, settled and saveWant (filewant.go): the
	// settings file's values as given, the want last acted on, and what
	// writes a change into the file. wantPoke wakes RunWanted.
	wantMu   sync.Mutex
	want     want
	settled  want
	saveWant func(on *bool, agent string) error
	wantPoke chan struct{}
	// history is the git store, once opened (under homeMu).
	history History

	// watch is the chat as the events last showed it, read without a
	// lock (RollFirst); watchMu orders its writers.
	watchMu sync.Mutex
	watch   atomic.Pointer[watch]

	// work runs what a turn's end calls for (writing the day files)
	// in order, away from the event hub, which a slow subscriber holds up.
	work *worker

	// undo holds a dream run and an Undo or a chat/ Restore apart (undo.go).
	undo undoing

	// The To do list as the service keeps it in memory (todowrite.go).
	todo todoMemory
	// The items its focus chats work on, as the flow-back last saw them
	// (flowback.go).
	focus focusMemory

	// rollSeen is RollMarks as the last PrepareRoll saw it, before it
	// wrote AGENTS.md, for Rolled; nil when no roll is under way.
	rollSeen atomic.Pointer[int]

	// starting says Turn on is starting the chat, whose session may list
	// Nushi's tools before the state says on (ActivityOn).
	starting atomic.Bool
}

// watch is what the assistant knows of its chat, for RollFirst to read
// without a lock: its id and whether a roll is pending (the state's),
// and from the events it follows, whether it runs a turn, sleeps or has
// a side chat open, and when its last turn ended (on the service's
// clock; zero when none was seen since the daemon started).
type watch struct {
	chat    string
	pending bool
	// now says the pending roll's reason skips the quiet wait
	// (immediate).
	now                bool
	busy, asleep, side bool
	// turn says the chat runs a prompt's turn (promptTurn), for a
	// dream's shared mark: busy is any step on its session too.
	turn    bool
	lastEnd time.Time
	// failed counts the turns in a row that ended TurnFailed after a tool
	// call on session, the agent session the chat's record last showed:
	// the second marks a roll. A failed turn that ran no tool says nothing
	// of the session (the network was down, a sign-in lapsed; one of the
	// user's was rolled and sent again already) and, as any other end,
	// starts the count again, as a new session, a roll's, does.
	failed  int
	session string
	// idle is closed once busy is false: idleNow's answer. A closed one
	// while no turn runs.
	idle chan struct{}
	// focus is the chat's focus chat open now and focusNote its item's
	// note ("" for none); focusBusy says it runs a turn, and focusIdle is
	// closed once it doesn't, as idle is for the chat (focus.go).
	focus, focusNote string
	focusBusy        bool
	focusIdle        chan struct{}
	// sideID is the chat's side chat open now, a focus chat or not (""
	// for none), and sideTurn says it runs a prompt's turn, for a
	// dream's shared mark (shared.go).
	sideID   string
	sideTurn bool
}

// closedIdle is the idle of a watch with no turn running.
var closedIdle = func() chan struct{} {
	c := make(chan struct{})
	close(c)
	return c
}()

// New reads the assistant's state from d.Dir. It writes nothing.
func New(d Deps) (*Service, error) {
	s := &Service{dir: d.Dir, dataPath: d.DataPath, chats: d.Chats, switcher: d.Switcher, git: d.Git, publish: d.Publish, now: d.Now, zone: d.Zone,
		target: d.Home, ownFolder: d.OwnFolder, wantPoke: make(chan struct{}, 1)}
	if s.target == "" {
		s.target = s.path(homeDir)
	}
	if s.target != s.path(homeDir) {
		s.nushi = filepath.Dir(s.target)
	}
	s.home.Store(&homeIn{path: s.target})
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
	s.watch.Store(&watch{chat: st.Chat, pending: st.RollPending != "", now: immediate(st.RollPending), asleep: true, idle: closedIdle, focusIdle: closedIdle})
	s.work = newWorker()
	return s, nil
}

// UseSlots gives the service the scheduler.
func (s *Service) UseSlots(slots Slots) {
	s.mu.Lock()
	s.slots = slots
	s.mu.Unlock()
}

// Start marks the kept chat the assistant's again if its record lost
// the mark, shows it in the lists when the assistant is on, as the
// daemon starts, and writes to chat/ what the last daemon left out (a
// turn a crash cut short, or whose end came after it stopped listening),
// takes the agent from the chat's record after a switch a stop cut short
// (agent.go), and commits a dream the stop cut short (dreamcut.go).
func (s *Service) Start(ctx context.Context) {
	st := s.current()
	s.markChat(st.Chat)
	if s.held() {
		s.chats.Show(st.On) // its chat says why it is paused
		return
	}
	if st.On {
		s.chats.Show(true)
		s.work.add(func() { s.catchUp(st.Chat, "", "", s.now()) })
	}
	s.agentFromChat()
	s.cutAtStart(ctx)
}

// homeChecks runs the home's checks: a missing home put back first
// (recover.go), so no other check reads a home that is gone, then
// SOUL.md's change, a dream cut whose commit failed tried again
// (dreamcut.go), the focus chat's flow-back (focus.go), options.json
// (offers.go) and TODO.md (todocheck.go).
func (s *Service) homeChecks(ctx context.Context) {
	s.checkHome(ctx)
	s.checkSoul()
	s.cutAgain(ctx)
	s.focusFlows(ctx)
	s.checkOffers()
	s.checkTodo(ctx)
}

// Check runs the home's checks while the assistant is on: the daemon
// calls it first in each tick, before the scheduler's step, and each
// turn's end runs them too.
func (s *Service) Check(ctx context.Context) {
	if !s.current().On || s.held() {
		return
	}
	s.homeChecks(ctx)
}

// State is the assistant as it stands.
func (s *Service) State() model.Assistant {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := model.Assistant{On: s.st.On, ChatID: s.st.Chat, Agent: s.st.Agent, Problem: s.problem,
		OffersOff: !offersOn(s.st), OffersProblem: s.offersProblem, AgentNext: s.agentNext,
		AgentNextSideChat: s.agentNextSide, AgentProblem: s.agentProblem}
	if held := s.home.Load().held; held != "" {
		a.Problem = held
	}
	if s.st.On || s.st.Chat != "" {
		a.Home = s.homePath()
	}
	return a
}

// ActivityOn says chats_activity is offered to the agents' chats: while
// the assistant is on, and while Turn on starts its chat, whose agent may
// list its tools as its session starts, before the state says on.
func (s *Service) ActivityOn() bool {
	return s.starting.Load() || s.State().On
}

// Set turns the assistant on, on agent with about as SOUL.md for a home
// made now, or off, written into the settings file first
// (KeepSwitchIn), which refuses it while broken, and put back there as
// the assistant stands when it doesn't take (unsave). A Turn on git
// can't serve, or whose home can't be written, answers the state with
// its Problem and no error.
func (s *Service) Set(ctx context.Context, on bool, agent, about string) (model.Assistant, error) {
	s.setMu.Lock()
	defer s.setMu.Unlock()
	picked := ""
	if on {
		picked = agent
	}
	if err := s.saveFirst(&on, picked); err != nil {
		return s.State(), err
	}
	var err error
	if on {
		err = s.turnOn(ctx, agent, about)
	} else {
		err = s.turnOff(ctx)
	}
	if now := s.State(); now.On != on {
		// Not taken (a refusal, git missing, a home that can't be
		// written): the file says what the assistant is.
		s.unsave(&now.On, now.Agent)
	}
	a := s.State()
	s.publish(model.Event{Assistant: &a})
	return a, err
}

// turnOn makes the home (only its missing files), commits it as
// "Start", starts the chat or takes up the kept one, on its kept agent
// or switched to the one picked now, and shows it.
func (s *Service) turnOn(ctx context.Context, agent, about string) error {
	st := s.current()
	if st.On || s.held() {
		return nil // held: State's Problem says why
	}
	if err := s.git.Available(ctx); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.setProblem(err.Error()) // nothing is written
		return nil
	}
	if st.Chat == "" {
		s.starting.Store(true)
		defer s.starting.Store(false) // past the state's write below
	}
	chat, agent, switchTo, takenUp := s.chatFor(st, agent)
	if agent == "" {
		return errors.New("no agent was picked for the assistant")
	}
	takeUp := st.Chat == "" && s.takingUp()
	if err := s.makeHome(ctx, about, chat == ""); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.setProblem("Can't make the assistant's home: " + err.Error())
		return nil
	}
	if switchTo != "" {
		if err := s.switchAgent(ctx, st, switchTo); err != nil {
			return err // in the app's words, as SetAgent's
		}
		agent = switchTo
	}
	fresh := chat == ""
	if fresh {
		id, err := s.chats.Start(ctx, agent, s.homePath())
		if err != nil {
			return fmt.Errorf("starting the assistant's chat: %w", err)
		}
		chat = id
	}
	if err := s.keepOn(chat, agent, fresh, takenUp); err != nil {
		return err
	}
	s.setProblem("")
	if takeUp {
		s.takeUp(chat)
	}
	s.chats.Show(true)
	if slots := s.scheduler(); slots != nil {
		if err := slots.TurnedOn(); err != nil {
			slog.Warn("the assistant's schedules didn't start", "err", err)
		}
	}
	slog.Info("assistant on", "chat", chat, "agent", agent)
	return nil
}

// chatFor is the chat Turn on takes and its agent: the kept chat, on
// its agent, marked the assistant's again (markChat), with switchTo the
// agent picked now when it is another, which the chat moves to once its
// home is there. With none kept, one the chats hold already (takenUp)
// is taken up as a kept one, its home and its day files as they stand;
// else none, on agent.
func (s *Service) chatFor(st state, agent string) (chat, on, switchTo string, takenUp bool) {
	if st.Chat != "" {
		s.markChat(st.Chat)
		if agent != "" && agent != st.Agent {
			switchTo = agent
		}
		return st.Chat, st.Agent, switchTo, false
	}
	if id, kept, ok := s.chats.AssistantChat(); ok {
		slog.Info("assistant chat taken up", "chat", id)
		return id, kept, "", true
	}
	return "", agent, "", false
}

// keepOn writes the state on, with chat on agent: a fresh chat's from
// the start of chat/ with SOUL.md as it is now, a taken-up one's where
// chat/ stands (takenUpMarks).
func (s *Service) keepOn(chat, agent string, fresh, takenUp bool) error {
	soul, written := "", ""
	var days []dreamDay
	if fresh || takenUp {
		soul, written = s.soulHash(), fromStart
	}
	if takenUp {
		written, days = s.takenUpMarks(chat)
	}
	return s.update(func(st *state) {
		st.On, st.Chat, st.Agent, st.DataPath = true, chat, agent, s.dataPath
		if fresh || takenUp {
			st.SoulHash, st.Written = soul, written
		}
		dreamedAsTheyStand(st, days)
	})
}

// markChat marks the kept chat the assistant's again where its record
// lost the mark: a release from before it saves the whole record
// without, and an unmarked chat fails every dream, never rolls and is
// listed while the assistant is off. "" for no kept chat.
func (s *Service) markChat(chat string) {
	if chat == "" {
		return
	}
	if err := s.chats.MarkAssistant(chat); err != nil {
		slog.Warn("the assistant's chat wasn't marked as its own", "chat", chat, "err", err)
	}
}

// takenUpMarks are where chat/ stands for a chat the chats held already
// (turnOn's takenUp): a chat the last Turn on made before it could keep
// its id (a crash, a failed write), or one whose assistant.json was lost
// since. Written is its newest kept item (lastKept), so the next turn's
// end doesn't write the whole chat to the day files again, and fromStart
// when it has none; "" when the chat can't be read, so only each turn is
// written as it ends. days are the day files as they stand, counted as
// dreamed, so the next dream doesn't take in again what an earlier one
// did.
func (s *Service) takenUpMarks(chat string) (written string, days []dreamDay) {
	written = fromStart
	_, err := s.chats.Transcript(chat, "", func(it model.Item) bool { return it.Kind != model.Notice }, func(it model.Item) bool {
		written = it.ID
		return false
	})
	if err != nil {
		slog.Warn("the taken-up chat wasn't read", "chat", chat, "err", err)
		written = ""
	}
	days, err = s.dreamDays(true)
	if err != nil {
		slog.Warn("the taken-up chat's day files weren't read", "err", err)
	}
	return written, days
}

// dreamedAsTheyStand counts days as dreamed up to their size now.
func dreamedAsTheyStand(st *state, days []dreamDay) {
	for _, d := range days {
		if st.Dreamed == nil {
			st.Dreamed = map[string]int64{}
		}
		st.Dreamed[d.name] = d.to
	}
}

// makeHome puts back a kept chat's home deleted while off, writes the
// home's missing starter files, AGENTS.md for a new chat or when it is
// missing, and commits the home as "Start", under the home lock.
func (s *Service) makeHome(ctx context.Context, about string, fresh bool) error {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	if !fresh {
		if err := s.putBackKeptLocked(ctx); err != nil {
			return err
		}
	}
	if err := s.writeStartersLocked(about); err != nil {
		return err
	}
	// A kept chat's session keeps the AGENTS.md of its last roll: one
	// written now would reach it at its next reopen and repeat the
	// latest talk it has already (ADR 0168). The rules files are
	// written either way, so one that went missing is back.
	if _, err := os.Lstat(filepath.Join(s.homePath(), agentsFile)); fresh || errors.Is(err, fs.ErrNotExist) {
		if err := s.writeAgentsLocked(); err != nil {
			return err
		}
	} else if err := s.writeRulesLocked(); err != nil {
		return err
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
	// Hidden before it stops, so the clients hear nothing of the stop
	// and the sleep (rule 7 of ADR 0168), the stopped turn's notice
	// included. Stop reopens an asleep chat to stop it: only a busy one is
	// stopped. The watch hears of a turn a tick just sent only later:
	// live says it.
	s.chats.Show(false)
	if s.watch.Load().busy || live {
		if _, err := s.chats.Stop(ctx, st.Chat, false); err != nil {
			slog.Warn("the assistant's turn didn't stop", "err", err)
		}
	}
	// Its side or focus chat is archived as its x would, not thrown away
	// with the sleep: it comes back from Archived's Undo or its item.
	if err := s.chats.ArchiveSides(ctx, st.Chat); err != nil {
		slog.Warn("the assistant's side chat wasn't archived", "err", err)
	}
	if err := s.chats.Sleep(st.Chat); err != nil {
		slog.Debug("the assistant's chat didn't sleep", "err", err) // asleep already, as it often is
	}
	if err := s.update(func(st *state) { st.On = false }); err != nil {
		return err
	}
	s.dropNext()
	slog.Info("assistant off", "chat", st.Chat)
	return nil
}

// Follow sees every event (the hub's subscriber): what it says of the
// assistant's chat. A turn's end is written to chat/ and runs the home's
// checks on the worker; the second turn in a row that failed after a
// tool call marks a roll there too.
func (s *Service) Follow(e model.Event) {
	if e.ChatID == "" {
		return
	}
	// The watch's id, read without a lock or a copy of the state: every
	// streamed chunk of every chat passes here.
	if e.ChatID != s.watch.Load().chat {
		s.followSide(e)
		s.followFocus(e)
		return
	}
	switch {
	case e.Status != nil:
		if s.saw(e.Status) {
			s.work.add(s.flowBackAll) // what the focus chat did is told before the turn writes
		}
		if e.Status.Ended != model.NotEnded {
			if s.AgentNext() != "" {
				s.poke() // the chat may be free to switch now
			}
			// The id, not e, goes to the worker: e kept by a closure
			// would be moved to the heap at every event.
			chat, st, ended := e.ChatID, *e.Status, s.now()
			var failedTwice bool
			var focusBusy string
			s.see(func(w *watch) {
				w.lastEnd, focusBusy = ended, w.busyFocus()
				if st.Ended == model.TurnFailed && st.Acted {
					w.failed++
				} else {
					w.failed = 0
				}
				failedTwice = w.failed >= 2
			})
			s.work.add(func() {
				s.sawOwnTurn(focusBusy) // before the check's flow-back, so the turn's own edits aren't told
				if failedTwice {
					s.MarkRoll(rollFailed)
				}
				s.writeTurn(chat, st, ended)
				s.Check(context.Background()) // the worker's job outlives any caller's context
			})
		}
	case e.Usage != nil:
		s.sawUsage(*e.Usage)
	case e.Record != nil:
		if sid := e.Record.SessionID; sid != s.watch.Load().session {
			s.see(func(w *watch) { w.session, w.failed = sid, 0 })
		}
	}
}

// Close runs what the turns' ends left to do, then stops, and lets go of
// ~/.nushi's lock. Calling it again does nothing.
func (s *Service) Close() {
	s.work.close()
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	if s.unclaim != nil {
		s.unclaim()
		s.unclaim = nil
	}
}

// held says the home is held (homeIn): nothing of the assistant runs.
func (s *Service) held() bool { return s.home.Load().held != "" }

// saw keeps what a status of the chat says: busy, asleep, a side chat
// open, and which is its focus chat when it is one. A focus chat holds
// no roll: its session is its own. It says whether a turn started.
func (s *Service) saw(st *model.Status) (started bool) {
	var was, now string
	s.see(func(w *watch) {
		was, started = w.focusNote, st.Busy && !w.busy
		w.busy, w.asleep, w.side = st.Busy, st.Asleep, st.Side != "" && st.SideTodo == ""
		w.turn = promptTurn(st)
		if w.sideID != st.Side {
			w.sideID, w.sideTurn = st.Side, false
		}
		if w.focus, w.focusNote = "", ""; st.SideTodo != "" {
			w.focus, w.focusNote = st.Side, st.SideTodo
		}
		if w.focus == "" {
			w.focusBusy = false
		}
		now = w.focusNote
	})
	if now != was {
		s.work.add(func() { s.refocus(was, now) })
	}
	return started
}

// see changes the snapshot with fn: a new one, so a reader holds a
// whole one. A turn that starts gets an open idle, closed as it ends.
func (s *Service) see(fn func(*watch)) {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	old := s.watch.Load()
	w := *old
	fn(&w)
	w.idle = idleOf(old.busy, w.busy, old.idle)
	w.focusIdle = idleOf(old.focusBusy, w.focusBusy, old.focusIdle)
	s.watch.Store(&w)
	s.sharedIfStarted(old, &w)
}

// idleOf is the idle channel of a watch busy now that was busy before
// with idle: a new open one as a turn starts, the old one closed as it
// ends.
func idleOf(was, busy bool, idle chan struct{}) chan struct{} {
	switch {
	case !was && busy:
		return make(chan struct{})
	case was && !busy:
		close(idle)
		return closedIdle
	}
	return idle
}

// idleNow is closed once the chat runs no turn, as the events show it:
// at once when none runs now.
func (s *Service) idleNow() <-chan struct{} { return s.watch.Load().idle }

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
