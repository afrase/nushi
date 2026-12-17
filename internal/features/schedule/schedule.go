// Package schedule runs the assistant's schedules (ADR 0168): it reads
// the home's schedules/ folder on each tick and at each of the
// assistant's turn ends, sends a prompt schedule's task into the
// assistant's chat when its slot comes, and runs the dream. Its state is
// slots.json and runs.json in <data>/assistant, each written only here. It
// counts time only on ticks, on a Clock a test sets, never with a timer:
// a timer may not count the time a Mac sleeps.
package schedule

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/schedulefile"
)

// Clock is the scheduler's one seam on time.
type Clock struct {
	// Now is the wall clock.
	Now func() time.Time
	// Mono is a monotonic reading, how long since some start: the real
	// one is time.Since(start) on a start that keeps its monotonic
	// reading. It is apart from Now because a test can't build a
	// time.Time whose wall clock jumps while its monotonic reading does
	// not (time.Date has none, and Add moves both). On darwin it stops
	// while the Mac sleeps, which is how a wake is told.
	Mono func() time.Duration
	// Zone is the zone slots are placed in: the daemon's local zone in
	// beta 1.
	Zone func() *time.Location
}

// Home is the assistant's home (internal/features/assistant).
type Home interface {
	// Active is the assistant's chat, while there is one.
	Active() (chatID string, ok bool)
	// Schedules are the files of schedules/ by name ("dream.md"), read
	// now.
	Schedules() (map[string][]byte, error)
	// Before commits the home as "Before <name>", ahead of a run.
	Before(ctx context.Context, name string) error
	// Changed commits the home as "Schedules changed".
	Changed(ctx context.Context) error
	// Write replaces schedules/<file> with data, under the home's lock.
	Write(file string, data []byte) error
	// Remove removes schedules/<file>, under the home's lock; one already
	// gone is no error.
	Remove(file string) error
}

// Chat is the assistant's chat (internal/features/chats).
type Chat interface {
	// PromptScheduled sends a schedule's task into the chat as a turn of
	// its own: at once when the chat is idle, else right after the turn
	// that runs. The channel gets how that turn ended, once, and closes,
	// on every path. While the daemon restarts it refuses (Resting is
	// true then).
	PromptScheduled(ctx context.Context, chatID, name, text string, due time.Time) (<-chan model.ScheduledEnd, error)
	// AddNotice adds a notice item of kind after the chat's last item.
	AddNotice(chatID, kind, text string) error
	// Resting says the daemon is restarting: the chat takes no prompts.
	Resting() bool
}

// Dreamer runs the dream (internal/features/assistant).
type Dreamer interface {
	// Dreamable says there is something to dream: day files past days
	// grew since the last dream, or, with today, today's.
	Dreamable(today bool) bool
	// Dream runs the dream and answers its report. It first waits until
	// Quiet; updated is called on each sign of life from its session.
	Dream(ctx context.Context, today bool, updated func()) (string, error)
	// Quiet says the chat and its focus chat run no turn: what the dream
	// waits for before it starts.
	Quiet() bool
}

// Offers are the assistant's offers (internal/features/assistant): its
// Offers switch, and the missed-run notice in its chat.
type Offers interface {
	// OffersOn says offers are on; off, no missed-run notice is posted.
	OffersOn() bool
	// AddRunOffer posts the missed-run notice of the schedule file named
	// name in chatID, with text and Run now, in place of that file's
	// earlier one.
	AddRunOffer(chatID, file, name, text string) error
}

// Stopper stops a scheduled prompt's turn (internal/features/chats).
type Stopper interface {
	// StopRun stops chatID's turn only while it is the scheduled run of
	// name due at due.
	StopRun(ctx context.Context, chatID, name string, due time.Time) error
}

// dreamFile is the dream's schedule (ADR 0168): the one file run as a
// dream rather than sent as a prompt.
const dreamFile = "dream.md"

