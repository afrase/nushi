package codexmcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/afrase/codex-acp-go/appserver"

	"github.com/afrase/nushi/internal/ansi"
	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/procgroup"
)

// session is a codex app-server Nushi started for one list, change or
// check, and its connection: the chats' codex as its native binary, in
// an empty folder of its own, with the chats' environment and the
// CODEX_HOME asked for, or, on a change's copy, the little copyEnv keeps. close stops it, with all it started, and removes the folder.
type session struct {
	conn    *appserver.Conn
	proc    appserver.Proc
	dir     string // its temp folder: its cwd, and a change's copy of Codex's home
	copied  string // a change's copy of Codex's home, "" on Codex's own
	version string // Codex's, from initialize, for words
	// home and file are what a change's copy stands for, as its words
	// name them: Codex's home and your config.toml, or a project's
	// .codex folder and its config.toml.
	home, file string
	project    bool // the copy is a project's file
}

// tempPrefix names the temp folders of Nushi's Codex app-servers.
const tempPrefix = "nushi-codex-mcp-"

// start starts an app-server on Codex's home, the one home names, with
// the chats' environment, or, with home "", on a copy in its own temp
// folder (dir/home, made private, which seed fills before Codex starts:
// a project's copy with its config.toml alone)
// with only the environment Codex needs to start (copyEnv) and the
// copied file's side effects turned off (copyFlags), never through a
// version manager's shim (unshimmed). It is ready once
// initialize has its answer.
func (c Codex) start(ctx context.Context, home string, seed *copySeed) (*session, error) {
	if c.Run == nil {
		return nil, errors.New("Codex isn't set up")
	}
	r, err := c.Run()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", tempPrefix) // private: 0700
	if err != nil {
		return nil, err
	}
	cwd, copied, args := filepath.Join(dir, "cwd"), "", []string{"app-server"}
	if home == "" {
		home, copied = copyHome(dir), copyHome(dir)
		instructions := ""
		if seed != nil && seed.project {
			if instructions, err = copyInstructions(dir); err != nil {
				_ = os.RemoveAll(dir)
				return nil, err
			}
		}
		args = append(args, copyFlags(home, instructions)...)
	}
	for _, d := range []string{cwd, home} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
	}
	if seed != nil && seed.fill != nil {
		if err := seed.fill(home); err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
	}
	env := r.Env
	if env == nil {
		env = os.Environ()
	}
	cli := r.CLI
	if copied != "" {
		cli = unshimmed(ctx, cli, cwd, env)
	}
	path, env := codex.Program(cli, env)
	if copied != "" {
		env = copyEnv(env, dir, home, seed != nil && seed.project)
	} else {
		env = withHome(env, home)
	}
	spawn := c.spawn
	if spawn == nil {
		spawn = spawnBound
	}
	proc, err := spawn(appserver.Spec{Path: path, Args: args, Dir: cwd, Env: env})
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("Codex didn't start: %w", err)
	}
	s := &session{conn: appserver.NewConn(proc.Out, proc.In, declined{}, nil), proc: proc, dir: dir, copied: copied,
		home: codex.Home(), file: configFile()}
	var hello appserver.InitializeResponse
	err = s.conn.Call(ctx, "initialize", appserver.InitializeParams{ClientInfo: appserver.ClientInfo{Name: "nushi", Title: "Nushi", Version: "1"},
		Capabilities: &appserver.InitializeCapabilities{ExperimentalAPI: true}}, &hello)
	if err != nil {
		said := ""
		if proc.Said != nil {
			said = proc.Said()
		}
		s.close()
		if said != "" {
			return nil, codexSaid("Codex's app-server didn't start", said)
		}
		return nil, fmt.Errorf("Codex's app-server didn't start: %w", err)
	}
	s.version = versionOf(hello.UserAgent)
	return s, nil
}

// close stops the app-server, what it started with it, and removes its
// folder.
func (s *session) close() {
	_ = s.conn.Close()
	if s.proc.Kill != nil {
		s.proc.Kill()
	}
	_ = os.RemoveAll(s.dir)
}

// call calls the app-server; a Codex too old to know method, or a value
// Nushi sends, says so, doing what (list, change or check its MCP
// servers).
func (s *session) call(ctx context.Context, what, method string, params, result any) error {
	err := s.conn.Call(ctx, method, params, result)
	if e, ok := errors.AsType[*appserver.Error](err); ok && tooOld(e) {
		return fmt.Errorf("Codex %s can't %s its MCP servers for Nushi: update Codex", s.version, what)
	}
	return err
}

