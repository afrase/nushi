//go:build unix

package deshi

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/toolcall"
)

// CommandProcesses identifies the commands to count in the memory menu,
// including a side chat's. No command line or environment is needed.
func (a *Agent) CommandProcesses() []model.Process {
	a.mu.Lock()
	open := slices.Collect(maps.Values(a.sessions))
	a.mu.Unlock()
	var ps []model.Process
	for _, s := range open {
		s.mu.Lock()
		ps = slices.AppendSeq(ps, maps.Values(s.processes))
		s.mu.Unlock()
	}
	return ps
}

// keptOutput is how much of the end of a running command's output is shown:
// each piece sends the whole of it to every client.
const keptOutput = 64 << 10

// How often a running command's output is shown: one the turn waits for, and
// one in the background.
const (
	frontPause      = 250 * time.Millisecond
	backgroundPause = 2 * time.Second
)

// command is a command of the model's, or another call of its (asked), as the
// chat shows it.
type command struct {
	item  model.Item
	asked bool
	tail  []byte
	cut   bool        // tail lacks the start
	next  *time.Timer // shows what came since; nil: nothing did
}

// called shows a call the model made, which waits for its turn.
func (v *view) called(c harness.Call, at time.Time) {
	var cmd *command
	if c.Tool == "" {
		cmd = v.command(c.Call, c.Command, at)
	} else {
		cmd = v.toolCall(c, at)
	}
	cmd.item.Rewindable = true
	v.at[cmd.item.ID] = v.request
	v.show(cmd)
}

func (v *view) command(call, text string, at time.Time) *command {
	input, _ := json.Marshal(struct { // a string always marshals
		Command string `json:"command"`
	}{text})
	c := &command{item: model.Item{ID: call + v.mark, Kind: model.ToolCall, Title: firstLine(text), ToolKind: "execute",
		Tool: "bash", Status: "pending", Input: string(input), Started: at}}
	v.commands[call] = c
	return c
}

// firstLine is a command's title: its first line, cut to 200 bytes.
func firstLine(s string) string {
	line, rest, _ := strings.Cut(strings.TrimSpace(s), "\n")
	if len(line) > 200 {
		line, rest = strings.ToValidUTF8(line[:200], ""), "more"
	}
	if rest != "" {
		line += " …"
	}
	return line
}

func (v *view) show(c *command) { v.tell(model.CallChanged{Item: c.item}) }

// started takes the start of a call. A command whose reply a rewind took back is
// in the history all the same, just after the rewind, while it ran on.
func (v *view) started(b harness.CommandStarted, at time.Time) {
	c := v.commands[b.Call]
	if c == nil {
		c = v.command(b.Call, b.Command, at)
	}
	c.item.Status, c.item.Started = "in_progress", b.Started
	v.show(c)
}

// output keeps a piece of what a command wrote and shows it soon (later).
func (v *view) output(b harness.Output) {
	c := v.commands[b.Call]
	if c == nil {
		return
	}
	c.tail = append(c.tail, b.Data...)
	if over := len(c.tail) - keptOutput; over > 0 {
		for over < len(c.tail) && !utf8.RuneStart(c.tail[over]) {
			over++
		}
		c.tail, c.cut = append([]byte(nil), c.tail[over:]...), true
	}
	if c.next == nil && v.later != nil {
		pause := frontPause
		if c.item.BackgroundCommand != nil {
			pause = backgroundPause
		}
		c.next = v.later(pause, func() {
			c.next = nil
			c.fill()
			v.show(c)
		})
	}
}

// fill puts what the command wrote so far in its item: under the call while
// the turn waits for it, else in the background command's row.
func (c *command) fill() {
	out := strings.ToValidUTF8(string(c.tail), "�")
	if c.cut {
		out = "… (earlier output not shown)\n" + out
	}
	if bg := c.item.BackgroundCommand; bg != nil {
		changed := *bg // the chat has the old one
		changed.Output = out
		c.item.BackgroundCommand = &changed
		return
	}
	c.item.Text = toolcall.Fence(out)
}

