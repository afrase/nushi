package e2e

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/afrase/codex-acp-go/appserver/appservertest"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// limits is what the app gets of agent's account limits now.
func (a *app) limits(agent string) *nushiv1.AccountLimits {
	a.t.Helper()
	for _, l := range must(a.c.GetAccountLimits(a.t.Context(), connect.NewRequest(&nushiv1.GetAccountLimitsRequest{}))).GetAgents() {
		if l.GetAgent() == agent {
			return l
		}
	}
	a.t.Fatalf("no limits of %s", agent)
	return nil
}

// told waits until the app is told that the limits changed.
func (a *app) told(what string) {
	a.t.Helper()
	a.waitFor(what, (*nushiv1.EventsResponse).GetLimitsChanged)
}

// shown is l in a line: each limit's id, name, window, level and how much
// of it is used.
func shown(l *nushiv1.AccountLimits) string {
	out := []string{strings.TrimPrefix(l.GetState().String(), "ACCOUNT_LIMITS_STATE_")}
	for _, w := range l.GetLimits() {
		used := "-"
		if w.Utilization != nil {
			used = fmt.Sprintf("%.0f%%", 100*w.GetUtilization())
		}
		out = append(out, strings.TrimPrefix(strings.Join([]string{w.GetId(), w.GetName(), w.GetWindow(), strings.TrimPrefix(w.GetLevel().String(), "ACCOUNT_LIMIT_LEVEL_"), used}, "/"), "/"))
	}
	return strings.Join(out, " ")
}

// Codex's limits through its real Go agent: one look has the agent of an
// awake chat asked, beside whatever it does, and a turn's own news of a
// window changes that window alone. They are there after a restart as they
// were seen, with nobody awake to ask. A paired device gets none of it.
func TestCodexAccountLimits(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	phone := openAt(t, d.devices)
	if got := a.limits("codex"); shown(got) != "NO_CHAT" || got.GetRefreshing() {
		t.Errorf("before any chat: %s", testcheck.JSON(t, got))
	}
	a.start(&nushiv1.StartChatRequest{Agent: "codex", Folder: t.TempDir()})
	resetSec := time.Now().Add(time.Hour).Unix()
	d.codexes.mu.Lock()
	codex := d.codexes.fakes[0]
	d.codexes.mu.Unlock()
	codex.On("account/rateLimits/read", appservertest.Reply(map[string]any{
		"rateLimits": map[string]any{"limitId": "codex", "primary": map[string]any{"usedPercent": 86, "windowDurationMins": 300, "resetsAt": resetSec}},
		"rateLimitsByLimitId": map[string]any{
			"codex": map[string]any{"limitId": "codex", "primary": map[string]any{"usedPercent": 86, "windowDurationMins": 300, "resetsAt": resetSec},
				"secondary": map[string]any{"usedPercent": 63, "windowDurationMins": 10080}},
			"codex_rye": map[string]any{"limitId": "codex_rye", "limitName": "Rye", "primary": map[string]any{"usedPercent": 2, "windowDurationMins": 60}},
		}}))
	if got := a.limits("codex"); !got.GetRefreshing() && shown(got) == "NO_CHAT" {
		t.Errorf("a look with a chat awake: %s", testcheck.JSON(t, got))
	}
	a.told("the limits asked for")
	got := a.limits("codex")
	if want := "READ codex//primary/NEAR/86% codex//secondary/OK/63% codex_rye/Rye/primary/OK/2%"; shown(got) != want {
		t.Errorf("read %s, want %s", shown(got), want)
	}
	if w := got.GetLimits()[0]; w.GetWindowMinutes() != 300 || w.GetResetsAt() != resetSec*1000 || w.GetSeen() == 0 || w.GetStaleAt() != w.GetResetsAt() {
		t.Errorf("the 5 hours: %s", testcheck.JSON(t, w))
	}
	if w := got.GetLimits()[1]; w.GetWindowMinutes() != 10080 || w.GetResetsAt() != 0 || w.GetStaleAt() != w.GetSeen()+6*60*60*1000 {
		t.Errorf("the week: %s", testcheck.JSON(t, w))
	}

	codex.Notify("account/rateLimits/updated", map[string]any{"rateLimits": map[string]any{"limitId": "codex",
		"primary": map[string]any{"usedPercent": 100, "windowDurationMins": 300, "resetsAt": resetSec}}})
	a.told("the news with a turn")
	codex.Notify("account/rateLimits/updated", map[string]any{"rateLimits": map[string]any{"limitId": "codex_rye", "primary": map[string]any{"usedPercent": 3}}})
	a.told("news that leaves out what the limit is called")
	want := "codex//primary/REACHED/100% codex//secondary/OK/63% codex_rye/Rye/primary/OK/3%"
	if got = a.limits("codex"); shown(got) != "READ "+want || got.GetLimits()[2].GetWindowMinutes() != 60 {
		t.Errorf("told %s, want %s", testcheck.JSON(t, got), want)
	}
	if n := len(codex.Calls("account/rateLimits/read")); n != 1 {
		t.Errorf("asked %d times", n)
	}
	older := must(a.c.GetUsage(t.Context(), connect.NewRequest(&nushiv1.GetUsageRequest{}))).GetLimits()
	if len(older) != 3 || older[0].GetKind() != "five_hour" || older[0].GetStatus() != "rejected" || older[1].GetKind() != "seven_day" {
		t.Errorf("an older app's: %s", testcheck.JSON(t, older))
	}

	a = d.reopen(t)
	kept := a.limits("codex")
	if shown(kept) != "NO_CHAT "+want || kept.GetLimits()[1].GetSeen() != got.GetLimits()[1].GetSeen() {
		t.Errorf("after a restart: %s, seen %d, want %d", shown(kept), kept.GetLimits()[1].GetSeen(), got.GetLimits()[1].GetSeen())
	}

	phone.settledWithoutLimits()
	_, err := openAt(t, d.devices).c.GetAccountLimits(t.Context(), connect.NewRequest(&nushiv1.GetAccountLimitsRequest{}))
	if ce := new(connect.Error); !errors.As(err, &ce) || ce.Code() != connect.CodePermissionDenied {
		t.Errorf("the phone's call: %v", err)
	}
}

