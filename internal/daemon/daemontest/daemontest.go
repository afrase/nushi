// Package daemontest is internal/daemon's leaves as fakes for tests: no
// login shell, agent CLI, keychain, network or relay is reached, nothing a
// crashed daemon left is swept, and the log's level stays as the test set
// it. The chats' kinds and the terminals' shell are the test's.
package daemontest

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/afrase/nushi/internal/daemon"
	"github.com/afrase/nushi/internal/features/agents"
	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/features/github"
	"github.com/afrase/nushi/internal/features/jira"
	"github.com/afrase/nushi/internal/features/remote"
	"github.com/afrase/nushi/internal/features/terminals"
	"github.com/afrase/nushi/internal/features/updates"
	"github.com/afrase/nushi/internal/githubapi"
	"github.com/afrase/nushi/internal/knownagents"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/proctree"
	"github.com/afrase/nushi/internal/shellenv"
	"github.com/afrase/nushi/internal/store"
	"github.com/afrase/nushi/internal/tools"
	"github.com/afrase/nushi/relay"
)

// The tools server the fake Tools names in a session/new: a program and
// a socket that are never run or dialled.
const (
	ToolsCommand = "/daemontest/nushid"
	ToolsSocket  = "/daemontest/nushid.sock"
)

// errOffline is every call a fake would make outside the test.
var errOffline = errors.New("daemontest: nothing outside the test is reached")

// Leaves are the fakes. The zero value but Dir is ready: no kinds, and
// terminals that don't start.
type Leaves struct {
	Dir        string           // the data folder, for the processes' record
	ChatKinds  []chats.Kind     // Kinds
	Terminal   terminals.Start  // Shell's starter
	ShellName  string           // and what it names the shell
	ChatTiming chats.Timing     // Timing
	OnDevices  func(url string) // told the devices' API's address once it serves
	// Known are the agents Nushi knows (Agents), none when nil: each
	// field the test sets, such as Trust, and nothing that reads this
	// Mac's own agents.
	Known []knownagents.Agent
	// Clock is the assistant's clock; nil: one that stands at
	// ClockStart, which Assistant puts here.
	Clock *Clock
	// KeepAwake keeps nothing awake and tells the test; nil: it does
	// nothing.
	KeepAwake func(why string) (stop func())
	// UserHome is the user's home folder the assistant's home goes in
	// (~/.nushi/assistant), a temp folder of the test's; "" keeps the
	// home in the data folder, so no test reaches a real ~/.nushi.
	UserHome string
}

// ClockStart is where a Clock the test didn't give stands: a weekday
// morning far from a change of daylight saving time.
var ClockStart = time.Date(2026, 12, 14, 9, 0, 0, 0, time.Local) //nolint:gosmopolitan // the zone main's clock has

var _ daemon.Leaves = (*Leaves)(nil)

// Agents knows Known, and starts agents with the test's own environment,
// never the login shell's.
func (l *Leaves) Agents() ([]knownagents.Agent, *agents.Service) {
	return l.Known, agents.New(nil, nil, shellenv.Off(os.Environ()))
}

// Jira has no sites, and a keychain that holds nothing.
func (l *Leaves) Jira(st *store.Store) *jira.Service {
	return jira.New(jira.Sites{
		Connect: func(context.Context, string, string, string) (jira.Client, model.JiraSite, error) {
			return nil, model.JiraSite{}, errOffline
		},
	}, keychain{}, st, jira.Keys{Missing: isOffline})
}

// Remote dials no relay: every dial fails.
func (l *Leaves) Remote(st *store.Store, publish func(model.Event)) (*remote.Service, error) {
	dialer := &relay.Dialer{Proxies: func(*url.URL) ([]*url.URL, error) { return nil, errOffline }}
	return remote.New(st, dialer, func(c net.Conn) { _ = c.Close() }, func() func() { return func() {} }, publish)
}

// Kinds are ChatKinds.
func (l *Leaves) Kinds([]knownagents.Agent, *agents.Service) []chats.Kind { return l.ChatKinds }

