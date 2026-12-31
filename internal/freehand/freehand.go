// Package freehand runs Freehand (freehand 0.1.3, `freehand acp`,
// github.com/microsoft/FreeHand) as one of Nushi's agents. Freehand speaks
// ACP v1 over stdio, but 0.1.3 exposes no model or reasoning-effort config
// options over ACP, so Nushi runs it through a thin bridge (`nushid
// freehand-acp`) that proxies `freehand acp`, lists models via `freehand
// models`, and updates a session's config.json before reloading it. What
// Freehand does is in docs/facts/freehand.md.
package freehand

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/model"
)

// Command is the nushid subcommand that runs the bridge.
const Command = "freehand-acp"

// CLI is freehand's program, Min the oldest Nushi takes: before 0.1.6
// Freehand started its MCP worker with `python -m` in the chat's folder,
// so a project's own `freehand/` folder or `json.py` ran in its place as
// soon as a chat used a server Nushi handed it
// (docs/facts/freehand.md's Freehand 0.1.6).
const (
	CLI = "freehand"
	Min = "0.1.6"
)

// Tested are the freehand versions Nushi was built against.
var Tested = []string{"0.1.6"}

// Harness is freehand as Nushi runs it, for the chats feature's
// interfaces. Nothing here reads freehand's files.
type Harness struct{}

// Info is what Harness is. Freehand speaks ACP v1 (`freehand acp`) with
// loadSession, images and embedded context, and no session/list, fork or
// delete; the bridge adds model and reasoning-effort config options, and
// a fork of its own (a copy of the session's folder, ForkSession), so a
// chat moves to another folder (Moves, ADR 0014) and forks whole. It
// takes client MCP servers and reaches them from its bash tool (`freehand
// mcp call`), with no permission prompt, as it runs every command: its
// chats get Nushi's tools, each call a plain command (MCPInCode; ADR
// 0068's amendment of 2026-12-08, docs/facts/freehand.md).
func (Harness) Info() model.HarnessInfo {
	return model.HarnessInfo{Name: "freehand", Title: "Freehand", Resume: "freehand --resume", ClientMCP: true, MCPInCode: true, Moves: true, OwnTitles: true,
		LateModels: true} // `freehand models` (discoveredModels), past modelsWaitLimit
}

// Start starts the bridge (`nushid freehand-acp`) in dir and r's
// environment (the login shell's, ADR 0048), its stderr to log. Closing
// its input shuts down `freehand acp`, which cancels active turns and
// cleans up running commands.
func (Harness) Start(dir string, r model.AgentRun, client acp.Client, log *slog.Logger) (*agentproc.Agent, error) {
	cmd, err := agentproc.SelfCommand(Command, dir, r.Env)
	if err != nil {
		return nil, err
	}
	return agentproc.Start(cmd, client, log)
}

// NoACP is the problem of a freehand without `freehand acp`.
const NoACP = "Needs a Freehand with freehand acp: reinstall it with Freehand's install script"

// Lacks says when this freehand has no `freehand acp`, as Freehand 0.1.3
// from PyPI hasn't: so far only builds of its main branch, installed by
// its install script, have it, and they say 0.1.3 too
// (docs/facts/freehand.md). Asked `freehand acp --help`, a build with it
// prints "usage: freehand acp"; one without takes "acp" for a first
// message and prints freehand's own usage. Both exit 0 and write nothing.
// "" when it has it, or its answer tells neither way.
func Lacks(run func(args ...string) ([]byte, error)) string {
	out, err := run("acp", "--help")
	if err != nil {
		return ""
	}
	usage := strings.TrimSpace(string(out))
	if strings.HasPrefix(usage, "usage: freehand ") && !strings.HasPrefix(usage, "usage: freehand acp") {
		return NoACP
	}
	return ""
}

// Home is Freehand's data and config folder: $FREEHAND_HOME, else
// ~/.freehand.
func Home() string {
	home, _ := os.UserHomeDir()
	return cmp.Or(os.Getenv("FREEHAND_HOME"), filepath.Join(home, ".freehand"))
}

// Gone says a session/load error means Freehand no longer has the session:
// Invalid params (-32602), "Session not found.", not ACP's Resource not
// found. A session of another folder ("cwd does not match the saved
// session directory.") is still Freehand's, so it isn't gone.
func (Harness) Gone(err error) bool {
	e, ok := errors.AsType[*acp.Error](err)
	return ok && e.Code == acp.ErrorCodeInvalidParams && strings.Contains(e.Message, "Session not found")
}

// ServeBridge is the Command: it finds freehand and runs the bridge for
// the client on in and out (the process's stdin and stdout) until the
// client goes. Its own lines and freehand's stderr go to errOut (the
// process's stderr), which the daemon logs with the chat's attributes. A
// freehand not found is initialize's error.
//
// `freehand acp` stays in the bridge's process group (agentproc.Pipe), so
// the daemon's stop of the bridge, which kills its group, ends Freehand
// and what it started too. It is killed once its connection ends, and
// before ServeBridge returns.
func ServeBridge(in io.Reader, out, errOut io.Writer) {
	bin, err := exec.LookPath(CLI)
	if err != nil {
		err = errors.New("Freehand isn't installed: there's no freehand on PATH")
	}
	cfg := Config{Home: Home(), Problem: err, ErrOut: errOut}
	kill := func() {}
	if err == nil {
		cfg.StartChild, kill = startChild(bin, errOut)
		cfg.ListModels = func(ctx context.Context) ([]modelEntry, error) {
			return listModels(ctx, bin, modelsTimeout)
		}
		cfg.AskWindow = func(ctx context.Context, name string) (int, error) {
			return askWindow(ctx, bin, name)
		}
		cfg.Compact = func(ctx context.Context, folder, keep string) (compacted, error) {
			return runCompactScript(ctx, bin, folder, keep, errOut)
		}
	}
	Serve(in, out, cfg)
	kill()
}

// startChild is ServeBridge's StartChild: `bin acp`, its stderr to errOut,
// killed once its connection ends; kill kills the last one started, as
// ServeBridge does once Serve has returned.
func startChild(bin string, errOut io.Writer) (start func(acp.Client) (Child, error), kill func()) {
	var started atomic.Pointer[agentproc.Piped]
	start = func(client acp.Client) (Child, error) {
		p, err := agentproc.Pipe(bin, []string{"acp"}, "", nil, errOut, false) // lives until its connection ends; the freehand found on PATH
		if err != nil {
			return Child{}, err
		}
		started.Store(p)
		conn := acp.NewAgentConn(
			p.Out, p.In,
			func(*acp.AgentConn) acp.Client { return client },
			acp.WithWriteLimit(model.MaxAgentMessage),
			acp.WithReadLimit(agentproc.MaxRead),
		)
		go func() {
			<-conn.Done()
			p.Kill()
		}()
		return Child{Conn: conn, Ended: func() (string, string) {
			said := p.Said() // waits for the exit, a bounded time
			return p.How(), said
		}}, nil
	}
	kill = func() {
		if p := started.Load(); p != nil {
			p.Kill()
		}
	}
	return start, kill
}
