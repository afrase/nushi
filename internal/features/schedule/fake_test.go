package schedule

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// zone is the tests' zone: fixed, so no daylight saving moves a slot.
var zone = time.FixedZone("Test", 9*3600)

// at is a time on 2026-12-14 (a Monday) in zone.
func at(hour, minute int) time.Time {
	return time.Date(2026, 12, 14, hour, minute, 0, 0, zone)
}

// fakeClock is a wall clock and a monotonic one a test moves: together
// while the computer is awake, the wall alone while it sleeps; and the
// computer's zone, zone unless a test moves it (travel).
type fakeClock struct {
	mu   sync.Mutex
	wall time.Time
	mono time.Duration
	loc  atomic.Pointer[time.Location]
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.wall
}

func (c *fakeClock) Mono() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mono
}

// pass moves both clocks: time passing while awake.
func (c *fakeClock) pass(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.wall = c.wall.Add(d)
	c.mono += d
}

// sleep moves the wall clock alone: the computer slept.
func (c *fakeClock) sleep(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.wall = c.wall.Add(d)
}

// travel sets the computer's zone, as a trip or a change in System
// Settings does.
func (c *fakeClock) travel(loc *time.Location) {
	c.loc.Store(loc)
}

func (c *fakeClock) clock() Clock {
	return Clock{Now: c.Now, Mono: c.Mono, Zone: func() *time.Location {
		if loc := c.loc.Load(); loc != nil {
			return loc
		}
		return zone
	}}
}

// fakeHome is a home whose schedules/ is a map.
type fakeHome struct {
	mu      sync.Mutex
	chat    string
	files   map[string]string
	commits []string // "Schedules changed", "Before <name>"
	// hold, when set, holds Before until it is closed, after saying so on
	// held.
	hold, held chan struct{}
}

func (h *fakeHome) Active() (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.chat, h.chat != ""
}

func (h *fakeHome) Schedules() (map[string][]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string][]byte, len(h.files))
	for k, v := range h.files {
		out[k] = []byte(v)
	}
	return out, nil
}

func (h *fakeHome) Before(_ context.Context, name string) error {
	h.mu.Lock()
	hold, held := h.hold, h.held
	h.mu.Unlock()
	if hold != nil {
		held <- struct{}{}
		<-hold
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.commits = append(h.commits, "Before "+name)
	return nil
}

func (h *fakeHome) Changed(context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.commits = append(h.commits, "Schedules changed")
	return nil
}

func (h *fakeHome) Write(file string, data []byte) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.files[file] = string(data)
	return nil
}

func (h *fakeHome) Remove(file string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.files, file)
	return nil
}

func (h *fakeHome) put(file, text string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.files[file] = text
}

func (h *fakeHome) remove(file string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.files, file)
}

func (h *fakeHome) committed() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.commits...)
}

// prompt is one PromptScheduled call.
type prompt struct {
	chatID, name, text string
	due                time.Time
	end                chan model.ScheduledEnd
}

// fakeChat is the assistant's chat: each scheduled prompt waits for the
// test to end it.
type fakeChat struct {
	mu      sync.Mutex
	prompts []*prompt
	notices []string
	resting bool
	refuse  error // PromptScheduled's error, when set
	// restOnRefuse makes a refused prompt start the rest, as a restart
	// that decided between Resting and the send.
	restOnRefuse bool
}

func (c *fakeChat) PromptScheduled(_ context.Context, chatID, name, text string, due time.Time) (<-chan model.ScheduledEnd, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.refuse != nil {
		c.resting = c.restOnRefuse
		return nil, c.refuse
	}
	p := &prompt{chatID: chatID, name: name, text: text, due: due, end: make(chan model.ScheduledEnd, 1)}
	c.prompts = append(c.prompts, p)
	return p.end, nil
}

func (c *fakeChat) AddNotice(chatID, kind, text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.notices = append(c.notices, chatID+" "+kind+" "+text)
	return nil
}

func (c *fakeChat) Resting() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.resting
}

func (c *fakeChat) sent() []*prompt {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*prompt(nil), c.prompts...)
}

func (c *fakeChat) noticed() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.notices...)
}

func (c *fakeChat) setResting(on bool, refuse error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resting, c.refuse = on, refuse
}

// dreamCall is one Dream call, waiting for the test to end it.
type dreamCall struct {
	today   bool
	updated func()
	end     chan dreamEnd
}

type dreamEnd struct {
	report string
	err    error
}

// fakeDreamer dreams what the test says: each Dream call comes through
// calls and returns once the test ends it, or its context does.
type fakeDreamer struct {
	mu        sync.Mutex
	dreamable bool
	busy      bool   // a turn of the chat or its focus chat runs
	asked     []bool // Dreamable's today, per call
	calls     chan *dreamCall
	// hold, when set, holds Dreamable until it is closed, after saying so
	// on held.
	hold, held chan struct{}
}

