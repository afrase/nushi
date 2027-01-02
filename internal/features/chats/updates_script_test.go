package chats

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/ante"
	"github.com/afrase/nushi/internal/antigravity"
	"github.com/afrase/nushi/internal/claude"
	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/freehand"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/omp"
	"github.com/afrase/nushi/internal/opencode"
	"github.com/afrase/nushi/internal/testcheck"
)

var update = flag.Bool("update", false, "rewrite what testdata/updates' scripts show")

// scriptKinds are the agents testdata/updates has a script for, by its
// name: each one's real harness, but for what Claude's reads from files.
func scriptKinds() map[string]*kind {
	cl := testKind(claude.Harness{})
	cl.workflows, cl.background = noWorkflowFiles{claudeHarness}, noOutputFile{claudeHarness}
	return map[string]*kind{
		"claude":      cl,
		"codex":       testKind(codex.Harness{}),
		"ante":        testKind(ante.Harness{}),
		"opencode":    testKind(opencode.Harness{}),
		"freehand":    testKind(freehand.Harness{}),
		"antigravity": testKind(antigravity.Harness{}),
		"omp":         testKind(omp.Harness{}),
		"plain":       testKind(model.HarnessInfo{Name: "plain", Title: "Plain"}),
	}
}

// Each script in testdata/updates is what an agent sends a chat, and under
// each line all that came of it: the events to the app, what the copy and
// the record got, what the meter and the remembered commands were told, in
// order. A line that starts with "> " is the script's:
//
//	> {…}            an update on the chat's session, as ACP has it
//	> on <sid> {…}   one on another session (a subagent's)
//	> ext <m> {…}    a notification outside ACP, of method m
//	> user <id> …    a message of the user's, as Nushi adds one
//	> turn, > rest   a turn of Nushi's starts, or has ended
//	> replay         what follows is a session/load's replay, until
//	> replayed       which shows what the replay brought
//	> outlived       the transcript stays, a replay is passed over
//	> pass <time>    nothing comes for so long
//	> end            shows the chat as it is
//
// The clock is the test's (synctest), so times are part of it. After a
// change meant to show, go test -run TestUpdateScripts -update rewrites
// the files: the diff is the change.
func TestUpdateScripts(t *testing.T) {
	for name, k := range scriptKinds() {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join("testdata", "updates", name+".txt")
			script, err := os.ReadFile(file)
			testcheck.NoErr(t, err)
			var got string
			synctest.Test(t, func(t *testing.T) { got = playScript(t, k, script) })
			if *update {
				testcheck.NoErr(t, os.WriteFile(file, []byte(got), 0o600))
				return
			}
			if want := string(script); got != want {
				t.Errorf("%s shows something else now:\n%s", file, firstDifference(got, want))
			}
		})
	}
}

// firstDifference is the first line got and want differ in, under the
// script's line it came of.
func firstDifference(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	at := ""
	for i := range min(len(g), len(w)) {
		if strings.HasPrefix(w[i], "> ") {
			at = w[i]
		}
		if g[i] != w[i] {
			return fmt.Sprintf("line %d, after %s\n got %s\nwant %s", i+1, at, g[i], w[i])
		}
	}
	return fmt.Sprintf("%d lines, want %d", len(g), len(w))
}

// scriptOut is what a script's chat did, a line each, and stands for all a
// chat tells: its events, its copy, its record's store, the meter and the
// remembered commands.
type scriptOut struct {
	Copies
	memModes
	mu  sync.Mutex
	out strings.Builder
}

func (o *scriptOut) line(what string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		b = fmt.Appendf(nil, "%q", err)
	}
	var shown any
	_ = json.Unmarshal(b, &shown)
	o.mu.Lock()
	defer o.mu.Unlock()
	o.out.WriteString(what + " ")
	enc := json.NewEncoder(&o.out) // ends the line
	enc.SetEscapeHTML(false)
	_ = enc.Encode(pruned(shown))
}

func (o *scriptOut) event(e model.Event) {
	e.ChatID, e.Seq = "", 0
	o.line("event", e)
}

func (o *scriptOut) Append(_ string, items []model.Item, after []string) error {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = after[i] + "<" + it.ID
	}
	o.line("copy", ids)
	return nil
}

func (o *scriptOut) SaveSession(r model.ChatRecord) error {
	o.line("saved", map[string]any{"title": r.Title, "mode": r.Mode, "picks": r.Picks, "done": r.Done})
	return nil
}
func (o *scriptOut) Sessions() ([]model.ChatRecord, error) { return nil, nil }
func (o *scriptOut) Unreadable() []string                  { return nil }
func (o *scriptOut) DeleteSession(string) error            { return nil }

func (o *scriptOut) Turn(u model.TurnUsage) { o.line("meter turn", u) }

