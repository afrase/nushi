//go:build unix

package deshi

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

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
	c, err := g.host.SaveConnection(model.Connection{Name: "greenhouse", BaseURL: " " + web.URL + "/v1/ ", KeyEnv: "GARDEN_KEY",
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
	if _, err := g.host.SaveConnection(model.Connection{Name: "greenhouse", BaseURL: web.URL}, nil, true); err == nil || !strings.Contains(err.Error(), "already") {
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

	c := model.Connection{Name: "shed", BaseURL: all[0].BaseURL, KeyEnv: "OTHER_KEY"}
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
	if all, err = lib.Connections(); err != nil {
		t.Fatal(err)
	}
	all[0].Headers = map[string]string{"X-Bed": "3"}
	testcheck.NoErr(t, lib.SaveConnection(all[0]))
	c.BaseURL = "https://Greenhouse.example:443/api"
	if saved, err = g.host.SaveConnection(c, nil, false); err != nil || !saved.Headers {
		t.Errorf("with the port written out: %+v, %v", saved, err)
	}
	c.BaseURL = "https://greenhouse.example:8443"
	if saved, err = g.host.SaveConnection(c, nil, false); err != nil || saved.Headers {
		t.Errorf("on another port: %+v, %v", saved, err)
	}
	if all, err = lib.Connections(); err != nil || all[0].Reasoning != "thoughts" {
		t.Errorf("the file lost what Nushi doesn't show: %+v, %v", all, err)
	}
	c.Name = "attic"
	if _, err := g.host.SaveConnection(c, nil, false); err == nil {
		t.Error("a connection that isn't there was changed")
	}
}

// A provider that an older version saved with the API it had is automatic, and so
// is one without an address, which was Anthropic's. A save chooses nothing.
func TestAConnectionOfAnOlderVersion(t *testing.T) {
	g := newGarden(t)
	file := filepath.Join(Home(), "connections.json")
	testcheck.Write(t, file, `{"connections": [{"name": "shed", "api": "messages", "url": "`+g.address()+`", "key_env": "GARDEN_KEY"}, {"name": "gate", "api": "messages"}]}`)
	all, err := g.host.Connections()
	testcheck.NoErr(t, err)
	if len(all) != 2 || all[0].API != "" || all[1].API != "" || all[1].BaseURL != "https://api.anthropic.com" {
		t.Fatalf("they are %+v", all)
	}
	all[0].Typed = []model.TypedModel{{ID: "fern-9", Window: 5000}}
	if saved, err := g.host.SaveConnection(all[0], nil, false); err != nil || saved.API != "" || saved.Models != 3 {
		t.Errorf("saved it is %+v, %v", saved, err)
	}
}

// What the user says of single models: a listed one's row stays only while it says
// something, an API that is chosen reaches the library, and what the file has beside
// that isn't touched, unless the model goes with its row.
func TestTypedModels(t *testing.T) {
	g := newGarden(t)
	extra := map[harness.API]json.RawMessage{harness.APIChat: json.RawMessage(`{"seed": 7}`)}
	low, none := harness.Said{Efforts: []string{"low"}}, harness.Said{NoEffort: true}
	g.change(func(c *harness.Connection) {
		c.API, c.Headers, c.Extra, c.Reasoning, c.Silence = "", map[string]string{"X-Bed": "3"}, extra, "thoughts", time.Minute
		c.Models = map[string]harness.Said{"rose-1": low, "fern-1": none, "ivy-9": low}
	})
	all, err := g.host.Connections()
	testcheck.NoErr(t, err)
	c := all[0]
	if want := []model.TypedModel{{ID: "ivy-9"}}; !slices.Equal(c.Typed, want) || !slices.Equal(c.Listed, []model.ListedModel{{ID: "rose-1", Name: "Rose"}, {ID: "fern-1", Name: "fern-1"}}) {
		t.Fatalf("it is %+v", c)
	}
	save := func(rows ...model.TypedModel) harness.Connection {
		t.Helper()
		c.Typed = rows
		saved, err := g.host.SaveConnection(c, nil, false)
		testcheck.NoErr(t, err)
		kept := slices.DeleteFunc(slices.Clone(rows), func(m model.TypedModel) bool { return m == model.TypedModel{ID: "fern-1"} })
		if !slices.Equal(saved.Typed, kept) {
			t.Errorf("the rows are %+v, want %+v", saved.Typed, kept)
		}
		lib, err := g.host.harness()
		testcheck.NoErr(t, err)
		all, err := lib.Connections()
		testcheck.NoErr(t, err)
		return all[0]
	}
	c.API = "responses"
	got := save(model.TypedModel{ID: "fern-1"}, model.TypedModel{ID: "ivy-9", Output: 400}, model.TypedModel{ID: "moss-9"}, model.TypedModel{ID: "rose-1", API: "chat", Window: 5000})
	want := map[string]harness.Said{"rose-1": {API: "chat", Efforts: []string{"low"}}, "fern-1": none, "ivy-9": low}
	if got.API != harness.APIResponses || !reflect.DeepEqual(got.Models, want) || !maps.Equal(got.Limits, map[string]harness.Limits{"rose-1": {Window: 5000}, "ivy-9": {Output: 400}, "moss-9": {}}) {
		t.Errorf("the library has %+v", got)
	}
	c.API = ""
	got = save()
	if got.API != "" || !reflect.DeepEqual(got.Models, map[string]harness.Said{"rose-1": low, "fern-1": none}) || len(got.Limits) != 0 {
		t.Errorf("without the rows the library has %+v", got)
	}
	if got.Headers["X-Bed"] != "3" || !strings.Contains(string(got.Extra[harness.APIChat]), `"seed": 7`) || got.Reasoning != "thoughts" || got.Silence != time.Minute {
		t.Errorf("the file lost what Nushi doesn't show: %+v", got)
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
		"an address":   {Connection: model.Connection{BaseURL: "https://me:" + madeUp + "@pond.example"}},
		"a variable":   {Connection: model.Connection{KeyEnv: madeUp}},
		"an API":       {Connection: model.Connection{API: madeUp}},
		"a model's":    {Connection: model.Connection{Typed: []model.TypedModel{{ID: "ivy-1", API: madeUp}}}},
		"a model":      {Connection: model.Connection{Typed: []model.TypedModel{{ID: madeUp, Window: -1}}}},
		"a long model": {Connection: model.Connection{Typed: []model.TypedModel{{ID: strings.Repeat(madeUp, 20)}}}},
		"a key":        {key: madeUp + " and more"},
		"a long key":   {key: strings.Repeat(madeUp, 1000)},
	} {
		c := bad.Connection
		c.Name, c.BaseURL = cmp.Or(c.Name, "pond"), cmp.Or(c.BaseURL, "https://pond.example")
		if _, err := g.host.SaveConnection(c, []byte(bad.key), true); err == nil || strings.Contains(err.Error(), madeUp) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if all, err := g.host.Connections(); err != nil || len(all) != 1 {
		t.Errorf("left are %+v, %v", all, err)
	}
}

// stored is a connection to garden's server with madeUp in the key store.
func (g *garden) stored() model.Connection {
	g.t.Helper()
	c := model.Connection{Name: "bed", BaseURL: g.address()}
	saved, err := g.host.SaveConnection(c, []byte(madeUp), true)
	testcheck.NoErr(g.t, err)
	if r, err := g.host.TestConnection(g.t.Context(), "bed"); err != nil || r.Models != 2 || !saved.HasKey {
		g.t.Fatalf("it is %+v, and its test says %+v, %v", saved, r, err)
	}
	return c
}

// address is where garden's server is.
func (g *garden) address() string {
	g.t.Helper()
	all, err := g.host.Connections()
	testcheck.NoErr(g.t, err)
	return all[0].BaseURL
}

// A change with a key that can't be one changes nothing: neither the
// address nor the stored key.
func TestAChangeWithABadKey(t *testing.T) {
	g := newGarden(t)
	c := g.stored()
	before := c.BaseURL
	for name, key := range map[string]string{"with its header": "Bearer " + madeUp, "in two lines": madeUp + "\n" + madeUp, "with a letter no key has": madeUp + "ü"} {
		c.BaseURL = "https://greenhouse.example"
		if _, err := g.host.SaveConnection(c, []byte(key), false); err == nil || strings.Contains(err.Error(), madeUp) {
			t.Errorf("%s: %v", name, err)
		}
		all, err := g.host.Connections()
		testcheck.NoErr(t, err)
		if bed := all[1]; bed.BaseURL != before || !bed.HasKey || bed.Models != 2 {
			t.Errorf("%s: it is now %+v", name, bed)
		}
	}
	if _, err := g.host.SaveConnection(c, []byte(" "+madeUp+"\n"), false); err != nil {
		t.Errorf("a key with space around it: %v", err)
	}
}

// A key store that refuses is found out only after the rest was saved: the
// error says that. An Add leaves nothing behind, unless there was a broken
// entry it may have mended.
func TestAKeyStoreThatRefuses(t *testing.T) {
	g := newGarden(t)
	c := g.stored()
	fake.LockKeys(t)
	c.BaseURL = "https://greenhouse.example"
	_, err := g.host.SaveConnection(c, []byte(madeUp), false)
	if err == nil || !strings.HasPrefix(err.Error(), "The connection is saved, but not this key: ") || !strings.Contains(err.Error(), "locked") {
		t.Errorf("a change: %v", err)
	}
	names := func() (names []string) {
		all, _ := g.host.Connections()
		for _, c := range all {
			names = append(names, c.Name)
		}
		return names
	}
	c.Name = "pond"
	if _, err = g.host.SaveConnection(c, []byte(madeUp), true); err == nil || strings.Contains(err.Error(), "is saved") {
		t.Errorf("an Add: %v", err)
	}
	if got := names(); !slices.Equal(got, []string{"shed", "bed"}) {
		t.Errorf("after an Add there are %v", got)
	}

	file := filepath.Join(Home(), "connections.json")
	b, err := os.ReadFile(file)
	testcheck.NoErr(t, err)
	b = bytes.Replace(b, []byte(`"connections": [`), []byte(`"connections": [{"name": "pond", "api": "messages", "silence": "long", "proxy": "p1"},`), 1)
	testcheck.NoErr(t, os.WriteFile(file, b, 0o600))
	if _, err = g.host.SaveConnection(c, []byte(madeUp), true); err == nil || !strings.Contains(err.Error(), "is saved") {
		t.Errorf("an Add over a broken one: %v", err)
	}
	b, err = os.ReadFile(file)
	testcheck.NoErr(t, err)
	if got := names(); !slices.Equal(got, []string{"pond", "shed", "bed"}) || !bytes.Contains(b, []byte(`"proxy"`)) {
		t.Errorf("after an Add over a broken one there are %v in %s", got, b)
	}
}

// A test that still waits for the old server ends when the connection is
// changed or deleted, so its list never takes the place of the new one's.
func TestAChangeEndsTheTest(t *testing.T) {
	g := newGarden(t)
	asked, answer := make(chan struct{}, 2), make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked <- struct{}{}
		<-answer
		_, _ = w.Write([]byte(`{"data": [{"id": "ivy-1"}, {"id": "ivy-2"}]}`))
	}))
	t.Cleanup(slow.Close)
	t.Cleanup(sync.OnceFunc(func() { close(answer) })) // first: Close waits for the answers
	c := model.Connection{Name: "gate", BaseURL: slow.URL, KeyEnv: "GARDEN_KEY"}
	test := func() chan error {
		said := make(chan error, 1)
		go func() {
			_, err := g.host.TestConnection(t.Context(), "gate")
			said <- err
		}()
		select {
		case <-asked:
		case <-time.After(30 * time.Second):
			t.Fatal("the server was not asked")
		}
		return said
	}
	_, err := g.host.SaveConnection(c, nil, true)
	testcheck.NoErr(t, err)
	old := test()
	c.BaseURL = greenhouse(t).URL
	_, err = g.host.SaveConnection(c, nil, false)
	testcheck.NoErr(t, err)
	if err := <-old; !errors.Is(err, errChanged) {
		t.Errorf("the old test says %v", err)
	}
	if r, err := g.host.TestConnection(t.Context(), "gate"); err != nil || r.Models != 1 {
		t.Errorf("the new test says %+v, %v", r, err)
	}

	c.BaseURL = slow.URL
	_, err = g.host.SaveConnection(c, nil, false)
	testcheck.NoErr(t, err)
	old = test()
	testcheck.NoErr(t, g.host.DeleteConnection("gate"))
	if err := <-old; !errors.Is(err, errChanged) {
		t.Errorf("a deleted one's test says %v", err)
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
	c := model.Connection{Name: "gate", BaseURL: web.URL, KeyEnv: "GARDEN_KEY", Typed: []model.TypedModel{{ID: "ivy-1"}}}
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
	if r := tested(); !r.NoList || r.Failure != model.FailedOtherwise || r.Models != 1 || r.Problem != "The server has no such model or address: "+web.URL+"/models: The gate is shut for [key]" {
		t.Errorf("with no list: %+v", r)
	}
	answer = http.StatusUnauthorized
	if r := tested(); r.NoList || r.Failure != model.FailedKeyRefused || !strings.HasPrefix(r.Problem, "The server refused the key: The gate is shut") {
		t.Errorf("with a wrong key: %+v", r)
	}
	for status, want := range map[int]model.ConnectionFailure{
		http.StatusTooManyRequests:     model.FailedBusy,
		http.StatusServiceUnavailable:  model.FailedBusy,
		http.StatusInternalServerError: model.FailedBusy,
		http.StatusPaymentRequired:     model.FailedOtherwise,
		http.StatusBadRequest:          model.FailedOtherwise,
		http.StatusMethodNotAllowed:    model.FailedOtherwise,
	} {
		answer = status
		if r := tested(); r.Failure != want {
			t.Errorf("with a %d: %+v", status, r)
		}
	}
	c.KeyEnv = "NO_SUCH_KEY"
	_, err = g.host.SaveConnection(c, nil, false)
	testcheck.NoErr(t, err)
	if r := tested(); r.Problem != "The variable NO_SUCH_KEY is not set" || r.Failure != model.FailedNoKey {
		t.Errorf("without the variable: %+v", r)
	}
	web.Close()
	c.KeyEnv = ""
	_, err = g.host.SaveConnection(c, nil, false)
	testcheck.NoErr(t, err)
	if r := tested(); r.Problem == "" || r.Failure != model.FailedUnreachable {
		t.Errorf("with nobody there: %+v", r)
	}
	if _, err := g.host.TestConnection(t.Context(), "attic"); err == nil {
		t.Error("a connection that isn't there was tested")
	}
}

// An address is kept as it was before the library looked for the version by
// itself, whatever part of a page it was copied with.
func TestBase(t *testing.T) {
	for address, want := range map[string][2]string{
		"https://garden.example.com//":                        {"https://garden.example.com", "/v1/models"},
		"https://garden.example.com/v1/":                      {"https://garden.example.com", "/v1/models"},
		"https://garden.example.com/v1/chat/completions":      {"https://garden.example.com", "/v1/models"},
		"https://garden.example.com/v1/messages":              {"https://garden.example.com", "/v1/models"},
		"https://garden.example.com/v1/responses":             {"https://garden.example.com", "/v1/models"},
		"https://garden.example.com/api/v1/models":            {"https://garden.example.com/api", "/v1/models"},
		"https://garden.example.com/v2/chat/completions":      {"https://garden.example.com/v2", "/models"},
		"https://garden.example.com/models/chat/completions/": {"https://garden.example.com/models", "/v1/models"},
		"https://garden.example.com/responses":                {"https://garden.example.com/responses", "/v1/models"},
	} {
		if got := base(address); got != want[0] || modelsURL(got) != want[0]+want[1] {
			t.Errorf("%s is kept as %s and asked at %s", address, got, modelsURL(got))
		}
	}
}

// A gateway that takes the key in one of the two headers alone works with an
// address and a key, in a test and in a chat, whose message goes whole.
func TestAGatewayWithItsOwnHeaderForTheKey(t *testing.T) {
	for _, name := range []string{"Authorization", "X-Api-Key"} {
		g := newGarden(t, fake.Reply{fake.Text("Watered.")})
		g.server.SetKeyHeader(name)
		g.stored()
		sid := g.chat()
		g.pick(sid, modelOption, "bed/rose-1")
		if _, err := g.ask(sid, "m1", "Water"); err != nil {
			t.Errorf("a turn with the key in %s: %v", name, err)
		}
	}
}

// A turn that failed over the key, or that didn't start since its
// connection is gone, says that it is over the connection.
func TestAFailureOverTheConnection(t *testing.T) {
	over := func(err error) bool {
		e, ok := errors.AsType[interface {
			error
			MendedAt() []model.Option
		}](err)
		return ok && slices.Equal(e.MendedAt(), model.ToConnections())
	}
	refusal := fake.HTTPError{Status: http.StatusUnauthorized, Body: `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`}
	g := newGarden(t, refusal, refusal, // the key goes in the other header too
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
	if _, err := g.Ask(t.Context(), sid, "What did I water?"); err == nil || !over(err) {
		t.Errorf("a question without its connection: %v", err)
	}
	_, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words("m3", "Water")})
	if err == nil || !over(err) || !strings.Contains(err.Error(), `"shed" is gone`) {
		t.Errorf("without its connection: %v", err)
	}
}