// Service is the scheduler.
type Service struct {
	clock   Clock
	home    Home
	chat    Chat
	dreamer Dreamer
	dir     string
	// offers and stopper are given once the parts are wired (UseOffers,
	// UseStopper), under mu: nil until then, as in tests that need
	// neither.
	offers    Offers
	stopper   Stopper
	keepAwake func(why string) (stop func())
	publish   func(model.Event)

	// ctx ends at Close: the calls a turn's end makes, and the dream.
	ctx    context.Context //nolint:containedctx // the service's own lifetime, for work no caller's context covers
	cancel context.CancelFunc

	// step orders what reads the folder, commits and fires: a tick, a
	// turn's end and the app's calls. It is held across that I/O on
	// purpose, so two of them never read the folder or fire one slot
	// twice. Never taken under mu.
	step sync.Mutex
	// save orders the writes of slots.json and runs.json, before mu.
	save  sync.Mutex
	saved saved

	mu     sync.Mutex
	loaded bool
	on     bool
	closed bool
	state  slotsFile
	files  map[string]entry // schedules/ as last read
	runs   []*model.ScheduleRun
	live   map[string]*run // runs not ended, by id
	// refused is the slot each schedule last had refused by a restart,
	// so a restart that waits logs it once.
	refused map[string]time.Time
	// busy says a turn of the chat runs; notices are the changes ticks
	// found during it, for its end.
	busy    bool
	notices []string
	// claims are the slots found on time that wait to fire, by file;
	// retries the failed runs' slots that wait to be tried again.
	claims  map[string]claim
	retries map[string]retry
	// offered are the missed slots a tick or a run's end found, to offer
	// in the chat once mu is let go (offerMissed), by file.
	offered map[string]missOffer
	prev    tickMark
	// settle is when firing may start again after a wake or a start.
	settle time.Time
	// lastRead is when schedules/ was last read, or Start or Turn on, at
	// which no read was yet, on both clocks: an edit a read finds was
	// made after it, while the computer was awake.
	lastRead tickMark
	// wake is the last sleep a tick found; down the time the daemon was
	// not running before this start: why a slot in them was missed.
	wake, down span

	// dreaming is the dream while it runs; held when each prompt
	// schedule's claimed slot first waited for it; dreamTry a failed
	// dream's retries.
	dreaming *run
	held     map[string]time.Time
	dreamTry dreamTry

	// followers are the goroutines that wait for a prompt run's end;
	// dreamers the dream's.
	followers, dreamers sync.WaitGroup
}

// entry is one schedule file as last read.
type entry struct {
	file schedulefile.File
	err  error // why it doesn't read; it never runs then
}

