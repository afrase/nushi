package codexmcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/afrase/codex-acp-go/appserver"

	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/model"
)

// Codex starts each server for at most its startup_timeout_sec, 30 s by
// default, all at once, and answers once the slowest is done
// (docs/facts/codex.md). A check waits that long and checkSlack more, at
// most checkMost.
var (
	startupDefault = 30 * time.Second
	checkSlack     = 15 * time.Second
	checkMost      = 5 * time.Minute
)

// notChecked is a project server's detail: the thread-less check reads
// your config alone.
const notChecked = "Codex checks a project's servers only in a chat here."

// status is one server's in mcpServerStatus/list's answer.
type status struct {
	Name       string  `json:"name"`
	AuthStatus string  `json:"authStatus"`
	ToolsError *string `json:"toolsError"`
}

// Check has Codex start every enabled server of yours (and the managed
// ones) as a new session would, and list their tools (its thread-less
// mcpServerStatus/list, in an empty folder: no folder's config, hooks or
// trust), and returns each one's state by scope and name: "connected";
// "needs_auth" for one that wants a sign-in; or "failed", in Codex's
// words, cleared of that server's env, header and helper values (masked
// again by features/mcp). One that is off isn't reported (its row says
// so), nor one of yours a project's server of its name hides. A
// project's servers are "unknown": only a chat in the folder starts them.
func (c Codex) Check(ctx context.Context, folder string) ([]model.MCPServer, error) {
	readCtx, cancel := context.WithTimeout(ctx, readFor)
	defer cancel()
	s, err := c.start(readCtx, codex.Home(), nil)
	if err != nil {
		return nil, err
	}
	defer s.close()
	layers, err := s.layers(readCtx, folder)
	if err != nil {
		return nil, err
	}
	bound := checkBound(layers)
	ctx, cancel = context.WithTimeout(ctx, bound)
	defer cancel()
	statuses, err := s.statuses(ctx)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return nil, fmt.Errorf("Codex's check took longer than %d s", int(bound.Seconds()))
	case err != nil:
		return nil, err
	}
	return results(layers, statuses), nil
}

// statuses is every page of the thread-less mcpServerStatus/list.
func (s *session) statuses(ctx context.Context) ([]status, error) {
	var out []status
	cursor := ""
	for {
		params := struct {
			Detail string `json:"detail"`
			Cursor string `json:"cursor,omitempty"`
		}{"toolsAndAuthOnly", cursor}
		var page struct {
			Data       []status `json:"data"`
			NextCursor *string  `json:"nextCursor"`
		}
		err := s.call(ctx, "check", "mcpServerStatus/list", params, &page)
		if e, ok := errors.AsType[*appserver.Error](err); ok {
			return nil, configSaid("Codex's check failed", e.Message)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, page.Data...)
		if page.NextCursor == nil || *page.NextCursor == "" || *page.NextCursor == cursor {
			return out, nil
		}
		cursor = *page.NextCursor
	}
}

// server is what a check reads of a server's entry: whether it's on, how
// long Codex gives it to start, and its secrets, which its words are
// cleared of.
type server struct {
	Enabled       *bool             `json:"enabled"`
	StartupSec    *float64          `json:"startup_timeout_sec"`
	StartupMs     *float64          `json:"startup_timeout_ms"`
	Env           map[string]string `json:"env"`
	Headers       map[string]string `json:"http_headers"`
	HeadersHelper *string           `json:"http_headers_helper"`
	BearerToken   *string           `json:"bearer_token"`
	OAuth         struct {
		ClientSecret *string `json:"client_secret"`
	} `json:"oauth"`
}

// parse reads a server's entry; a key of another type than Codex takes
// reads as unset.
func parse(raw json.RawMessage) server {
	var sv server
	_ = json.Unmarshal(raw, &sv) // Codex parsed it: a key of another type reads as unset
	return sv
}

