//go:build unix

package deshi

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	harness "github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// gate is a gateway before a fake model server, with the headers each
// request had.
type gate struct {
	http.Handler

	takes func(http.Header) bool

	mu  sync.Mutex
	got []string
}

func (g *gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var had []string
	for _, name := range []string{"X-Api-Key", "Authorization"} {
		if v := r.Header.Get(name); v != "" {
			had = append(had, name+" "+v)
		}
	}
	g.mu.Lock()
	g.got = append(g.got, strings.Join(had, ", "))
	g.mu.Unlock()
	if !g.takes(r.Header) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error": {"message": "No Authorization header"}}`))
		return
	}
	g.Handler.ServeHTTP(w, r)
}

// seen are the requests since it was last asked.
func (g *gate) seen() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	got := g.got
	g.got = nil
	return got
}

// A gateway that takes a key only as a bearer token works with a base URL
// and a key alone, in a test and in a chat, whose message goes whole.
func TestAGatewayThatWantsABearer(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Watered.")})
	bearerOnly := &gate{Handler: g.server, takes: func(h http.Header) bool { return h.Get("Authorization") == "Bearer "+madeUp }}
	web := httptest.NewServer(bearerOnly)
	t.Cleanup(web.Close)
	c := model.Connection{Name: "gate", API: "messages", BaseURL: web.URL}
	_, err := g.host.SaveConnection(c, []byte(madeUp), true)
	testcheck.NoErr(t, err)
	const key, both = "X-Api-Key " + madeUp, "X-Api-Key " + madeUp + ", Authorization Bearer " + madeUp
	if r, err := g.host.TestConnection(t.Context(), "gate"); err != nil || r != (model.ConnectionTest{Models: 2}) {
		t.Fatalf("the test says %+v, %v", r, err)
	}
	if got := bearerOnly.seen(); !slices.Equal(got, []string{key, both}) {
		t.Errorf("the test asked with %q", got)
	}
	if _, err := g.host.TestConnection(t.Context(), "gate"); err != nil {
		t.Error(err)
	}
	if got := bearerOnly.seen(); !slices.Equal(got, []string{both}) {
		t.Errorf("the next one asked with %q", got)
	}

	g.host.lib = nil // the daemon starts again
	g.open()
	sid := g.chat()
	g.pick(sid, "model", "gate/rose-1")
	if _, err := g.ask(sid, "m1", "Water"); err != nil {
		t.Errorf("a turn: %v", err)
	}
	if got := bearerOnly.seen(); !slices.Equal(got, []string{key, both}) {
		t.Errorf("the turn asked with %q", got)
	}
}

// A server that takes the key as it is, one that refuses it either way, and
// one with a header of the user's own get no more than they need.
func TestWhoGetsNoBearer(t *testing.T) {
	g := newGarden(t)
	lib, err := g.host.harness()
	testcheck.NoErr(t, err)
	asked := func(takes bool, headers map[string]string) []string {
		t.Helper()
		way := &gate{Handler: g.server, takes: func(http.Header) bool { return takes }}
		web := httptest.NewServer(way)
		defer web.Close()
		testcheck.NoErr(t, lib.SaveConnection(harness.Connection{Name: "gate", API: harness.APIMessages, BaseURL: web.URL, KeyEnv: "GARDEN_KEY", Headers: headers}))
		for range 2 {
			r, err := g.host.TestConnection(t.Context(), "gate")
			testcheck.NoErr(t, err)
			if (r.Problem == "") != takes || !takes && r.Problem != "The server refused the key: No Authorization header" {
				t.Errorf("the test says %+v", r)
			}
		}
		return way.seen()
	}
	const key, both = "X-Api-Key " + madeUp, "X-Api-Key " + madeUp + ", Authorization Bearer " + madeUp
	if got := asked(true, nil); !slices.Equal(got, []string{key, key}) {
		t.Errorf("one that takes it was asked with %q", got)
	}
	if got := asked(false, nil); !slices.Equal(got, []string{key, both, key, both}) {
		t.Errorf("one that refuses it was asked with %q", got)
	}
	own := key + ", Authorization Basic Zm9v"
	if got := asked(false, map[string]string{"Authorization": "Basic Zm9v"}); !slices.Equal(got, []string{own, own}) {
		t.Errorf("one with a header of its own was asked with %q", got)
	}
}
