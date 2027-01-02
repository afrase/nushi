//go:build unix

package deshi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

// program is what other programs that use deshi's chats see Nushi as.
const program = "Nushi"

// Host has the one harness of the library's that every chat of the daemon
// shares: a chat can be open only once in one. It is made when it is first
// needed.
type Host struct {
	mu   sync.Mutex
	home string
	lib  *harness.Harness
	env  func() []string
	// nushi has Nushi's own tools, nil for none, and wishes what the user set
	// (UseNushi).
	nushi  Tools
	wishes Wishes
	trust  Truster // asked about a project's servers, nil for none allowed (UseTrust)
	// open are the open chats with their ids: a fork is made from one of
	// another Agent, and each hears when what a chat can pick
	// changes.
	open  map[*session]string
	tests map[*test]struct{} // of connections, that run

	// The same catalog as the library's, ready to price other agents'
	// turns without reading a file while their chats are locked.
	prices        func(model string, input, output, cacheRead, cacheWrite int64) (float64, bool)
	loadingPrices bool

	// changing is held while a connection is saved or deleted, and while a
	// test starts, so that no test begins in the middle of a change. It is
	// taken before mu.
	changing sync.Mutex

	openPage func(context.Context, string) error // in place of the user's browser, for tests

	// project is held by ChangeProject from the change to the trust of it, and by
	// projectServers. It is taken before mu.
	project sync.RWMutex
}

func (h *Host) add(id string, s *session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.open == nil {
		h.open = map[*session]string{}
	}
	h.open[s] = id
}

func (h *Host) remove(s *session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.open, s)
}

// opened is chat id if it is open; nil if not.
func (h *Host) opened(id string) *session {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s, of := range h.open {
		if of == id {
			return s
		}
	}
	return nil
}

// errNoConnection is why no chat can start before there is a connection.
var errNoConnection = errors.New("No model provider yet. Add one in Settings › Model providers")

// Ready says why no chat can start, in a few words; nil when one can. It
// reads the list of connections, never a key, and asks no server.
func (h *Host) Ready() error {
	lib, err := h.harness()
	if err != nil {
		return err
	}
	connections, err := lib.Connections()
	switch {
	case len(connections) > 0:
		return nil // a broken one beside them only lacks its models
	case err != nil:
		return fmt.Errorf("Deshi's connections can't be read: %w", err)
	}
	return errNoConnection
}

// Open is an Agent for one chat: env is the environment its commands run
// in, tell gets what happens in each of its sessions, in order, and ask puts
// their questions to the user.
func (h *Host) Open(env func() []string, tell func(session string, e model.AgentEvent), ask Ask, log *slog.Logger) (*Agent, error) {
	h.UseEnv(env)
	if err := h.Ready(); err != nil {
		return nil, err
	}
	lib, err := h.harness()
	if err != nil {
		return nil, err
	}
	h.LookUp()
	return &Agent{host: h, lib: lib, home: h.folder(), tell: tell, ask: ask, log: log, sessions: map[string]*session{}, done: make(chan struct{})}, nil
}

// UseEnv gives the host the agents' environment (environ). A connection can
// be tested before any chat is open.
func (h *Host) UseEnv(env func() []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.env = env
}

// UseNushi gives the host Nushi's own tools, for the chats that are opened from
// then on, and what reads the user's settings.
func (h *Host) UseNushi(t Tools, w Wishes) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if w.Catalog != h.wishes.Catalog {
		h.prices = nil
		h.lib = nil // it takes the address as it is made; no chat is open yet
	}
	h.nushi, h.wishes = t, w
}

// catalogTime is how long the public list may take, a little more than the
// library gives it.
const catalogTime = 40 * time.Second

// LookUp fetches the public list of models in the background, if the setting is on
// and the copy is over a day old, and tells the open chats what comes of it, or of
// the setting. Providers that were there before get it so without being checked again.
func (h *Host) LookUp() {
	if h.wished().Catalog == "" {
		return
	}
	lib, err := h.harness()
	if err != nil {
		return // whoever opens a chat is told
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), catalogTime)
		defer cancel()
		if err := lib.RefreshCatalog(ctx); err != nil {
			slog.Info("models.dev can't be read", "agent", "deshi", "err", err)
		} else {
			h.keepPrices(lib)
		}
		h.relist()
	}()
}

// closeTime is how long Close waits for what still runs.
const closeTime = 5 * time.Second

// Close ends what may run beside the chats, which are closed before: a check of
// MCP servers, with the programs it started, or a sign-in. Nothing starts after it.
func (h *Host) Close() {
	h.mu.Lock()
	lib := h.lib
	h.mu.Unlock()
	if lib == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), closeTime)
	defer cancel()
	if err := lib.Close(ctx); err != nil {
		slog.Warn("closing deshi", "agent", "deshi", "err", err)
	}
}

func (h *Host) wished() Wishes {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.wishes
}

func (h *Host) nushisTools() Tools {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.nushi
}

func (h *Host) folder() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.home
}

// made is the harness if there is one for deshi's folder as it is now, nil if not.
// It never makes one, which removes what a crash left of an old fork.
func (h *Host) made() *harness.Harness {
	home := Home()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.home != home {
		return nil
	}
	return h.lib
}

// harness is the library's for deshi's folder as it is now: the login
// shell may name another when it is read again, which chats opened from
// then on use.
func (h *Host) harness() (*harness.Harness, error) {
	home := Home()
	if !filepath.IsAbs(home) {
		return nil, errors.New("DESHI_HOME has to be an absolute path")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lib != nil && h.home == home {
		return h.lib, nil
	}
	lib, err := harness.New(harness.Config{Home: home, Env: h.environ, Log: slog.With("agent", "deshi"), Program: program,
		PruneContext: h.pruneContext, Prompt: h.prompt, System: func() string { return nushisPrompt }, Instructions: h.instructions, ProjectInstructions: h.projectInstructions,
		Fit: fit, ServerNames: []string{ToolsServer}, ProjectServers: h.projectServers, Catalog: h.wishes.Catalog, UseCatalog: h.modelsDev})
	if err != nil {
		return nil, err
	}
	h.home, h.lib, h.prices = home, lib, nil
	return lib, nil
}

// environ is what a chat's commands run in, and where a connection's
// variables are looked up: the agents' environment, as every agent gets it.
func (h *Host) environ(string) []string {
	h.mu.Lock()
	env := h.env
	h.mu.Unlock()
	if env == nil {
		return nil
	}
	return env()
}