func (o *scriptOut) Limits(r model.LimitsReport) { o.line("meter limits", r) }

func (o *scriptOut) SetCommands(agent string, cmds []model.Command) error {
	o.line("remembered "+agent, cmds)
	return o.memModes.SetCommands(agent, cmds)
}

// pruned is v, decoded JSON, without its zero values, and its times in
// UTC. An empty list stays: an event with one says something, one with none
// doesn't.
func pruned(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for k, e := range v {
			if e = pruned(e); e == nil {
				delete(v, k)
			} else {
				v[k] = e
			}
		}
		if len(v) == 0 {
			return nil
		}
	case []any:
		for i, e := range v {
			v[i] = pruned(e)
		}
	case string:
		if v == "" || strings.HasPrefix(v, "0001-01-01T00:00:00") {
			return nil
		}
		if at, err := time.Parse(time.RFC3339Nano, v); err == nil {
			return at.UTC().Format("2006-01-02 15:04:05.999")
		}
	case float64:
		if v == 0 {
			return nil
		}
	case bool:
		if !v {
			return nil
		}
	}
	return v
}

// playScript plays script to a chat of k and returns it with what came of
// each line.
func playScript(t *testing.T, k *kind, script []byte) string {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	defer func() { // what follows a command or a workflow ends with the test
		stop()
		synctest.Wait()
	}()
	o := &scriptOut{memModes: memModes{}}
	told := make(chan struct{}, 1)
	c := &chat{svc: &Service{remembered: o, sessions: o, meter: o, ctx: ctx}, id: "c1", sid: "s1", agent: &fakeAgent{}, kind: k,
		copies: o, copiesOn: func() bool { return true }, unsaved: map[string]bool{}, children: map[string]*child{}, optionsTold: told,
		publish: o.event, record: model.ChatRecord{ID: "c1", Folder: "/bakery"}}
	for raw := range bytes.Lines(script) {
		line, ok := strings.CutPrefix(strings.TrimRight(string(raw), "\n"), "> ")
		if !ok {
			continue
		}
		o.mu.Lock()
		o.out.WriteString("> " + line + "\n")
		o.mu.Unlock()
		scriptLine(t, c, o, line)
		synctest.Wait()
		select {
		case <-told:
			o.line("options told", true)
		default:
		}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.out.String()
}

// scriptLine does one line of a script, without its "> ".
func scriptLine(t *testing.T, c *chat, o *scriptOut, line string) {
	t.Helper()
	word, rest, _ := strings.Cut(line, " ")
	sid := acp.SessionID("s1")
	switch word {
	case "pass":
		d, err := time.ParseDuration(rest)
		testcheck.NoErr(t, err)
		time.Sleep(d)
		return
	case "on":
		s, u, _ := strings.Cut(rest, " ")
		sid, line = acp.SessionID(s), u
	case "ext":
		method, params, _ := strings.Cut(rest, " ")
		if err := c.ExtNotification(t.Context(), method, json.RawMessage(params)); err != nil {
			o.line("ignored", err.Error())
		}
		return
	}
	if strings.HasPrefix(line, "{") {
		n := acp.SessionNotification{SessionID: sid}
		testcheck.NoErr(t, json.Unmarshal([]byte(line), &n.Update))
		testcheck.NoErr(t, c.SessionUpdate(t.Context(), &n))
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch word {
	case "user":
		id, text, _ := strings.Cut(rest, " ")
		c.addLocked(model.Item{ID: id, Kind: model.UserMessage, Text: text})
	case "turn": // as startLocked has it
		c.op, c.started, c.promptTold, c.turnFrom = opTurn, time.Now(), true, max(len(c.items)-1, 0)
		c.endOwnTurnLocked(model.NotEnded, "")
		c.answeredLocked()
	case "rest":
		c.op, c.started = opNone, time.Time{}
		c.goesOnLocked()
	case "replay":
		c.op, c.replaying = opReopen, true
	case "replayed":
		o.line("replay", c.replay)
		o.line("replay sent", c.replaySent)
		c.op, c.replaying, c.replay, c.replaySent = opNone, false, nil, nil
	case "outlived":
		c.outlived = !c.outlived
	case "end":
		for _, it := range c.items {
			o.line("item", it)
		}
		ids := make([]string, 0, len(c.unsaved))
		for id := range c.unsaved {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		o.line("chat", map[string]any{"own": c.ownTurn, "noted": c.ownNoted, "told": c.ownTold, "titled": c.titled, "unsaved": ids,
			"model": c.modelLocked(), "costed": c.costed, "before": c.spentBefore, "usage": c.usage, "config": c.config, "commands": c.commands,
			"answering": c.answering.calls, "tasks": len(c.tasks), "status": c.statusLocked()})
	default:
		t.Fatalf("no such line in a script: %q", line)
	}
}
