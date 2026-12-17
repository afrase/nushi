package daemon

import (
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/api"
	"github.com/afrase/nushi/internal/features/assistant"
	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/features/schedule"
	"github.com/afrase/nushi/internal/gitstore"
	"github.com/afrase/nushi/internal/model"
)

// AssistantLeaves are what the assistant and its scheduler (ADR 0168)
// reach outside the daemon for: the clock, its ticks and keeping the
// computer awake. main's are the system's (cmd/nushid), the e2e tests' a
// clock the test moves (daemontest.Clock).
type AssistantLeaves struct {
	// Now is the wall clock, in the zone Zone gives: the chats write a
	// scheduled prompt's due time without a zone.
	Now func() time.Time
	// Mono is a monotonic reading since some start, which stops while a
	// Mac sleeps: how the scheduler tells a wake (schedule.Clock).
	Mono func() time.Duration
	// Zone is the zone slots and day files are placed in: the system's,
	// read again on each call on the Mac and Linux (localzone), time.Local
	// on Windows.
	Zone func() *time.Location
	// Ticks are the scheduler's ticks until ctx ends, once a minute: a
	// tick's channel, when not nil, is closed once the tick is done.
	Ticks func(ctx context.Context) <-chan chan struct{}
	// KeepAwake keeps the computer awake until the stop it answers is
	// called, for why.
	KeepAwake func(why string) (stop func())
	// UserHome is the user's home folder, which holds the assistant's
	// home at ~/.nushi/assistant (assistant.HomeFolder); "" keeps it in
	// the data folder, as the tests' daemons do.
	UserHome string
	// OwnData says the daemon runs on a data folder of its own
	// (NUSHI_DATA): the home stays inside it, never in ~/.nushi.
	OwnData bool
	// OwnFolder makes ~/.nushi the user's alone where mode bits can't
	// (Windows); nil elsewhere.
	OwnFolder func(dir string) error
}

// assistantParts are the assistant and its scheduler, wired to the chats.
type assistantParts struct {
	svc   *assistant.Service
	sched *schedule.Service
	// stopWanted ends the goroutine that applies the settings file's
	// switch and agent (assistant.RunWanted), and waits for it; nil until
	// start.
	stopWanted func()
}

// newAssistant builds the assistant on <dir>/assistant, its home where
// HomeFolder puts it, and its scheduler beside it, and gives the chats the assistant's say over its chat's
// rolls, which must come before any prompt. The scheduler stops a run
// through the chats and posts a missed run's notice in the assistant's
// chat while its offers are on. It reads only the assistant's state;
// Start starts them.
func newAssistant(dir string, l AssistantLeaves, chatSvc *chats.Service, publish func(model.Event)) (*assistantParts, error) {
	stateDir := filepath.Join(dir, "assistant") // its state and git store; the home is apart
	svc, err := assistant.New(assistant.Deps{Dir: stateDir, Home: assistant.HomeFolder(dir, l.UserHome, l.OwnData), OwnFolder: l.OwnFolder,
		DataPath: dir, Chats: assistantChats{chatSvc}, Git: homeGit{}, Switcher: chatSvc, Publish: publish, Now: l.Now, Zone: l.Zone})
	if err != nil {
		return nil, err
	}
	sched := schedule.New(schedule.Clock{Now: l.Now, Mono: l.Mono, Zone: l.Zone}, svc, chatSvc, svc, stateDir, l.KeepAwake, publish)
	sched.UseOffers(runOffers{svc, chatSvc})
	sched.UseStopper(chatSvc)
	svc.UseSlots(sched)
	chatSvc.UseRolls(svc)
	return &assistantParts{svc: svc, sched: sched}, nil
}

// serve puts the assistant's calls in sv: on and off, its agent and
// offers, its dreams, notes, To do list and focus chats, and its
// schedules with their sheet.
func (a *assistantParts) serve(sv *api.Services) {
	sv.Assistant, sv.AssistantSettings, sv.Dreams, sv.AssistantNotes, sv.AssistantTodo = a.svc, a.svc, a.svc, a.svc, a.svc
	sv.AssistantFocus = a.svc
	sv.Schedules, sv.ScheduleSheet = a.sched, a.sched
}

// activityOn says the agents' chats_activity is offered: while the
// assistant is on, or starting its chat at Turn on. It reads the
// assistant's state under its lock, which no I/O holds, so any
// goroutine may ask.
func (a *assistantParts) activityOn() bool { return a.svc.ActivityOn() }