// New returns the scheduler, not ticking: Start or TurnedOn starts it.
// dir is where slots.json and runs.json live. keepAwake, when not nil,
// keeps the computer awake until the stop it answers is called.
func New(c Clock, h Home, chat Chat, d Dreamer, dir string, keepAwake func(why string) (stop func()), publish func(model.Event)) *Service {
	if publish == nil {
		publish = func(model.Event) {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{
		clock: c, home: h, chat: chat, dreamer: d, dir: dir,
		keepAwake: keepAwake, publish: publish,
		ctx: ctx, cancel: cancel,
		files: map[string]entry{}, live: map[string]*run{},
		refused: map[string]time.Time{}, claims: map[string]claim{}, held: map[string]time.Time{},
	}
}

// UseOffers gives the scheduler the assistant's offers.
func (s *Service) UseOffers(o Offers) {
	s.mu.Lock()
	s.offers = o
	s.mu.Unlock()
}

// UseStopper gives the scheduler what stops a scheduled prompt's turn.
func (s *Service) UseStopper(st Stopper) {
	s.mu.Lock()
	s.stopper = st
	s.mu.Unlock()
}

// Start starts the ticks at the daemon's start, with the assistant on.
// Nothing fires for settleFor; a slot that passed while the daemon was
// down is missed.
func (s *Service) Start() error {
	return s.turnOn(false)
}

// TurnedOn starts the ticks once the assistant is turned on. No slot
// before now runs: every schedule's notBefore is now.
func (s *Service) TurnedOn() error {
	return s.turnOn(true)
}

// turnOn loads the state once and starts the ticks; fresh says the
// assistant was just turned on, so no slot of the time it was off runs.
func (s *Service) turnOn(fresh bool) error {
	now, mono := s.now(), s.clock.Mono()
	if err := s.load(); err != nil {
		return err
	}
	var found map[string][]byte
	if fresh {
		var err error
		if found, err = s.home.Schedules(); err != nil {
			slog.Warn("schedules not read at Turn on", "err", err) // the first read takes them as new
		}
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	// No turn runs at Turn on or a daemon's start: a turn's end that came
	// while the scheduler was off, and wasn't followed, must not hold the
	// dream until the next turn.
	s.on, s.prev, s.busy, s.notices = true, tickMark{}, false, nil
	s.lastRead = tickMark{wall: now, mono: mono, ok: true}
	if !fresh {
		s.down = span{from: s.state.LastTick, to: now}
		s.settle = now.Add(settleFor)
	}
	if fresh {
		for file, st := range s.state.Schedules {
			st.NotBefore = now
			s.state.Schedules[file] = st
		}
		if found != nil {
			s.baselineLocked(found, now)
		}
	}
	s.mu.Unlock()
	s.persist()
	return nil
}

// TurnedOff stops the ticks once the assistant is turned off, and a
// running dream. It waits out a tick, a turn's end or an app call in
// flight, which may be past its own check of on: nothing starts after it
// returns, and a dream that one started is stopped too. live says a
// prompt run that was sent hasn't ended, for the caller to stop its turn.
func (s *Service) TurnedOff() (live bool) {
	s.mu.Lock()
	s.on, s.notices, s.busy = false, nil, false
	s.mu.Unlock()
	s.step.Lock()
	s.mu.Lock()
	clear(s.claims)
	clear(s.held)
	for _, r := range s.live {
		live = live || !r.dream
	}
	s.mu.Unlock()
	s.step.Unlock()
	s.stopDream()
	return live
}

// Close stops the scheduler for good, before the chats close: a running
// dream is stopped and waited for, and the time kept as the last tick.
func (s *Service) Close() {
	now := s.now()
	s.mu.Lock()
	keep := s.on && s.loaded
	if keep {
		s.state.LastTick = now
	}
	s.on, s.closed = false, true
	s.mu.Unlock()
	s.cancel()
	s.dreamers.Wait()
	if keep {
		s.persist()
	}
}

// Run steps on each tick until ctx ends. A tick's channel, when not nil,
// is closed once its Step is done, so a test's tick waits on it and
// nothing polls.
func (s *Service) Run(ctx context.Context, ticks <-chan chan struct{}) {
	for {
		select {
		case <-ctx.Done():
			return
		case done := <-ticks:
			s.Step(ctx)
			if done != nil {
				close(done)
			}
		}
	}
}

// Step is one tick: read the folder, then deal with what is due.
func (s *Service) Step(ctx context.Context) {
	s.step.Lock()
	defer s.step.Unlock()
	if !s.ticking() {
		return
	}
	now := s.now()
	s.observe(now)
	s.clampHandled(now)
	s.stalls(now)
	s.keepNotices(s.read(ctx, now))
	s.dream(now) //nolint:contextcheck // the dream outlives the tick: it runs on the service's own context, which Close ends
	s.prompts(ctx, now)
	s.mu.Lock()
	if now.Sub(s.state.LastTick) >= lastTickEvery || now.Before(s.state.LastTick) {
		s.state.LastTick = now
	}
	s.mu.Unlock()
	s.persist()
	s.offerMissed()
}

// lastTickEvery is how often a tick that changed nothing else writes
// slots.json for its lastTick alone: the time the daemon stopped is then
// known to within it after a crash, which only words a missed run's
// reason, at the cost of a disk write a minute.
const lastTickEvery = 5 * time.Minute

// ticking says ticks run: between Start or TurnedOn and TurnedOff.
func (s *Service) ticking() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.on && !s.closed
}

// now is the wall clock with no monotonic reading: every gap the
// scheduler measures is on the wall clock, since darwin's monotonic clock
// stops while the Mac sleeps and a slot is a time on the wall.
func (s *Service) now() time.Time {
	return s.clock.Now().Round(0)
}

// clampHandled moves a handled time later than now back to now: the
// clock was set back, and a slot would otherwise wait until it caught up.
// A slot it frees that was dealt with already never runs again
// (dealtLocked).
func (s *Service) clampHandled(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for file, st := range s.state.Schedules {
		if st.Handled.After(now) {
			slog.Info("schedule handled later than now, clamped", "file", file, "handled", st.Handled)
			st.Handled = now
			s.state.Schedules[file] = st
		}
	}
}

// dealtLocked says runs.json has a row for file's slot at: it fired, was
// missed or skipped, and a clock set back past it must not run it again.
// A slot a restart refused is left for its retry.
func (s *Service) dealtLocked(file string, at time.Time) bool {
	for _, r := range s.runs {
		if r.File == file && r.Due.Equal(at) && r.Outcome != model.OutcomeRefused {
			return true
		}
	}
	return false
}

// due is file's slot to deal with now: the latest at or before now that
// is later than its handled time and not before its notBefore (an edit,
// or the assistant turned on, after the slot).
func due(w schedulefile.When, file string, st slot, now time.Time, loc *time.Location) (time.Time, bool) {
	latest, ok := w.Latest(file, now, loc)
	if !ok || !latest.After(st.Handled) || latest.Before(st.NotBefore) {
		return time.Time{}, false
	}
	return latest, true
}
