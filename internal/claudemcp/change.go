package claudemcp

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/capped"
	"github.com/afrase/nushi/internal/claude"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/procgroup"
	"github.com/afrase/nushi/internal/tty"
)

// Nushi changes Claude's MCP config through Claude's own CLI, run in the
// folder (which names the project for project and local scope), and the
// approval lists in settings.go. It never writes ~/.claude.json itself
// (ADR 0021).

// Add adds a server to a scope (`claude mcp add-json`). The config goes
// to Claude on its stdin ("-" in the JSON's place), never as an argument:
// it holds the server's headers and environment, a token among them, and a
// command line shows in the machine's process list.
func (Claude) Add(ctx context.Context, folder, scope, name, config string) error {
	return run(ctx, folder, config, "add-json", "--scope", scope, "--", name, "-")
}

// Remove removes a server from a scope (`claude mcp remove`).
func (Claude) Remove(ctx context.Context, folder, scope, name string) error {
	return run(ctx, folder, "", "remove", "--scope", scope, "--", name)
}

// Login signs in to a server that needs OAuth (`claude mcp login`): it
// opens the browser and waits, a few minutes at most, for the sign-in to
// finish there. The CLI refuses to run without a terminal, so it runs
// under script(1), which gives it one (tty.Terminal). script, or on Linux the
// shell it runs, looks a bare name up itself, in the folder for a relative
// PATH entry (node_modules/.bin), so it gets the path Go's lookup found,
// which refuses those as every other claude Nushi runs does.
func (Claude) Login(ctx context.Context, folder, name string) error {
	claude, err := exec.LookPath("claude")
	if err != nil {
		return fmt.Errorf("signing in to %s: %w", name, err)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd, err := tty.Terminal(ctx, nil, claude, "mcp", "login", "--", name)
	if err != nil {
		return fmt.Errorf("signing in to %s: %w", name, err)
	}
	cmd.Dir = folder
	procgroup.Bound(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("signing in to %s didn't finish: %s", name, tty.LastLine(string(out)))
	}
	return nil
}

// Logout forgets a server's OAuth sign-in (`claude mcp logout`).
func (Claude) Logout(ctx context.Context, folder, name string) error {
	return run(ctx, folder, "", "logout", "--", name)
}

// Project is the folder Claude files folder's local servers under.
func (Claude) Project(folder string) string { return claude.Project(folder) }

// Shape is the whole model: Claude's is what mcp.Config follows.
func (Claude) Shape() model.MCPShape {
	return model.MCPShape{Scopes: []string{"user", "project", "local"}, Switch: true, UserSwitch: model.SwitchProject, Approval: true, SSE: true,
		Checked: []string{"plugin", "claudeai"}}
}

// ChecksInFolder is true: `claude mcp list` runs in the folder, reading
// its settings and .mcp.json (mcp.Config).
func (Claude) ChecksInFolder() bool { return true }

// maxSaid is the most of what `claude mcp` prints that is kept for its
// error: its own words are a line or two ("MCP server x already exists in
// local config"), and the app shows them whole.
const maxSaid = 64 << 10

// run runs `claude mcp args` in folder, input on its stdin (none when "").
// A failure's error is what claude printed, cut at maxSaid and marked.
func run(ctx context.Context, folder, input string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", append([]string{"mcp"}, args...)...) //nolint:gosec // the user's claude, names after --
	cmd.Dir = folder
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	procgroup.Bound(cmd)
	out := capped.Head{Max: maxSaid}
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(out.String()); msg != "" {
			if out.Cut() {
				msg += "…"
			}
			return errors.New(msg) // Claude's own words: "MCP server x already exists in local config"
		}
		return err
	}
	return nil
}
