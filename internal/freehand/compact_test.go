package freehand

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/testcheck"
)

// compactBridge is a bridge whose Compact is run, with one session opened.
func compactBridge(t *testing.T, fake *fakeFreehand, run func(ctx context.Context, folder, keep string) (compacted, error)) (*acp.AgentConn, *acptest.Client, acp.SessionID) {
	t.Helper()
	child, _ := fakeChild(t, fake)
	c := acptest.Connect(t, func(in io.Reader, out io.Writer) {
		Serve(in, out, Config{Home: fake.home, ErrOut: io.Discard, StartChild: child, Compact: run})
	})
	if _, err := c.Initialize(t.Context(), &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		t.Fatal(err)
	}
	ns, err := c.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: t.TempDir(), MCPServers: []acp.MCPServer{}})
	if err != nil {
		t.Fatal(err)
	}
	return c.AgentConn, c.Client, ns.SessionID
}

// compactions are the statuses and texts of the compactions the client
// was shown.
func compactions(rec *acptest.Client) (out []string) {
	for _, n := range rec.Updates() {
		if c := n.Update.ToolCall; c != nil && c.Title == compactTitle {
			out = append(out, string(c.Status))
		}
		if u := n.Update.ToolCallUpdate; u != nil && strings.HasPrefix(string(u.ToolCallID), "compaction-") {
			out = append(out, string(u.Status)+": "+u.Content[0].Content.Content.Text.Text)
		}
	}
	return out
}

// /compact is Freehand's own compaction run beside its idle process, which
// gets no prompt; the context then shows Freehand's estimate until the
// model is called again.
func TestCompact(t *testing.T) {
	fake := newFakeFreehand(t.TempDir())
	var turns int
	fake.prompted = func(_ context.Context, sid acp.SessionID) {
		turns++
		writeFill(t, fake.home, sid, 9000*turns, 10000)
	}
	var folder, kept string
	conn, rec, sid := compactBridge(t, fake, func(_ context.Context, f, keep string) (compacted, error) {
		folder, kept = f, keep
		return compacted{Summary: "The beds are drawn.", Tokens: 400}, nil
	})
	say(t, conn, sid)
	resp, err := conn.Prompt(t.Context(), ask(sid, " /compact the bed sizes\n"))
	if err != nil || resp.StopReason != acp.StopReasonEndTurn || resp.Usage == nil || resp.Usage.TotalTokens != 0 {
		t.Fatalf("answered %+v, %v", resp, err)
	}
	if want := filepath.Join(fake.home, "sessions", string(sid)); folder != want || kept != "the bed sizes" || turns != 1 {
		t.Errorf("compacted %q keeping %q, after %d turns", folder, kept, turns)
	}
	if got, want := compactions(rec), []string{"in_progress", "completed: The beds are drawn."}; !slices.Equal(got, want) {
		t.Errorf("shown as %q", got)
	}
	say(t, conn, sid)
	if got, want := fills(rec), []sessionUsage{{used: 9000, size: 10000}, {used: 400, size: 10000}, {used: 18000, size: 10000}}; !slices.Equal(got, want) {
		t.Errorf("usage %v, want %v", got, want)
	}
	if _, err := conn.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid, Cwd: t.TempDir(), MCPServers: []acp.MCPServer{}}); err != nil {
		t.Fatal(err)
	}
	var listed int
	for _, n := range rec.Updates() {
		if u := n.Update.AvailableCommandsUpdate; u != nil && len(u.AvailableCommands) == 1 && u.AvailableCommands[0].Name == "compact" {
			listed++
		}
	}
	if listed != 2 {
		t.Errorf("listed %d times, want after session/new and session/load", listed)
	}
}

func TestCompactSaysWhyNot(t *testing.T) {
	key := "sk-" + strings.Repeat("a1", 12)
	for _, run := range []func(context.Context, string, string) (compacted, error){
		func(context.Context, string, string) (compacted, error) { return compacted{Error: "too short"}, nil },
		func(context.Context, string, string) (compacted, error) { return compacted{}, errors.New("too short") },
		func(context.Context, string, string) (compacted, error) {
			return compacted{Error: "too short " + key}, nil
		},
	} {
		conn, rec, sid := compactBridge(t, newFakeFreehand(t.TempDir()), run)
		if _, err := conn.Prompt(t.Context(), ask(sid, "/compact")); err != nil {
			t.Fatal(err)
		}
		got := compactions(rec)
		if len(got) != 2 || got[0] != "in_progress" || !strings.HasPrefix(got[1], "failed: too short") || strings.Contains(got[1], key) {
			t.Errorf("shown as %q", got)
		}
	}
}

// A Stop ends the compaction, not a turn of Freehand's, and the chat goes
// on after it.
func TestStopEndsACompaction(t *testing.T) {
	fake := newFakeFreehand(t.TempDir())
	fake.cancelled = make(chan acp.SessionID, 1)
	running := make(chan struct{})
	conn, rec, sid := compactBridge(t, fake, func(ctx context.Context, _, _ string) (compacted, error) {
		close(running)
		<-ctx.Done()
		return compacted{}, ctx.Err()
	})
	go func() {
		<-running
		_ = conn.Cancel(context.Background(), &acp.CancelNotification{SessionID: sid})
	}()
	resp, err := conn.Prompt(t.Context(), ask(sid, "/compact"))
	if err != nil || resp.StopReason != acp.StopReasonCancelled {
		t.Fatalf("answered %+v, %v", resp, err)
	}
	if got, want := compactions(rec), []string{"in_progress", "failed: Compaction cancelled"}; !slices.Equal(got, want) {
		t.Errorf("shown as %q", got)
	}
	say(t, conn, sid)
	if len(fake.cancelled) != 0 {
		t.Error("Freehand was told to stop")
	}
}

func TestAsksCompact(t *testing.T) {
	for text, want := range map[string]string{"/compact": "", "/compact  the beds ": "the beds", "/compact\nthe beds": "the beds",
		"/compacted": "no", "compact": "no", "please /compact": "no"} {
		keep, ok := asksCompact(ask("s", text).Prompt)
		if ok != (want != "no") || ok && keep != want {
			t.Errorf("%q: %q, %v", text, keep, ok)
		}
	}
	two := slices.Concat(ask("s", "/compact").Prompt, ask("s", "beds").Prompt)
	if _, ok := asksCompact(two); ok {
		t.Error("a prompt with something attached is a command")
	}
}

func TestPythonOf(t *testing.T) {
	bin := filepath.Join(t.TempDir(), CLI)
	for script, want := range map[string]string{
		"#!/opt/garden/bin/python\nimport sys\n":                                  "/opt/garden/bin/python",
		"#!/opt/garden/bin/python3.14\n":                                          "/opt/garden/bin/python3.14",
		"#!/bin/sh\n'''exec' '/opt/the garden/bin/python' \"$0\" \"$@\"\n' '''\n": "/opt/the garden/bin/python",
		"#!/bin/sh\n'''exec' /opt/garden/bin/python3 \"$0\" \"$@\"\n' '''\n":      "/opt/garden/bin/python3",
		"#!/bin/sh\nexec /opt/garden/freehand \"$@\"\n":                           "",
		"#!/usr/bin/env python3\n":                                                "",
		"\x7fELF":                                                                 "",
	} {
		testcheck.Write(t, bin, script)
		got, err := pythonOf(bin)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v", script, got, err)
		}
	}
}
