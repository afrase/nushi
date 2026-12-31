package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/afrase/codex-acp-go/appserver"

	"github.com/afrase/nushi/internal/procgroup"
)

// Server is a codex app-server that Nushi started outside a chat, for what
// only Codex can say or change: its MCP servers (internal/codexmcp) and its
// account's limits (LimitsAlone).
type Server struct {
	Conn    *appserver.Conn
	Version string // Codex's, from initialize, for words; "" when it doesn't say
	proc    appserver.Proc
}

// StartError is an app-server that started and ended before it answered.
// Said is the last line it wrote to stderr, which can quote a value of
// config.toml: Error leaves it out, so that a log doesn't have it.
type StartError struct {
	Said string
	Err  error
}

func (e *StartError) Error() string { return "Codex's app-server didn't start: " + e.Err.Error() }

func (e *StartError) Unwrap() error { return e.Err }

// StartServer starts the app-server spec says with spawn (nil:
// SpawnServer). It is ready once initialize has its answer.
func StartServer(ctx context.Context, spec appserver.Spec, spawn appserver.Spawner) (*Server, error) {
	if spawn == nil {
		spawn = SpawnServer
	}
	proc, err := spawn(spec)
	if err != nil {
		return nil, fmt.Errorf("Codex didn't start: %w", err)
	}
	s := &Server{Conn: appserver.NewConn(proc.Out, proc.In, declined{}, nil), proc: proc}
	var hello appserver.InitializeResponse
	err = s.Conn.Call(ctx, "initialize", appserver.InitializeParams{ClientInfo: appserver.ClientInfo{Name: "nushi", Title: "Nushi", Version: "1"},
		Capabilities: &appserver.InitializeCapabilities{ExperimentalAPI: true}}, &hello)
	if err != nil {
		s.Close() // first: all it said has come only once it has ended
		failed := &StartError{Err: err}
		if proc.Said != nil {
			failed.Said = proc.Said()
		}
		return nil, failed
	}
	s.Version = versionOf(hello.UserAgent)
	return s, nil
}

// Close stops the app-server and what it started.
func (s *Server) Close() {
	_ = s.Conn.Close()
	if s.proc.Kill != nil {
		s.proc.Kill()
	}
}

// userAgent is initialize's userAgent: the client's name, then Codex's
// version ("nushi/0.172.0 (Mac OS …)").
var userAgent = regexp.MustCompile(`^[^/\s]+/(\S+)`)

// versionOf is Codex's version in its userAgent, or "" without one.
func versionOf(ua string) string {
	if m := userAgent.FindStringSubmatch(ua); m != nil {
		return m[1]
	}
	return ""
}

// declined answers no request of the app-server's (none comes without a
// thread) and takes no notice of its notifications.
type declined struct{}

func (declined) Notified(string, json.RawMessage) {}

func (declined) Asked(context.Context, string, json.RawMessage) (any, error) {
	return nil, &appserver.Error{Code: appserver.CodeMethodNotFound, Message: "Nushi answers no request here"}
}

// serverGrace is how long Kill waits for the app-server to exit once its
// stdin is closed (it exits then, stopping what it started) before it
// kills its group.
const serverGrace = 2 * time.Second

// SpawnServer starts the real app-server in a process group of its own,
// which Kill kills whole once it has exited or the grace is over, so
// nothing it started outlives it; its stderr's last line says why it
// stopped (Said).
func SpawnServer(s appserver.Spec) (appserver.Proc, error) {
	cmd := exec.Command(s.Path, s.Args...) //nolint:gosec,noctx // the user's codex; it lives until Kill
	cmd.Dir, cmd.Env = s.Dir, s.Env
	procgroup.Own(cmd)
	cmd.WaitDelay = time.Second
	said := &lastLine{}
	cmd.Stderr = said
	in, err := cmd.StdinPipe()
	if err != nil {
		return appserver.Proc{}, err
	}
	r, w, err := os.Pipe() // ours: Wait would close cmd's under a reader still reading
	if err != nil {
		_ = in.Close()
		return appserver.Proc{}, err
	}
	cmd.Stdout = w
	err = cmd.Start()
	_ = w.Close()
	if err != nil {
		_ = r.Close()
		_ = in.Close()
		return appserver.Proc{}, err
	}
	return appserver.Proc{In: in, Out: r, Kill: killer(cmd, in, r), Said: said.String}, nil
}

// killer waits for cmd and returns what ends it and closes its pipes, once.
func killer(cmd *exec.Cmd, in, out io.Closer) func() {
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	return sync.OnceFunc(func() {
		_ = in.Close()
		select {
		case <-exited:
		case <-time.After(serverGrace):
		}
		_ = procgroup.Kill(cmd.Process) // the group outlives its leader while it has a process
		<-exited
		_ = out.Close()
	})
}

// lastLine keeps the last line with anything in it written to it, at
// most 500 bytes of it.
type lastLine struct {
	mu   sync.Mutex
	line []byte
	last string
}

func (l *lastLine) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, c := range b {
		switch {
		case c == '\n':
			if s := strings.TrimSpace(string(l.line)); s != "" {
				l.last = s
			}
			l.line = l.line[:0]
		case len(l.line) < 500:
			l.line = append(l.line, c)
		}
	}
	return len(b), nil
}

func (l *lastLine) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s := strings.TrimSpace(string(l.line)); s != "" {
		return s
	}
	return l.last
}