// A sign-out that Codex tells of while it reads the limits counts: the
// answer is of the login before, and brings nothing of it back.
func TestCodexSignsOutWhileAsked(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	a.start(&nushiv1.StartChatRequest{Agent: "codex", Folder: t.TempDir()})
	d.codexes.mu.Lock()
	codex := d.codexes.fakes[0]
	d.codexes.mu.Unlock()
	answer := make(chan struct{})
	codex.On("account/rateLimits/read", func(json.RawMessage) (any, error) {
		<-answer
		return map[string]any{"rateLimits": map[string]any{"limitId": "codex", "primary": map[string]any{"usedPercent": 15, "windowDurationMins": 300}}}, nil
	})
	a.limits("codex")
	_, err := codex.Await(t.Context(), "account/rateLimits/read", 0)
	testcheck.NoErr(t, err)
	// From here on it is signed out, and refuses the read the last look asks for.
	codex.On("account/rateLimits/read", appservertest.Fail(-32600, "codex account authentication required to read rate limits", nil))
	codex.On("account/read", appservertest.Reply(map[string]any{"account": nil, "requiresOpenaiAuth": true}))
	codex.Notify("account/updated", map[string]any{"authMode": nil, "planType": nil})
	a.told("the sign-out")
	if got := a.limits("codex"); shown(got) != "SIGNED_OUT" || !got.GetRefreshing() {
		t.Errorf("signed out: %s", testcheck.JSON(t, got))
	}
	close(answer)
	a.told("the answer")
	if got := a.limits("codex"); shown(got) != "SIGNED_OUT" {
		t.Errorf("after the answer: %s", testcheck.JSON(t, got))
	}
}

// settledWithoutLimits reads what a, whose daemon has stopped, was sent:
// no word of the limits.
func (a *app) settledWithoutLimits() {
	a.t.Helper()
	n := 0
	for e := range a.events {
		n++
		if e.GetLimitsChanged() {
			a.t.Error("the phone was told that the limits changed")
		}
	}
	if n == 0 {
		a.t.Error("the phone was sent nothing at all")
	}
}

// Claude's limits through its real Go agent: read between turns with no
// prompt sent, so the chat's transcript has nothing of it.
func TestClaudeAccountLimits(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	d.claudes.mu.Lock()
	d.claudes.plan = `{"subscription_type":"max","rate_limits_available":true,"rate_limits":{"five_hour":{"utilization":47,"resets_at":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"},` +
		`"seven_day":{"utilization":42,"resets_at":null},"seven_day_opus":null,"model_scoped":[{"display_name":"Rye","utilization":100,"resets_at":null}]}}`
	d.claudes.mu.Unlock()
	id := a.start(&nushiv1.StartChatRequest{Agent: "claude", Folder: t.TempDir()})
	a.limits("claude")
	a.told("the limits asked for")
	if got, want := a.limits("claude"), "READ /five_hour/OK/47% /seven_day/OK/42% Rye/Rye/model_scoped/REACHED/100%"; shown(got) != want {
		t.Errorf("read %s, want %s", shown(got), want)
	}
	if s := a.get(id); len(s.GetItems()) != 0 || s.GetStatus().GetBusy() {
		t.Errorf("the chat: %s", testcheck.JSON(t, s))
	}
	d.claudes.mu.Lock()
	sent := strings.Join(d.claudes.fakes[0].Responded(), "\n")
	d.claudes.mu.Unlock()
	if strings.Contains(sent, `"type":"user"`) || strings.Count(sent, `"get_usage"`) != 1 {
		t.Errorf("claude was sent\n%s", sent)
	}
}
