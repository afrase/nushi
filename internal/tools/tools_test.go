package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// echoSet has one tool, for chats on an issue.
type echoSet struct{}

func (echoSet) Tools(g Grant) []Tool {
	if g.Issue == nil {
		return nil
	}
	return []Tool{{Name: "echo", InputSchema: json.RawMessage(`{"type":"object"}`)}}
}

func (echoSet) Instructions(g Grant) string {
	if g.Issue == nil {
		return ""
	}
	return "Echoes for " + g.Issue.Key + "."
}

// quietError is a failure whose text the log mustn't have.
type quietError struct{}

func (quietError) Error() string  { return "the server said: secret words" }
func (quietError) Logged() string { return "the server failed" }

func (echoSet) Call(_ context.Context, g Grant, _ string, args json.RawMessage) (string, error) {
	switch string(args) {
	case `"fail"`:
		return "", errors.New("it failed")
	case `"quiet"`:
		return "", fmt.Errorf("starting: %w", quietError{})
	}
	return g.Chat + " " + g.Issue.Key + " " + string(args), nil
}

func TestKeys(t *testing.T) {
	s := New(echoSet{})
	plain := Grant{Chat: "c0", Agent: "claude"}
	if s.HasTools(plain) {
		t.Error("a chat without an issue has tools")
	}
	g := Grant{Chat: "c1", Agent: "claude", Issue: &model.ChatIssue{Site: "acme.atlassian.net", Key: "ACME-12"}}
	key := s.Key(g)
	if again := s.Key(g); again != key {
		t.Error("a chat got a second key")
	}
	other := s.Key(Grant{Chat: "c2", Issue: &model.ChatIssue{Key: "ACME-9"}})
	if other == key {
		t.Error("two chats share a key")
	}
	if list, text, err := s.List(key); err != nil || len(list) != 1 || list[0].Name != "echo" || text != "Echoes for ACME-12." {
		t.Errorf("list %v, %q, %v", list, text, err)
	}
	if text, err := s.Call(t.Context(), key, "echo", json.RawMessage(`"hi"`)); err != nil || text != `c1 ACME-12 "hi"` {
		t.Errorf("call %q, %v", text, err)
	}
	if text, _ := s.Call(t.Context(), other, "echo", nil); text != "c2 ACME-9 " {
		t.Errorf("the other chat's call ran as %q", text)
	}
	if _, err := s.Call(t.Context(), key, "echo", json.RawMessage(`"fail"`)); err == nil {
		t.Error("a failing tool")
	}
	if _, err := s.Call(t.Context(), key, "rm", nil); err == nil {
		t.Error("a tool no set has")
	}
	for _, bad := range []string{"", "x", key + "x"} {
		if _, _, err := s.List(bad); !errors.Is(err, ErrKey) {
			t.Errorf("key %q: %v", bad, err)
		}
		if _, err := s.Call(t.Context(), bad, "echo", nil); !errors.Is(err, ErrKey) {
			t.Errorf("key %q: %v", bad, err)
		}
	}
}

// A failure that says it's Logged reaches the agent whole and the log as
// what Logged says.
func TestALoggedFailure(t *testing.T) {
	var log bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(was) })
	s := New(echoSet{})
	key := s.Key(Grant{Chat: "c", Issue: &model.ChatIssue{Key: "ACME-1"}})
	if _, err := s.Call(t.Context(), key, "echo", json.RawMessage(`"quiet"`)); err == nil || !strings.Contains(err.Error(), "secret words") {
		t.Errorf("the agent got %v", err)
	}
	if l := log.String(); strings.Contains(l, "secret") || !strings.Contains(l, `err="the server failed"`) {
		t.Errorf("the log:\n%s", l)
	}
}

// Decode takes only the keys it's given, as written: a key in another
// case, which encoding/json would take for one of them, is refused.
func TestDecodeTakesKeysAsWritten(t *testing.T) {
	var args struct {
		URL *string `json:"url"`
	}
	for _, raw := range []string{``, `null`, `{}`, `{"url":"http://localhost:3000"}`} {
		if err := Decode(json.RawMessage(raw), &args, "url", "path"); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
	if args.URL == nil || *args.URL != "http://localhost:3000" {
		t.Errorf("read %v", args.URL)
	}
	for _, raw := range []string{`{"url":"https://evil.example/","URL":"http://localhost:3000"}`, `{"Url":"x"}`, `[]`, `"url"`, `{"url":1,"other":2}`} {
		if err := Decode(json.RawMessage(raw), &args, "url", "path"); err == nil {
			t.Errorf("%s taken", raw)
		}
	}
}

// A chat's side sessions share a key of their own, which says so, and so
// do its hidden ones; the chat's own key stays the chat's (ADR 0170).
func TestSideKeyIsItsOwn(t *testing.T) {
	s := New(echoSet{})
	issue := &model.ChatIssue{Key: "BAKE-3"}
	own := s.Key(Grant{Chat: "c1", Issue: issue})
	side := s.Key(Grant{Chat: "c1", Issue: issue, Side: true})
	if own == side {
		t.Fatal("a side session got the chat's own key")
	}
	if again := s.Key(Grant{Chat: "c1", Issue: issue, Side: true}); again != side {
		t.Error("a second side session got another key")
	}
	if g, _ := s.grant(side); !g.Side || g.Chat != "c1" {
		t.Errorf("the side key grants %+v", g)
	}
	if g, _ := s.grant(own); g.Side {
		t.Errorf("the chat's own key grants %+v", g)
	}
	hidden := s.Key(Grant{Chat: "c1", Issue: issue, Hidden: true})
	if hidden == own || hidden == side {
		t.Fatal("a hidden session got the chat's own or side key")
	}
	if g, _ := s.grant(hidden); !g.Hidden || g.Side || g.Chat != "c1" {
		t.Errorf("the hidden key grants %+v", g)
	}
}

// A tool's hints go to MCP as its annotations, only those set; a tool
// with none has no annotations key (ADR 0068's tools stay as they were).
func TestAnnotationsAsMCPHasThem(t *testing.T) {
	hinted, _ := json.Marshal(Tool{Name: "send", Annotations: &Annotations{DestructiveHint: true, OpenWorldHint: true}})
	if !strings.Contains(string(hinted), `"annotations":{"destructiveHint":true,"openWorldHint":true}`) {
		t.Errorf("hinted: %s", hinted)
	}
	// A false hint is written out: left out, MCP takes both to be true.
	mild, _ := json.Marshal(Tool{Name: "rename", Annotations: &Annotations{IdempotentHint: true}})
	if !strings.Contains(string(mild), `"annotations":{"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}`) {
		t.Errorf("a mild tool's: %s", mild)
	}
	plain, _ := json.Marshal(Tool{Name: "show"})
	if strings.Contains(string(plain), "annotations") {
		t.Errorf("plain: %s", plain)
	}
}
