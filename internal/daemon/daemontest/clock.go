package daemontest

import (
	"context"
	"sync"
	"time"

	"github.com/afrase/nushi/internal/daemon"
)

// Clock is the assistant's clock for a test (daemon.AssistantLeaves): it
// stands still until the test moves it, in time.Local, and Tick runs one
// of the scheduler's ticks and returns once it is done, so nothing
// polls for it.
type Clock struct {
	mu    sync.Mutex
	now   time.Time
	mono  time.Duration
	ticks chan chan struct{}
}

// NewClock is a clock at now.
func NewClock(now time.Time) *Clock {
	return &Clock{now: now.In(time.Local), ticks: make(chan chan struct{})} //nolint:gosmopolitan // the zone main's clock has
}

// Now is the clock's time.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Mono is how far the clock moved while awake (Add, Set).
func (c *Clock) Mono() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mono
}

// Add moves the clock on by d, awake.
func (c *Clock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now, c.mono = c.now.Add(d), c.mono+d
}

// Set moves the clock to t, awake; t must not be before the clock.
func (c *Clock) Set(t time.Time) { c.Add(t.Sub(c.Now())) }

// Sleep moves the clock on by d while the computer sleeps: the wall
// clock alone, as darwin's monotonic clock stops.
func (c *Clock) Sleep(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// Tick runs one tick of the daemon's (the scheduler's step, then the
// assistant's) and returns once it is done, or with ctx's error.
func (c *Clock) Tick(ctx context.Context) error {
	done := make(chan struct{})
	select {
	case c.ticks <- done:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// leaves is the clock as the daemon's leaves, keeping the computer
// awake with keepAwake.
func (c *Clock) leaves(keepAwake func(string) func()) daemon.AssistantLeaves {
	return daemon.AssistantLeaves{
		Now:       c.Now,
		Mono:      c.Mono,
		Zone:      func() *time.Location { return time.Local }, //nolint:gosmopolitan // the zone main's clock has
		Ticks:     func(context.Context) <-chan chan struct{} { return c.ticks },
		KeepAwake: keepAwake,
	}
}
