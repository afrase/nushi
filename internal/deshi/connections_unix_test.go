//go:build unix

package deshi

import (
	"cmp"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// No test here stores a key: that would be in the keychain of whoever runs
// it. A variable has the key, or the key is one that is refused before.

// greenhouse is a second server beside garden's, with one model.
func greenhouse(t *testing.T) *httptest.Server {
	t.Helper()
	s := fake.New()
	s.SetModels(fake.Model{ID: "moss-1", Name: "Moss", Window: 100_000, Output: 8000})
	web := httptest.NewServer(s)
	t.Cleanup(web.Close)
	return web
}

func modelsOf(options []model.ConfigOption) string {
	var out []string
	for _, v := range options[0].Values {
		out = append(out, v.Value)
	}
	return strings.Join(out, " ")
}

// A connection made in Settings: the address may be pasted with its /v1,
// the test gives the models, and a chat that is open offers them at once.
func TestAConnectionIsAddedAndTested(t *testing.T) {
	g := newGarden(t)
	g.chat()
	web := greenhouse(t)
	c, err := g.host.SaveConnection(model.Connection{Name: "greenhouse", API: "messages", BaseURL: " " + web.URL + "/v1/ ", KeyEnv: "GARDEN_KEY",
		Typed: []model.TypedModel{{ID: "fern-9", Window: 5000, Output: 400}}}, nil, true)
	testcheck.NoErr(t, err)
	if c.BaseURL != web.URL || c.ModelsURL != web.URL+"/v1/models" || c.Models != 1 || c.HasKey || len(c.Typed) != 1 || c.Typed[0].Window != 5000 {
		t.Errorf("it is kept as %+v", c)
	}
	r, err := g.host.TestConnection(t.Context(), "greenhouse")
	testcheck.NoErr(t, err)
	if r != (model.ConnectionTest{Models: 2}) {
		t.Errorf("the test says %+v", r)
	}
	g.until("the new models", func(e model.AgentEvent) bool {
		o, ok := e.(model.OptionsListed)
		return ok && modelsOf(o.Options) == "shed/rose-1 shed/fern-1 greenhouse/moss-1 greenhouse/fern-9"
	})
	all, err := g.host.Connections()
	testcheck.NoErr(t, err)
	if len(all) != 2 || all[0].Name != "shed" || all[1].Models != 2 {
		t.Errorf("listed are %+v", all)
	}
	if _, err := g.host.SaveConnection(model.Connection{Name: "greenhouse", API: "messages"}, nil, true); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("a name that is taken: %v", err)
	}
}

// A change keeps what only the file has. On another server the headers go,
// which may hold a secret.
func TestAConnectionIsChanged(t *testing.T) {
	g := newGarden(t)
	lib, err := g.host.harness()
	testcheck.NoErr(t, err)
	all, err := lib.Connections()
	testcheck.NoErr(t, err)
	all[0].Headers, all[0].Reasoning = map[string]string{"X-Bed": "3"}, "thoughts"
	testcheck.NoErr(t, lib.SaveConnection(all[0]))

	c := model.Connection{Name: "shed", API: "messages", BaseURL: all[0].BaseURL, KeyEnv: "OTHER_KEY"}
	saved, err := g.host.SaveConnection(c, nil, false)
	testcheck.NoErr(t, err)
	if !saved.Headers || saved.KeyEnv != "OTHER_KEY" || saved.Models != 2 {
		t.Errorf("on the same server: %+v", saved)
	}
	c.BaseURL = "https://greenhouse.example"
	saved, err = g.host.SaveConnection(c, nil, false)
	testcheck.NoErr(t, err)
	if saved.Headers || saved.Models != 0 {
		t.Errorf("on another server: %+v", saved)
	}
	if all, err = lib.Connections(); err != nil || all[0].Reasoning != "thoughts" {
		t.Errorf("the file lost what Nushi doesn't show: %+v, %v", all, err)
	}
	c.BaseURL = "https://api.anthropic.com/v1/"
	if saved, err = g.host.SaveConnection(c, nil, false); err != nil || saved.BaseURL != "" {
		t.Errorf("the vendor's own address: %+v, %v", saved, err)
	}
	c.Name = "attic"
	if _, err := g.host.SaveConnection(c, nil, false); err == nil {
		t.Error("a connection that isn't there was changed")
	}
}

