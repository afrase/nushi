//go:build unix

package deshi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// planted puts a connection with a ChatGPT plan beside garden's, as its files have it
// after that profile's last sign-in. Nothing is in the key store, and OpenAI isn't asked.
func (g *garden) planted(profile string) {
	g.t.Helper()
	home := os.Getenv("DESHI_HOME")
	lib, err := g.host.harness()
	testcheck.NoErr(g.t, err)
	testcheck.NoErr(g.t, lib.SaveConnection(harness.Connection{Name: "plan", Account: harness.AccountChatGPT, API: harness.APIResponses, BaseURL: "https://api.openai.com/v1"}))
	testcheck.NoErr(g.t, os.WriteFile(filepath.Join(home, "chatgpt.json"), []byte(`{"host_id":"urn:uuid:0","accounts":{"plan":`+profile+`}}`), 0o600))
}

func (g *garden) connection(name string) model.Connection {
	g.t.Helper()
	all, err := g.host.Connections()
	testcheck.NoErr(g.t, err)
	i := slices.IndexFunc(all, func(c model.Connection) bool { return c.Name == name })
	if i < 0 {
		return model.Connection{}
	}
	return all[i]
}

func TestAConnectionOnAPlan(t *testing.T) {
	g := newGarden(t)
	g.planted(`{"client_id":"c","email":"rye@bakery.example","sign_in":"s"}`)
	if on := g.connection("plan").ChatGPT; on == nil || !on.SignedIn || on.Email != "rye@bakery.example" || on.NoPlan || on.UsagePage != harness.ChatGPTUsage {
		t.Errorf("signed in: %+v", on)
	}
	if on := g.connection("shed").ChatGPT; on != nil {
		t.Errorf("one with a key: %+v", on)
	}
	g.planted(`{"client_id":"c","email":"rye@bakery.example","no_plan":true}`)
	if on := g.connection("plan").ChatGPT; on == nil || on.SignedIn || !on.NoPlan {
		t.Errorf("without the plan: %+v", on)
	}
	// The library's words, less the name that the row has already.
	for profile, want := range map[string]string{
		`{"client_id":"c"}`:                "Nobody is signed in to ChatGPT: sign in first",
		`{"client_id":"c","no_plan":true}`: "The sign-in does not allow the use of your ChatGPT plan: sign in again and allow it",
	} {
		g.planted(profile)
		got, err := g.host.TestConnection(t.Context(), "plan")
		testcheck.NoErr(t, err)
		if got.Problem != want || got.Failure != model.FailedNoKey {
			t.Errorf("a check of %s: %+v", profile, got)
		}
	}
	testcheck.NoErr(t, g.host.SignOutChatGPT(t.Context(), "plan")) // nobody is
	if err := g.host.SignOutChatGPT(t.Context(), "shed"); err == nil {
		t.Error("one with a key was signed out")
	}
}

// The menu of models says so while the chat is on a plan, with the way to its usage.
func TestThePlanIsNamedAtTheModel(t *testing.T) {
	g := newGarden(t)
	g.planted(`{"client_id":"c"}`)
	sid := g.chat()
	note := func() model.OptionNote {
		s, err := g.session(sid)
		testcheck.NoErr(t, err)
		return s.options()[0].Note
	}
	if got := note(); got != (model.OptionNote{}) {
		t.Errorf("with a key: %+v", got)
	}
	s, err := g.session(sid)
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, s.set(t.Context(), modelOption, "plan/baker-1"))
	want := model.OptionNote{Text: "Using ChatGPT plan", Page: model.Option{ID: harness.ChatGPTUsage, Name: "Manage usage", Kind: "link"}}
	if got := note(); got != want {
		t.Errorf("on the plan: %+v", got)
	}
	if got := model.NoteOfOption(asACP(s.options())[0].Meta); got != want {
		t.Errorf("as the chats read it: %+v", got)
	}
}

func TestFailuresOverAPlan(t *testing.T) {
	limit := &harness.Error{Kind: harness.KindNoMoney, Message: "your ChatGPT plan's limit is reached. See " + harness.ChatGPTUsage}
	ended := &harness.Error{Kind: harness.KindKeyRefused, Message: `the ChatGPT sign-in of the connection "plan" has ended or was taken back: sign in again`}
	credit := &harness.Error{Kind: harness.KindNoMoney, Message: "top up"}
	for _, c := range []struct {
		e     *harness.Error
		words string
		at    []model.Option
	}{
		{limit, "ChatGPT reported a usage limit for Deshi. Check your plan and app limits.", []model.Option{{ID: harness.ChatGPTUsage, Name: "Manage usage", Kind: "link"}}},
		{ended, "the ChatGPT sign-in has ended or was taken back: sign in again", model.ToConnections()},
		{credit, "the account's credit or its spending limit is used up: top up", nil},
	} {
		if got := failure(c.e); got != c.words {
			t.Errorf("%s: %q", c.e.Kind, got)
		}
		n, _ := endNotice(&view{over: true, how: "failed", why: c.e})
		if !slices.Equal(n.Options, c.at) {
			t.Errorf("%s leads to %+v", c.e.Kind, n.Options)
		}
	}
}

