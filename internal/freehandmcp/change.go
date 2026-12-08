package freehandmcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/afrase/nushi/internal/freehand"
	"github.com/afrase/nushi/internal/procgroup"
	"github.com/afrase/nushi/internal/secrets"
	"github.com/afrase/nushi/internal/tty"
)

// Nushi changes your servers only through Freehand's own commands, never
// writing config.json (ADR 0162): `freehand mcp add NAME [--env=K=V]...
// [--persistent] -- COMMAND [ARGS...]`, `freehand mcp add NAME --url=URL
// [--header=K=V]...` and `freehand mcp remove NAME` (docs/facts/freehand.md).
// A value goes in the option's `--x=` form, so one starting with "-" isn't
// read as an option, and options go before `--`, after which Freehand
// takes every word as the server's command. A server's env and header
// values are on that command line, Freehand's own interface; they are
// never logged, and taken out of any words of Freehand's shown (hide).

// changes keeps Nushi's changes one at a time: Freehand reads your
// servers before it takes its lock, so two adds at once could lose one.
var changes sync.Mutex

// changeFor is the longest a change waits for freehand.
var changeFor = 30 * time.Second

// errScope is why another scope than yours is refused.
var errScope = errors.New("Freehand reads no project's MCP servers: add it for you (user)")

// freehandName is the name `freehand mcp add` takes.
var freehandName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// NameError says why `freehand mcp add` doesn't take name, or nil: a
// name Freehand takes ("." included) is one Nushi edits and removes too
// (mcp's namer).
func (Freehand) NameError(name string) error {
	if !freehandName.MatchString(name) {
		return errors.New("a Freehand server's name can only have letters, digits, ., - and _, and starts with a letter or digit")
	}
	return nil
}

// Add adds a server by `freehand mcp add`. A name already there is
// refused: Freehand's add would replace it whole.
func (f Freehand) Add(ctx context.Context, _, scope, name, config string) error {
	return f.add(ctx, scope, name, config, false)
}

// Replace changes a server's config with one `freehand mcp add` over its
// name, which Freehand replaces whole, so no remove comes first to lose
// it (mcp's replacer).
func (f Freehand) Replace(ctx context.Context, _, scope, name, config string) error {
	return f.add(ctx, scope, name, config, true)
}

func (f Freehand) add(ctx context.Context, scope, name, config string, replace bool) error {
	if scope != "user" {
		return errScope
	}
	if err := (Freehand{}).NameError(name); err != nil {
		return err
	}
	args, hidden, err := addArgs(name, config)
	if err != nil {
		return err
	}
	changes.Lock()
	defer changes.Unlock()
	servers, err := read()
	if err != nil {
		return err
	}
	switch _, there := servers[name]; {
	case there && !replace:
		return fmt.Errorf("Freehand already has a server named %s", name)
	case !there && replace:
		return fmt.Errorf("Freehand has no server named %s", name)
	}
	return f.change(ctx, hidden, args...)
}

// Remove takes a server out by `freehand mcp remove`, whose words say
// when there's none of that name.
func (f Freehand) Remove(ctx context.Context, _, scope, name string) error {
	if scope != "user" {
		return errScope
	}
	changes.Lock()
	defer changes.Unlock()
	return f.change(ctx, nil, "mcp", "remove", name) // no "--": Freehand would take NAME for a command
}

// addConfig is a server's config as Nushi's form sends it: only the keys
// `freehand mcp add` can write, and "type" (Nushi's word), so nothing
// Freehand's add would drop is lost unsaid.
type addConfig struct {
	Type       *string           `json:"type"`
	Command    *string           `json:"command"`
	Args       []string          `json:"args"`
	Env        map[string]string `json:"env"`
	Persistent *bool             `json:"persistent"`
	URL        *string           `json:"url"`
	Headers    map[string]string `json:"headers"`
}

// addArgs are the arguments of `freehand mcp add` for name and config,
// and the values to keep out of its words; or why the config can't be
// added that way.
func addArgs(name, raw string) (args, hidden []string, err error) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &keys); err != nil || keys == nil {
		return nil, nil, errors.New("the config isn't a JSON object")
	}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		switch k {
		case "type", "command", "args", "env", "persistent", "url", "headers":
		default:
			if string(keys[k]) != "null" {
				return nil, nil, fmt.Errorf("freehand mcp add can't set %q: change it in Freehand's config.json", k)
			}
		}
	}
	var c addConfig
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return nil, nil, errors.New("a key of the config has the wrong type: args is a list of text, env and headers objects of text")
	}
	if err := c.check(); err != nil {
		return nil, nil, err
	}
	args = []string{"mcp", "add", name}
	if c.URL != nil {
		args = append(args, "--url="+*c.URL)
		for _, k := range slices.Sorted(maps.Keys(c.Headers)) {
			args, hidden = append(args, "--header="+k+"="+c.Headers[k]), append(hidden, c.Headers[k])
		}
		return args, hidden, nil
	}
	for _, k := range slices.Sorted(maps.Keys(c.Env)) {
		args, hidden = append(args, "--env="+k+"="+c.Env[k]), append(hidden, c.Env[k])
	}
	if c.Persistent != nil && *c.Persistent {
		args = append(args, "--persistent")
	}
	return append(append(args, "--", *c.Command), c.Args...), hidden, nil
}