// What is refused is refused without its words: a key may be pasted
// anywhere. An Add that failed over its key leaves nothing behind.
func TestAConnectionIsRefused(t *testing.T) {
	g := newGarden(t)
	for name, bad := range map[string]struct {
		model.Connection

		key string
	}{
		"a name":       {Connection: model.Connection{Name: madeUp + " "}},
		"an API":       {Connection: model.Connection{API: madeUp}},
		"an address":   {Connection: model.Connection{BaseURL: "https://me:" + madeUp + "@pond.example"}},
		"a variable":   {Connection: model.Connection{KeyEnv: madeUp}},
		"a model":      {Connection: model.Connection{Typed: []model.TypedModel{{ID: madeUp, Window: -1}}}},
		"a long model": {Connection: model.Connection{Typed: []model.TypedModel{{ID: strings.Repeat(madeUp, 20)}}}},
		"a key":        {key: madeUp + " and more"},
		"a long key":   {key: strings.Repeat(madeUp, 1000)},
	} {
		c := bad.Connection
		c.Name, c.API = cmp.Or(c.Name, "pond"), cmp.Or(c.API, "messages")
		if _, err := g.host.SaveConnection(c, []byte(bad.key), true); err == nil || strings.Contains(err.Error(), madeUp) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if all, err := g.host.Connections(); err != nil || len(all) != 1 {
		t.Errorf("left are %+v, %v", all, err)
	}
}

// What a test says of a server that gives no list.
func TestAConnectionThatDoesNotWork(t *testing.T) {
	g := newGarden(t)
	answer := http.StatusNotFound
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(answer)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"x","message":"The gate is shut for ` + madeUp + `"}}`))
	}))
	t.Cleanup(web.Close)
	c := model.Connection{Name: "gate", API: "messages", BaseURL: web.URL, KeyEnv: "GARDEN_KEY", Typed: []model.TypedModel{{ID: "ivy-1"}}}
	_, err := g.host.SaveConnection(c, nil, true)
	testcheck.NoErr(t, err)
	tested := func() model.ConnectionTest {
		t.Helper()
		r, err := g.host.TestConnection(t.Context(), "gate")
		testcheck.NoErr(t, err)
		if strings.Contains(r.Problem, madeUp) {
			t.Errorf("the key is in %q", r.Problem)
		}
		return r
	}
	if r := tested(); !r.NoList || r.Models != 1 || r.Problem != "The server has no such model or address: "+web.URL+"/v1/models: The gate is shut for [key]" {
		t.Errorf("with no list: %+v", r)
	}
	answer = http.StatusUnauthorized
	if r := tested(); r.NoList || !strings.HasPrefix(r.Problem, "The server refused the key: The gate is shut") {
		t.Errorf("with a wrong key: %+v", r)
	}
	c.KeyEnv = "NO_SUCH_KEY"
	_, err = g.host.SaveConnection(c, nil, false)
	testcheck.NoErr(t, err)
	if r := tested(); r.Problem != "The variable NO_SUCH_KEY is not set" {
		t.Errorf("without the variable: %+v", r)
	}
	c.KeyEnv, c.BaseURL = "", ""
	_, err = g.host.SaveConnection(c, nil, false)
	testcheck.NoErr(t, err)
	if r := tested(); r.Problem != `The connection "gate" has no key` {
		t.Errorf("without a key: %+v", r)
	}
	if _, err := g.host.TestConnection(t.Context(), "attic"); err == nil {
		t.Error("a connection that isn't there was tested")
	}
}

// A turn that failed over the key, or that didn't start since its
// connection is gone, says that it is over the connection.
func TestAFailureOverTheConnection(t *testing.T) {
	over := func(err error) bool {
		_, ok := errors.AsType[interface {
			error
			AtConnection()
		}](err)
		return ok
	}
	g := newGarden(t,
		fake.HTTPError{Status: http.StatusUnauthorized, Body: `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`},
		fake.HTTPError{Status: http.StatusBadRequest, Body: `{"type":"error","error":{"type":"invalid_request_error","message":"no soil"}}`})
	sid := g.chat()
	if _, err := g.ask(sid, "m1", "Water"); err == nil || !over(err) {
		t.Errorf("a refused key: %v", err)
	}
	if n, ok := endNotice(&view{over: true, how: "failed", why: &harness.Error{Kind: harness.KindKeyRefused}}); !ok || len(n.Options) != 1 {
		t.Errorf("the history says %+v", n)
	}
	if _, err := g.ask(sid, "m2", "Water"); err == nil || over(err) {
		t.Errorf("a wrong request: %v", err)
	}
	testcheck.NoErr(t, g.host.DeleteConnection("shed"))
	_, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words("m3", "Water")})
	if err == nil || !over(err) || !strings.Contains(err.Error(), `"shed" is gone`) {
		t.Errorf("without its connection: %v", err)
	}
}