// A limit is the same live and in the transcript, even if the message
// doesn't mention ChatGPT or the link. The words alone don't name a limit.
func TestChatGPTLimitNotice(t *testing.T) {
	const (
		code     = "subscription_sharing_usage_limit_exceeded"
		report   = "ChatGPT reported a usage limit for Deshi"
		fallback = report + ". Check your plan and app limits."
		link     = ". See " + harness.ChatGPTUsage
		detail   = report + ". OpenAI says: The daily limit is reached"
	)
	for _, c := range []struct {
		message string
		after   time.Duration
		want    string
	}{
		{"your ChatGPT plan's limit is reached, or the one that you set for Deshi" + link, 0, fallback},
		{report + link, 0, fallback},
		{"", 0, fallback},
		{detail + link, 0, detail + "."},
		{"Daily limit\u202e reached", 0, report + ": Daily limit reached"},
		{"", 30 * time.Second, report + ". OpenAI suggested waiting 30s before retrying."},
		{detail + link, 30 * time.Second, detail + ". OpenAI suggested waiting 30s before retrying."},
	} {
		e := &harness.Error{Kind: harness.KindNoMoney, Code: code, Message: c.message, RetryAfter: c.after}
		want := []model.Option{manageUsage()}
		if got := failure(e); got != c.want || !slices.Equal(mendedAt(e), want) {
			t.Errorf("%q: live: %q, %+v", c.message, got, mendedAt(e))
		}
		n, ok := endNotice(&view{over: true, how: "failed", why: e})
		if !ok || n.Text != "The turn failed: "+c.want || !slices.Equal(n.Options, want) {
			t.Errorf("%q: history: %+v", c.message, n)
		}
	}
	other := &harness.Error{Kind: harness.KindNoMoney, Code: "other", Message: report + link}
	if atPlanLimit(other) {
		t.Error("an unrelated code led to Manage usage")
	}
}

// A sign-in opens the browser, and says why it came to nothing. No connection is left.
func TestASignInThatFails(t *testing.T) {
	g := newGarden(t)
	closed := make(chan struct{})
	g.host.openPage = func(ctx context.Context, page string) error { // the user says no
		defer close(closed)
		at, err := url.Parse(page)
		if err != nil || at.Scheme != "https" || at.Host != "auth.openai.com" {
			return errors.New("that is not OpenAI's page")
		}
		back := at.Query().Get("redirect_uri") + "?" + url.Values{
			"error": {"access_denied"}, "state": {at.Query().Get("state")}, "iss": {"https://auth.openai.com"},
		}.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, back, http.NoBody)
		if err != nil {
			return err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		return resp.Body.Close()
	}
	if _, _, err := g.host.SignInChatGPT(t.Context(), "plan"); err == nil || err.Error() != "The sign-in was declined in the browser" {
		t.Errorf("declined: %v", err)
	}
	<-closed // the sign-in is over before the browser has its answer
	ctx, cancel := context.WithCancel(t.Context())
	g.host.openPage = func(context.Context, string) error { cancel(); return nil }
	if _, _, err := g.host.SignInChatGPT(ctx, "plan"); !errors.Is(err, context.Canceled) {
		t.Errorf("given up: %v", err)
	}
	if _, _, err := g.host.SignInChatGPT(t.Context(), "shed"); err == nil || !strings.Contains(err.Error(), "uses a key") {
		t.Errorf("the name of one with a key: %v", err)
	}
	if c := g.connection("plan"); c.Name != "" {
		t.Errorf("it left %+v", c)
	}
}

// One that leaves a connection is no failure, whatever is wrong with it.
func TestASignInThatLeavesAConnection(t *testing.T) {
	declined := harness.ErrChatGPTDeclined
	for err, want := range map[error]error{nil: nil, harness.ErrChatGPTNoPlan: nil, harness.ErrNotKept: nil, declined: declined} {
		problem, failed := signedIn(err)
		if !errors.Is(failed, want) || (failed == nil) != (want == nil) || (problem != "") != errors.Is(err, harness.ErrNotKept) {
			t.Errorf("%v: %q, %v", err, problem, failed)
		}
	}
}