// start starts the assistant as the daemon starts: its chat shown in
// the lists and a dream cut short by the last daemon's end committed,
// when it is on, then the scheduler's ticks, which do nothing while it
// is off (Turn on starts them then), and what applies the settings
// file's switch and agent. Both end with ctx.
func (a *assistantParts) start(ctx context.Context, ticks <-chan chan struct{}, now func() time.Time) {
	a.svc.Start(ctx)
	if a.svc.State().On {
		if err := a.sched.Start(); err != nil {
			slog.Warn("the assistant's schedules didn't start", "err", err)
		}
	}
	go a.tick(ctx, ticks, now)
	wctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.svc.RunWanted(wctx)
	}()
	a.stopWanted = func() { cancel(); <-done }
}

// tick runs each tick: the home's checks first (SOUL.md's change, a
// missing home), then the scheduler's step, then the assistant's own (a
// roll while its chat is quiet). Each does nothing while it is off.
func (a *assistantParts) tick(ctx context.Context, ticks <-chan chan struct{}, now func() time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case done := <-ticks:
			a.svc.Check(ctx)
			a.sched.Step(ctx)
			a.svc.Tick(ctx, now())
			if done != nil {
				close(done)
			}
		}
	}
}

// close stops what applies the settings file's switch and agent, so no
// Turn on starts as the chats close, then the scheduler: a running dream
// stops, and the time is kept as its last tick.
func (a *assistantParts) close() {
	if a.stopWanted != nil {
		a.stopWanted()
	}
	a.sched.Close()
}

// closed ends the assistant once the chats closed: what their last
// turns' ends left to write in the day files is written first.
func (a *assistantParts) closed() { a.svc.Close() }

// unservedAssistant answers for an assistant that didn't start (its
// state didn't read): off, with why as its Problem, which Settings shows
// on its off page rather than waiting on an answer for good. Turn on
// answers the same; nothing is written.
type unservedAssistant struct{ why string }

// State is the assistant off, saying why it isn't served.
func (u unservedAssistant) State() model.Assistant { return model.Assistant{Problem: u.why} }

// Instructions are none: they show only while the assistant is on.
func (unservedAssistant) Instructions() string { return "" }

// Set turns nothing on or off: it answers the state, with why.
func (u unservedAssistant) Set(context.Context, bool, string, string) (model.Assistant, error) {
	return u.State(), nil
}

// assistantChats are the chats as the assistant uses them: its chat
// started in its home as the assistant's, and shown in the lists or
// hidden.
type assistantChats struct{ *chats.Service }

// Start starts the assistant's chat on agent in folder, its home.
func (c assistantChats) Start(ctx context.Context, agent, folder string) (string, error) {
	return c.StartOn(ctx, agent, folder, chats.StartOptions{Assistant: true})
}

// Show shows the assistant's chat in every list while it is on.
func (c assistantChats) Show(on bool) { c.ShowAssistant(on) }

// Projects are the folders of the chats' projects, open or archived, the
// most recently used first: the assistant's chat, side chats and
// scratch chats left out.
func (c assistantChats) Projects() []string {
	list, err := c.List()
	if err != nil {
		slog.Debug("some chats didn't read for the To do list's projects", "err", err)
	}
	list = slices.DeleteFunc(list, func(r model.ChatRecord) bool { return r.Assistant || r.SideOf != nil || r.Scratch })
	used := func(r model.ChatRecord) time.Time {
		if r.Updated.IsZero() {
			return r.Created
		}
		return r.Updated
	}
	slices.SortStableFunc(list, func(a, b model.ChatRecord) int { return used(b).Compare(used(a)) })
	var folders []string
	for _, r := range list {
		if f := r.ProjectFolder(); f != "" && !slices.Contains(folders, f) {
			folders = append(folders, f)
		}
	}
	return folders
}

// runOffers are the scheduler's offers: the assistant's Offers switch,
// and the missed-run notice the chats post in its chat.
type runOffers struct {
	asst  *assistant.Service
	chats *chats.Service
}

// OffersOn says the assistant's offers are on (schedule.Offers).
func (o runOffers) OffersOn() bool { return o.asst.OffersOn() }

// AddRunOffer posts the missed-run notice of file in chatID (schedule.Offers).
func (o runOffers) AddRunOffer(chatID, file, name, text string) error {
	return o.chats.AddRunOffer(chatID, file, name, text)
}

// homeGit is git for the assistant's home: its own store outside the
// home (gitstore), with none of the user's git setup.
type homeGit struct{}

func (homeGit) Available(ctx context.Context) error { return gitstore.Available(ctx) }

func (homeGit) Open(ctx context.Context, gitDir, tree string, exclude []string) (assistant.History, error) {
	st, err := gitstore.Open(ctx, gitDir, tree, exclude)
	if err != nil {
		return nil, err // not a nil *Store in the interface
	}
	return st, nil
}