// check refuses what `freehand mcp add` can't carry, or would take
// otherwise than meant: legacy SSE, both or neither of a command and a
// URL, a key of the other kind (Freehand drops it unsaid), NUL, which no
// command line holds, and a pair it would split elsewhere (checkPairs).
func (c addConfig) check() error {
	t := deref(c.Type)
	command, url := c.Command != nil, c.URL != nil
	switch {
	case t == "sse":
		return errors.New("Freehand doesn't speak the legacy SSE transport: use the server's Streamable HTTP URL")
	case t != "" && t != "stdio" && t != "http":
		return fmt.Errorf("Freehand has no %q transport: give a command or an HTTP URL", t)
	case command && url:
		return errors.New("Freehand needs a command or a URL, not both")
	case !command && !url:
		return errors.New("Freehand needs a command or a URL")
	case t == "http" && !url, t == "stdio" && !command:
		return errors.New("the type doesn't match: a command is stdio, a URL http")
	case command && strings.TrimSpace(*c.Command) == "":
		return errors.New("a command is needed")
	case url && !strings.HasPrefix(*c.URL, "http://") && !strings.HasPrefix(*c.URL, "https://"):
		return errors.New("the URL must start with http:// or https://")
	case url && (len(c.Env) > 0 || len(c.Args) > 0 || c.Persistent != nil && *c.Persistent):
		return errors.New("a URL's server takes headers, not args, env or persistent")
	case command && len(c.Headers) > 0:
		return errors.New("a command's server takes env, not headers")
	}
	words := append([]string{deref(c.Command) + deref(c.URL)}, c.Args...)
	if slices.ContainsFunc(words, func(w string) bool { return strings.ContainsRune(w, 0) }) {
		return errors.New("the command, its args or the URL hold a NUL")
	}
	if err := checkPairs("env", c.Env); err != nil {
		return err
	}
	return checkPairs("header", c.Headers)
}

// checkPairs refuses a pair `freehand mcp add` would split elsewhere (a
// name with "=", or none), NUL, and for a header a line end or a name
// that isn't one word.
func checkPairs(kind string, pairs map[string]string) error {
	for _, k := range slices.Sorted(maps.Keys(pairs)) {
		v := pairs[k]
		switch {
		case k == "" || strings.ContainsAny(k, "=\x00"):
			return fmt.Errorf("%s names can't be empty or hold = or NUL", kind)
		case strings.ContainsRune(v, 0):
			return fmt.Errorf("the value of %s %s holds a NUL", kind, k)
		case kind == "header" && (strings.ContainsAny(k+v, "\r\n") || strings.ContainsAny(k, ": ")):
			return fmt.Errorf("header %q can't hold a line end, and its name no : or space", k)
		}
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// change runs `freehand <args>` for changeFor at most and returns
// Freehand's last words when it fails, without hidden's values.
func (f Freehand) change(ctx context.Context, hidden []string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, changeFor)
	defer cancel()
	what := "freehand mcp " + args[1]
	_, said, err := f.freehand(ctx, args...)
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return fmt.Errorf("%s didn't finish in %s", what, changeFor)
	case strings.TrimSpace(said) != "":
		return fmt.Errorf("%s: %s", what, hide(tty.LastLine(said), hidden))
	}
	return fmt.Errorf("%s: %w", what, err)
}

// maxSaid is the most of freehand's stderr kept: its own words are a few
// lines, a server's a few KB (docs/facts/freehand.md).
const maxSaid = 64 << 10

// freehand runs `freehand <args>` as the chats' freehand, with their
// environment, in an empty temp folder (nothing of a chat's folder is
// read), its group killed when ctx ends or it exits; it returns whether
// it ran, what it said on stderr and how it ended. Its stdout, which
// echoes a server's command and arguments, is dropped.
func (f Freehand) freehand(ctx context.Context, args ...string) (ran bool, said string, err error) {
	if f.Run == nil {
		return false, "", errors.New("Freehand isn't set up")
	}
	r, err := f.Run()
	if err != nil {
		return false, "", err
	}
	dir, err := os.MkdirTemp("", "nushi-freehand-mcp-")
	if err != nil {
		return false, "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	cmd := exec.CommandContext(ctx, r.CLI, args...) //nolint:gosec // the user's freehand, words of ours
	cmd.Dir, cmd.Env = dir, environ(r.Env)
	procgroup.Bound(cmd) // what it starts ends with it; on Windows, batchfile.Guard too
	var stderr capped
	cmd.Stdout, cmd.Stderr = io.Discard, &stderr
	err = cmd.Run()
	if cmd.Process != nil {
		// Freehand stops only a server's own process, so what a wrapper
		// started (npx's node, a shell's children) is still in the group:
		// it goes now. The group outlives its leader while it has a
		// process, so its id isn't another's. On Windows, where Freehand
		// needs WSL2, Kill after the run finds nothing.
		_ = procgroup.Kill(cmd.Process)
	}
	return true, string(stderr.b), err
}

// environ is the chats' environment for a freehand Nushi runs: outside
// any Freehand session (FREEHAND_SESSION would add that session's own
// servers), and on the config.json Servers reads.
func environ(env []string) []string {
	if env == nil {
		env = os.Environ()
	}
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if k != "FREEHAND_SESSION" && k != "FREEHAND_HOME" {
			out = append(out, kv)
		}
	}
	return append(out, "FREEHAND_HOME="+freehand.Home())
}

// hide is s without hidden's values (a server's env and header values,
// four characters or more: a shorter one would hide parts of words) and
// what looks like a secret (secrets.MaskText).
func hide(s string, hidden []string) string {
	for _, v := range hidden {
		if len(v) >= 4 {
			s = strings.ReplaceAll(s, v, "••••")
		}
	}
	return secrets.MaskText(s)
}

// capped keeps the first maxSaid bytes written to it, taking the rest
// unkept so freehand never blocks on a full pipe.
type capped struct{ b []byte }

func (c *capped) Write(p []byte) (int, error) {
	room := maxSaid - len(c.b)
	c.b = append(c.b, p[:max(0, min(room, len(p)))]...)
	return len(p), nil
}