func (d *fakeDreamer) Dreamable(today bool) bool {
	d.mu.Lock()
	hold, held := d.hold, d.held
	d.mu.Unlock()
	if hold != nil {
		held <- struct{}{}
		<-hold
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked = append(d.asked, today)
	return d.dreamable
}

func (d *fakeDreamer) Dream(ctx context.Context, today bool, updated func()) (string, error) {
	c := &dreamCall{today: today, updated: updated, end: make(chan dreamEnd, 1)}
	d.calls <- c
	select {
	case e := <-c.end:
		return e.report, e.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// Quiet is false while the test says a turn of the chat or its focus
// chat runs.
func (d *fakeDreamer) Quiet() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return !d.busy
}

// setBusy says a turn of the chat or its focus chat runs, as the
// assistant's events show it.
func (d *fakeDreamer) setBusy(busy bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.busy = busy
}

func (d *fakeDreamer) set(dreamable bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dreamable = dreamable
}

// schedule is a schedule file's text.
func schedule(name, when, task string) string {
	return "name: " + name + "\nwhen: " + when + "\non: true\n---\n" + task + "\n"
}

// rig is a scheduler on fakes, in a temp folder, with the clock at start.
type rig struct {
	t      *testing.T
	clock  *fakeClock
	home   *fakeHome
	chat   *fakeChat
	dreams *fakeDreamer
	dir    string
	s      *Service
	events int
	evMu   sync.Mutex
	awake  awakeCount
}

// awakeCount counts the keep-awake holds: how many are held now, and
// how many were taken in all. A stop called twice fails the test.
type awakeCount struct {
	mu            sync.Mutex
	held, started int
	twice         bool
}

func (a *awakeCount) keepAwake(string) func() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.held++
	a.started++
	stopped := false
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if stopped {
			a.twice = true
			return
		}
		stopped = true
		a.held--
	}
}

// holds are the holds held now and taken in all.
func (r *rig) holds() (held, started int) {
	r.t.Helper()
	r.awake.mu.Lock()
	defer r.awake.mu.Unlock()
	if r.awake.twice {
		r.t.Fatal("a keep-awake was stopped twice")
	}
	return r.awake.held, r.awake.started
}

func newRig(t *testing.T, start time.Time) *rig {
	t.Helper()
	r := &rig{
		t:      t,
		clock:  &fakeClock{wall: start},
		home:   &fakeHome{chat: "c_test", files: map[string]string{}},
		chat:   &fakeChat{},
		dreams: &fakeDreamer{dreamable: true, calls: make(chan *dreamCall, 8)},
		dir:    filepath.Join(t.TempDir(), "assistant"),
	}
	r.s = r.build()
	t.Cleanup(r.s.Close)
	return r
}

// build makes a scheduler on the rig's fakes and folder: a second one is
// the daemon started again.
func (r *rig) build() *Service {
	return New(r.clock.clock(), r.home, r.chat, r.dreams, r.dir, r.awake.keepAwake, func(e model.Event) {
		if e.SchedulesChanged {
			r.evMu.Lock()
			r.events++
			r.evMu.Unlock()
		}
	})
}

// tick passes a minute, then steps.
func (r *rig) tick() {
	r.clock.pass(time.Minute)
	r.s.Step(context.Background())
}

// step steps without moving the clock.
func (r *rig) step() {
	r.s.Step(context.Background())
}

// restart is the daemon started again on the same folder, the clock
// moved by d while it was down.
func (r *rig) restart(d time.Duration) {
	r.t.Helper()
	r.s.Close()
	r.clock.pass(d)
	r.s = r.build()
	r.t.Cleanup(r.s.Close)
	testcheck.NoErr(r.t, r.s.Start())
}

// slots reads slots.json as written.
func (r *rig) slots() slotsFile {
	r.t.Helper()
	var st slotsFile
	data, err := os.ReadFile(filepath.Join(r.dir, slotsName))
	testcheck.NoErr(r.t, err)
	testcheck.NoErr(r.t, json.Unmarshal(data, &st))
	return st
}

// end ends the i-th scheduled prompt's turn, and waits until the
// scheduler has kept it.
func (r *rig) end(i int, end model.ScheduledEnd) {
	r.t.Helper()
	p := r.chat.sent()[i]
	p.end <- end
	close(p.end)
	r.s.followers.Wait()
}

// runs reads runs.json as written.
func (r *rig) runs() []runRow {
	r.t.Helper()
	var rows []runRow
	data, err := os.ReadFile(filepath.Join(r.dir, runsName))
	testcheck.NoErr(r.t, err)
	testcheck.NoErr(r.t, json.Unmarshal(data, &rows))
	return rows
}

// outcomes are runs.json's outcomes, oldest first, "" for a run that
// hasn't ended.
func (r *rig) outcomes() []string {
	var out []string
	for _, row := range r.runs() {
		out = append(out, string(row.Outcome))
	}
	return out
}

// started says the chat started the i-th prompt's turn.
func (r *rig) started(i int) {
	p := r.chat.sent()[i]
	r.s.Follow(model.Event{ChatID: p.chatID, Item: &model.Item{ID: "u" + p.name, Kind: model.UserMessage, Scheduled: p.name}})
}

// working is a turn of the chat starting; done its end.
func (r *rig) working() {
	r.s.Follow(model.Event{ChatID: "c_test", Status: &model.Status{Busy: true, Started: r.clock.Now()}})
}

func (r *rig) done() {
	r.s.Follow(model.Event{ChatID: "c_test", Status: &model.Status{Ended: model.TurnDone}})
}

func (r *rig) published() int {
	r.evMu.Lock()
	defer r.evMu.Unlock()
	return r.events
}
