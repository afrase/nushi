package freehand

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/capped"
	"github.com/afrase/nushi/internal/toolcall"
)

// compactCommand is the bridge's own slash command: Freehand has none, in
// its terminal either, and compacts only by its settings.
var compactCommand = acp.AvailableCommand{
	Name: "compact", Description: "Summarize the conversation to free context",
	Input: &acp.AvailableCommandInput{Unstructured: &acp.UnstructuredCommandInput{Hint: "what to keep"}},
}

// compactTitle is how a compaction shows, as Claude's does: a tool call.
const compactTitle = "Compact conversation"

// compactMaxOutput bounds what compact.py may print: a summary is at most
// the model's longest answer.
const compactMaxOutput = 4 << 20

// compacted is a session's compaction: its summary, and Freehand's
// estimate of the context's tokens after it.
type compacted struct {
	Summary string `json:"summary"`
	Tokens  uint64 `json:"tokens"`
	Error   string `json:"error"` // why there is none
}

// tellCommands tells the client session sid's slash commands.
func (b *bridge) tellCommands(sid string) {
	b.update(sid, acp.SessionUpdate{SessionUpdate: "available_commands_update",
		AvailableCommandsUpdate: &acp.AvailableCommandsUpdate{AvailableCommands: []acp.AvailableCommand{compactCommand}}})
}

// update sends the client one of a session's updates.
func (b *bridge) update(sid string, u acp.SessionUpdate) {
	_ = b.client.SessionUpdate(b.ctx, &acp.SessionNotification{SessionID: acp.SessionID(sid), Update: u}) // the client is gone when it fails
}

// asksCompact reads a prompt that is /compact, and what follows it: what
// the summary should keep.
func asksCompact(prompt []acp.ContentBlock) (keep string, ok bool) {
	if len(prompt) != 1 || prompt[0].Text == nil {
		return "", false
	}
	rest, ok := strings.CutPrefix(strings.TrimSpace(prompt[0].Text.Text), "/"+compactCommand.Name)
	if next, _ := utf8.DecodeRuneInString(rest); !ok || rest != "" && !unicode.IsSpace(next) {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// compact runs /compact as a turn, shown as a tool call that holds the
// summary once it's done, or why there is none. Freehand's own process
// isn't told: its next turn takes up what another Freehand process did
// with the session (docs/facts/freehand.md's Compaction). ctx ends at a
// Stop, and what ran is killed: Freehand replaces the transcript only once
// it has the whole summary.
func (b *bridge) compact(ctx context.Context, s *openSession, sid, keep string) *acp.PromptResponse {
	id := acp.ToolCallID("compaction-" + strconv.FormatInt(time.Now().UnixMilli(), 10))
	b.update(sid, acp.SessionUpdate{SessionUpdate: "tool_call",
		ToolCall: &acp.ToolCall{ToolCallID: id, Title: compactTitle, Kind: "think", Status: "in_progress"}})
	was, _, _ := b.readUsage(sid)
	done, err := b.runCompact(ctx, sid, keep)
	u := acp.ToolCallUpdate{ToolCallID: id, Status: "failed"}
	stop := acp.StopReasonEndTurn
	switch {
	case err == nil:
		u.Status, u.Content = "completed", toolcall.Text(done.Summary)
		s.tell.Lock()
		s.wasUsed, s.estimate = was.used, done.Tokens
		s.tell.Unlock()
	case ctx.Err() != nil:
		u.Content, stop = toolcall.Text("Compaction cancelled"), acp.StopReasonCancelled
	default:
		u.Content = toolcall.Text(reason(err.Error()))
	}
	b.update(sid, toolcall.Update(u))
	// A zero count, as Pi's and Ante's: a command, not the user going on
	// with a queue held after a failed turn.
	return &acp.PromptResponse{StopReason: stop, Usage: &acp.Usage{}}
}

// runCompact has Freehand compact session sid (Config.Compact).
func (b *bridge) runCompact(ctx context.Context, sid, keep string) (compacted, error) {
	if b.cfg.Compact == nil || b.readSessionConfig(sid) == nil { // also a session's folder that is a link
		return compacted{}, errors.New("Nushi can't read the chat's Freehand session")
	}
	done, err := b.cfg.Compact(ctx, filepath.Join(b.cfg.Home, "sessions", sid), keep)
	if err == nil && done.Error != "" {
		err = errors.New(done.Error)
	}
	return done, err
}

//go:embed compact.py
var compactScript string

// runCompactScript runs compact.py on the session in folder with the
// Python the freehand at bin runs on. It starts in the root folder, never
// the chat's: `python -c` looks for modules where it starts, and a
// project's own freehand/ or json.py would run in their place. It stays in
// the bridge's process group, which the daemon's stop of the bridge ends.
func runCompactScript(ctx context.Context, bin, folder, keep string, errOut io.Writer) (compacted, error) {
	python, err := pythonOf(bin)
	if err != nil {
		return compacted{}, err
	}
	ask, _ := json.Marshal(map[string]string{"session": folder, "keep": keep}) // strings alone
	cmd := exec.CommandContext(ctx, python, "-c", compactScript)               //nolint:gosec // the user's own Freehand's Python
	cmd.Dir, cmd.WaitDelay = string(filepath.Separator), time.Second
	out := capped.Head{Max: compactMaxOutput}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(ask), &out, errOut
	if err := cmd.Run(); err != nil {
		return compacted{}, fmt.Errorf("Freehand failed to compact the chat: %w", err)
	}
	var done compacted
	if err := json.Unmarshal(out.Bytes(), &done); err != nil {
		return compacted{}, fmt.Errorf("Freehand's answer doesn't read: %w", err)
	}
	return done, nil
}

// quotedPath is the interpreter in the second line of a script whose
// interpreter's path is too long for a #! line, as pip and uv write it: an
// exec in three quotes, with the path in one.
var quotedPath = regexp.MustCompile(`^'''exec' ['"]?(/[^'"]+?)['"]? "\$0"`)

// pythonOf is the Python the freehand at bin runs on, which has its
// modules: the one its first lines name, as every installer of a Python
// program writes them (docs/facts/freehand.md's Compaction).
func pythonOf(bin string) (string, error) {
	f, err := os.Open(bin) //nolint:gosec // the freehand found on PATH
	if err != nil {
		return "", err
	}
	defer f.Close() //nolint:errcheck // read only
	r := bufio.NewReader(io.LimitReader(f, 8<<10))
	first, _ := r.ReadString('\n')
	second, _ := r.ReadString('\n')
	python := strings.TrimSpace(strings.TrimPrefix(first, "#!"))
	if m := quotedPath.FindStringSubmatch(second); m != nil {
		python = m[1]
	}
	if !strings.HasPrefix(first, "#!") || !filepath.IsAbs(python) || !strings.HasPrefix(filepath.Base(python), "python") {
		return "", fmt.Errorf("Nushi can't tell which Python runs %s, so it can't compact the chat", bin)
	}
	return python, nil
}