// still stops the timer that would show the command.
func (c *command) still() {
	if c.next != nil {
		c.next.Stop()
		c.next = nil
	}
}

// result takes what the model is told of a call: its end, or that a command
// goes on in the background.
func (v *view) result(b harness.CommandResult, at time.Time) {
	c := v.commands[b.Call]
	if c == nil {
		return
	}
	c.still()
	if c.asked {
		v.answered(c, b)
		c.item.Ended = at
		delete(v.commands, b.Call)
		v.show(c)
		return
	}
	c.item.Status = "completed"
	switch {
	case b.How == "running":
		// The background row already shows the job. Only remove Deshi's
		// final handoff block, not similar text printed by the command.
		out := b.Text
		if strings.HasSuffix(out, "\n</job>") {
			out, _, _ = strings.CutLast(out, `<job id="`+b.Call+`" status="running"`)
		}
		c.item.Text = toolcall.Fence(out)
	case b.How == "ended" && b.Exit != nil:
		out, last := cutLast(b.Text)
		if !strings.HasPrefix(last, "[") { // not the line that says the exit code
			out = b.Text
		}
		c.item.Text = ""
		if strings.TrimSpace(out) != "" {
			c.item.Text = toolcall.Fence(out)
		}
		if *b.Exit != 0 {
			c.item.Status, c.item.Text = "failed", strings.TrimSpace(fmt.Sprintf("Exit code %d\n\n%s", *b.Exit, c.item.Text))
		}
	default:
		c.item.Text = toolcall.Fence(b.Text)
		if b.How != "ended" {
			c.item.Status = "failed"
		}
	}
	c.item.Ended = at
	if b.How == "running" || b.Left {
		c.item.BackgroundCommand = &model.BackgroundCommand{ID: b.Call, State: model.RunRunning, Started: c.item.Started}
		c.fill()
	} else {
		delete(v.commands, b.Call)
	}
	v.show(c)
}

// cutLast is s without its last line, and that line.
func cutLast(s string) (rest, last string) {
	if rest, last, ok := strings.CutLast(s, "\n"); ok {
		return rest, last
	}
	return "", s
}

// ended takes the end of a command in the background, or of what one left
// behind.
func (v *view) ended(b harness.CommandEnded, at time.Time) {
	c := v.commands[b.Call]
	if c == nil || b.Left { // what it started runs on
		return
	}
	c.still()
	c.fill()
	delete(v.commands, b.Call)
	bg := model.BackgroundCommand{}
	if c.item.BackgroundCommand != nil {
		bg = *c.item.BackgroundCommand
	}
	bg.Ended = at
	switch {
	case b.How == "stopped":
		bg.State, bg.End = model.RunStopped, "stopped"
	case b.How == "ended" && (b.Exit == nil || *b.Exit == 0):
		bg.State, bg.End = model.RunDone, ""
	case b.How == "ended":
		bg.State = model.RunFailed
	default: // the program that ran it is gone
		bg.State, bg.End, bg.Ended = model.RunStarted, "", time.Time{}
	}
	if b.How == "ended" && b.Exit != nil {
		bg.End = fmt.Sprintf("exited with code %d", *b.Exit)
	}
	if b.Reason != "" {
		bg.End = strings.TrimPrefix(bg.End+", "+b.Reason, ", ")
	}
	c.item.BackgroundCommand = &bg
	v.show(c)
}

// elsewhere takes the background commands that aren't among running, the
// session's own, for another program's. Nushi can't stop those, and hears of
// an end only when it next has the chat, so they aren't shown as running.
func (v *view) elsewhere(running []harness.Command) {
	for call, c := range v.commands {
		bg := c.item.BackgroundCommand
		if bg == nil || bg.State != model.RunRunning || slices.ContainsFunc(running, func(r harness.Command) bool { return r.Call == call }) {
			continue
		}
		started := *bg // the chat may have the old one
		started.State = model.RunStarted
		c.item.BackgroundCommand = &started
		v.show(c)
	}
}

// quiet stops every timer.
func (v *view) quiet() {
	for _, c := range v.commands {
		c.still()
	}
}
