package schedule

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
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
// while the computer is awake, the wall alone while it sleeps.
type fakeClock struct {
	mu   sync.Mutex
	wall time.Time
	mono time.Duration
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

func (c *fakeClock) clock() Clock {
	return Clock{Now: c.Now, Mono: c.Mono, Zone: func() *time.Location { return zone }}
}

// fakeHome is a home whose schedules/ is a map.
type fakeHome struct {
	mu      sync.Mutex
	chat    string
	files   map[string]string
	commits []string // "Schedules changed", "Before <name>"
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

// schedule is a schedule file's text.
func schedule(name, when, task string) string {
	return "name: " + name + "\nwhen: " + when + "\non: true\n---\n" + task + "\n"
}

// rig is a scheduler on fakes, in a temp folder, with the clock at start.
type rig struct {
	t      *testing.T
	clock  *fakeClock
	home   *fakeHome
	dir    string
	s      *Service
	events int
	evMu   sync.Mutex
}

func newRig(t *testing.T, start time.Time) *rig {
	t.Helper()
	r := &rig{
		t:     t,
		clock: &fakeClock{wall: start},
		home:  &fakeHome{chat: "c_test", files: map[string]string{}},
		dir:   filepath.Join(t.TempDir(), "assistant"),
	}
	r.s = r.build()
	t.Cleanup(r.s.Close)
	return r
}

// build makes a scheduler on the rig's fakes and folder: a second one is
// the daemon started again.
func (r *rig) build() *Service {
	return New(r.clock.clock(), r.home, nil, nil, r.dir, nil, func(e model.Event) {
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

// slots reads slots.json as written.
func (r *rig) slots() slotsFile {
	r.t.Helper()
	var st slotsFile
	data, err := os.ReadFile(filepath.Join(r.dir, slotsName))
	testcheck.NoErr(r.t, err)
	testcheck.NoErr(r.t, json.Unmarshal(data, &st))
	return st
}

func (r *rig) published() int {
	r.evMu.Lock()
	defer r.evMu.Unlock()
	return r.events
}