// secrets are the server's values its words may quote.
func (sv server) secrets() []string {
	var out []string
	for _, m := range []map[string]string{sv.Env, sv.Headers} {
		for _, v := range m {
			out = append(out, v)
		}
	}
	for _, v := range []*string{sv.HeadersHelper, sv.BearerToken, sv.OAuth.ClientSecret} {
		if v != nil {
			out = append(out, *v)
		}
	}
	return out
}

// checkBound is how long a check waits: the longest start Codex gives an
// enabled server, at least startupDefault, and checkSlack more, at most
// checkMost.
func checkBound(layers []layer) time.Duration {
	longest := startupDefault
	for _, l := range layers {
		if l.Name.Type == "project" {
			continue
		}
		for _, raw := range l.servers() {
			sv := parse(raw)
			if sv.Enabled != nil && !*sv.Enabled {
				continue
			}
			var d time.Duration
			switch {
			case sv.StartupSec != nil:
				d = time.Duration(*sv.StartupSec * float64(time.Second))
			case sv.StartupMs != nil:
				d = time.Duration(*sv.StartupMs * float64(time.Millisecond))
			}
			longest = max(longest, d)
		}
	}
	return min(longest+checkSlack, checkMost)
}

// results are statuses as the page's states, by scope and name (Check).
func results(layers []layer, statuses []status) []model.MCPServer {
	scope, entries := map[string]string{}, map[string][]json.RawMessage{}
	projects := map[string]bool{}
	var out []model.MCPServer
	for _, l := range layers {
		for name, raw := range l.servers() {
			switch {
			case l.Name.Type == "project":
				if !projects[name] {
					out = append(out, model.MCPServer{Name: name, Scope: "project", State: "unknown", Detail: notChecked})
				}
				projects[name] = true
				continue
			case scope[name] != "": // a higher layer's: the row Codex uses (rows)
			case l.yours():
				scope[name] = "user"
			default:
				scope[name] = "other"
			}
			entries[name] = append(entries[name], raw)
		}
	}
	for _, st := range statuses {
		var hidden []string
		var enabled *bool // the highest layer's that says, as Codex merges them
		for _, raw := range entries[st.Name] {
			sv := parse(raw)
			hidden = append(hidden, sv.secrets()...)
			if enabled == nil {
				enabled = sv.Enabled
			}
		}
		if enabled != nil && !*enabled || projects[st.Name] {
			continue
		}
		r := model.MCPServer{Name: st.Name, Scope: scope[st.Name], State: "connected"}
		if r.Scope == "" {
			r.Scope = "other" // a plugin's, which no file of yours gives
		}
		switch {
		case st.ToolsError == nil:
		case st.AuthStatus == "notLoggedIn":
			r.State = "needs_auth"
		default:
			said, _, _ := strings.Cut(strings.TrimSpace(*st.ToolsError), "\n")
			r.State, r.Detail = "failed", hide(plain(strings.TrimPrefix(said, "MCP startup failed: ")), hidden)
		}
		out = append(out, r)
	}
	return out
}

// transport is the Rust type an HTTP server's failure names (Codex
// 0.172.0: "Send message error Transport [codex_rmcp_client::…<…>]
// error: "), which says nothing to a reader.
var transport = regexp.MustCompile(`Send message error Transport \[[^\]]*\] error: `)

// plain is a failure's words without transport's type names, and without
// the repeat Codex adds at the end ("A: B: B" is "A: B").
func plain(s string) string {
	s = transport.ReplaceAllString(s, "")
	for i := strings.Index(s, ": "); i >= 0; {
		if rest := s[i+2:]; rest != "" && strings.HasSuffix(s[:i], rest) {
			return s[:i]
		}
		next := strings.Index(s[i+2:], ": ")
		if next < 0 {
			break
		}
		i += 2 + next
	}
	return s
}

// hide is s without hidden's values of four characters or more (a
// shorter one would hide parts of words).
func hide(s string, hidden []string) string {
	for _, v := range hidden {
		if len(v) >= 4 {
			s = strings.ReplaceAll(s, v, "••••")
		}
	}
	return s
}