// unknownVariant begins the app-server's answer to a method or an enum
// value it doesn't know (Codex 0.172.0: "Invalid request: unknown
// variant `config/batchWriteX`, expected one of …", every method named).
const unknownVariant = "Invalid request: unknown variant `"

// tooOld says e is a Codex's that doesn't know what it was sent: JSON-RPC's
// method not found, or Codex's own invalid request naming an unknown
// variant.
func tooOld(e *appserver.Error) bool {
	return e.Code == appserver.CodeMethodNotFound ||
		e.Code == appserver.CodeInvalidRequest && strings.HasPrefix(e.Message, unknownVariant)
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

// withHome is env with CODEX_HOME home, the one Codex reads and writes.
func withHome(env []string, home string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if name, _, _ := strings.Cut(kv, "="); name != "CODEX_HOME" {
			out = append(out, kv)
		}
	}
	return append(out, "CODEX_HOME="+home)
}

// declined answers no request of the app-server's (none comes without a
// thread) and takes no notice of its notifications.
type declined struct{}

func (declined) Notified(string, json.RawMessage) {}

func (declined) Asked(context.Context, string, json.RawMessage) (any, error) {
	return nil, &appserver.Error{Code: appserver.CodeMethodNotFound, Message: "Nushi answers no request here"}
}

// codexError is a failure in Codex's own words: the app sees them (masked
// by features/mcp), the log never, since they can quote a value of
// config.toml no mask catches; it says logged instead (internal/api's
// loggable).
type codexError struct{ text, logged string }

func (e *codexError) Error() string  { return e.text }
func (e *codexError) Logged() string { return e.logged }

// configSaid is configSaid with a copy's paths in Codex's words as the
// folder the copy stands for (Codex's own home, or a project's .codex):
// the copy is gone once the change ends, and that config.toml is the
// file to open.
func (s *session) configSaid(what, said string) error {
	if s.copied != "" {
		if resolved, err := filepath.EvalSymlinks(s.copied); err == nil && resolved != s.copied { // macOS's /var is /private/var
			said = strings.ReplaceAll(said, resolved, s.home)
		}
		said = strings.ReplaceAll(said, s.copied, s.home)
	}
	return configSaid(what, said)
}

// codexSaid is what, then Codex's words (their first line), logged as
// what alone.
func codexSaid(what, said string) error {
	said, _, _ = strings.Cut(strings.TrimSpace(ansi.Strip(said)), "\n")
	return &codexError{text: what + ": " + strings.TrimSpace(said), logged: what}
}

// quoted is a double-quoted literal in Codex's words, or one cut off at
// the end of the line.
var quoted = regexp.MustCompile(`"(?:[^"\\\n]|\\.)*(?:"|$)`)

// configSaid is codexSaid for Codex's words on its config: a quoted
// literal is masked, since a key of the wrong type is quoted whole
// ("invalid type: string \"OVEN_TOKEN=…\", expected a map"), and the
// line naming the key ("in `mcp_servers.oven-timer.env`") joins the
// first.
func configSaid(what, said string) error {
	first, rest, _ := strings.Cut(strings.TrimSpace(ansi.Strip(said)), "\n")
	key := ""
	for line := range strings.SplitSeq(rest, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "in `") {
			key = " " + line
			break
		}
	}
	return codexSaid(what, quoted.ReplaceAllString(first+key, `"••••"`))
}

// stopGrace is how long Kill waits for the app-server to exit once its
// stdin is closed (it exits then, stopping what it started) before it
// kills its group.
const stopGrace = 2 * time.Second

// spawnBound starts the real app-server in a process group of its own,
// which Kill kills whole once it has exited or the grace is over, so no
// server a check started outlives it; its stderr's last line says why
// it stopped (Said).
func spawnBound(s appserver.Spec) (appserver.Proc, error) {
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
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	var once sync.Once
	kill := func() {
		once.Do(func() {
			_ = in.Close()
			select {
			case <-exited:
			case <-time.After(stopGrace):
			}
			_ = procgroup.Kill(cmd.Process) // the group outlives its leader while it has a process
			<-exited
			_ = r.Close()
		})
	}
	return appserver.Proc{In: in, Out: r, Kill: kill, Said: said.String}, nil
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