// Processes reads this computer's, as the dev servers' tests need, and
// keeps the record in Dir without sweeping it first.
func (l *Leaves) Processes() (daemon.Processes, *proctree.Record) {
	return proctree.Tree{}, proctree.NewRecord(filepath.Join(l.Dir, "processes.json"))
}

// Tools names ToolsCommand and ToolsSocket.
func (l *Leaves) Tools(t *tools.Service) chats.Tools {
	return daemon.MCPTools(t, ToolsCommand, ToolsSocket)
}

// Timing is ChatTiming.
func (l *Leaves) Timing() chats.Timing { return l.ChatTiming }

// Shell is Terminal and ShellName; without a Terminal no terminal starts.
func (l *Leaves) Shell(*agents.Service) (terminals.Start, string) {
	if l.Terminal == nil {
		return func(string, string, int, int, func()) (terminals.Shell, error) { return nil, errOffline }, l.ShellName
	}
	return l.Terminal, l.ShellName
}

// Debug leaves the log's level as the test set it.
func (l *Leaves) Debug(bool) {}

// Updates finds no release, and never looks on its own.
func (l *Leaves) Updates(prefs updates.Prefs, publish func(model.Event), _ func() []string) *updates.Service {
	return updates.New(func(context.Context) (string, error) { return "", errOffline }, prefs, "", "", publish)
}

// ModelsDev is none.
func (l *Leaves) ModelsDev() string { return "" }

// GitHub has no gh login and no tokens, and reaches no host.
func (l *Leaves) GitHub(st *store.Store) *github.Service {
	return github.New(github.Deps{
		Gh: github.Gh{
			Token: func(context.Context, string) (string, string, error) { return "", "", errOffline },
			Hosts: func() []string { return nil },
		},
		Tokens: keychain{},
		Store:  st,
		Open:   func(host, token string) github.Client { return githubapi.New(host, token, offline{}) },
		Keys:   github.Keys{Missing: isOffline},
		Remotes: func(context.Context, string) (map[string]string, error) {
			return map[string]string{}, nil
		},
		Fetch:         func(context.Context, string, string, string) error { return errOffline },
		CheckBranch:   func(string) error { return nil },
		Head:          func(context.Context, string) (string, string) { return "", "" },
		DefaultBranch: func(context.Context, string) string { return "" },
	})
}

// Push sends nothing.
func (l *Leaves) Push() http.RoundTripper { return offline{} }

// ServeDevices serves the devices' API on localhost, and tells OnDevices
// where.
func (l *Leaves) ServeDevices(devices http.Handler) func() {
	srv := httptest.NewServer(devices)
	if l.OnDevices != nil {
		l.OnDevices(srv.URL)
	}
	return func() {
		srv.CloseClientConnections()
		srv.Close()
	}
}

// Assistant is Clock, and KeepAwake.
func (l *Leaves) Assistant() daemon.AssistantLeaves {
	if l.Clock == nil {
		l.Clock = NewClock(ClockStart)
	}
	awake := l.KeepAwake
	if awake == nil {
		awake = func(string) func() { return func() {} }
	}
	a := l.Clock.leaves(awake)
	a.UserHome = mustBeTemp(l.UserHome)
	return a
}

// mustBeTemp is home when it is "" or in the temp folder, and panics
// otherwise: a test's daemon never puts the assistant's home in a real
// home folder.
func mustBeTemp(home string) string {
	if home == "" {
		return ""
	}
	rel, err := filepath.Rel(os.TempDir(), home)
	if err != nil || !filepath.IsLocal(rel) {
		panic("daemontest: the user's home " + home + " isn't in the temp folder")
	}
	return home
}

// keychain holds no token and keeps none.
type keychain struct{}

func (keychain) Set(string, string, []byte) error { return errOffline }
func (keychain) Get(string, bool) ([]byte, error) { return nil, errOffline }
func (keychain) Delete(string) error              { return nil }
func isOffline(err error) bool                    { return errors.Is(err, errOffline) }

// offline is a transport that never connects.
type offline struct{}

func (offline) RoundTrip(*http.Request) (*http.Response, error) { return nil, errOffline }
