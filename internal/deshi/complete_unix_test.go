//go:build unix

package deshi

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/testcheck"
)

// A completion sends the two texts and nothing else, to the model named, and
// leaves no chat behind.
func TestComplete(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Water the roses")})
	before := len(g.server.Requests())
	got, err := g.host.Complete(t.Context(), "shed/rose-1", "Name this.", "The roses are dry.")
	if err != nil || got != "Water the roses" {
		t.Fatalf("Complete = %q, %v", got, err)
	}
	sent := g.server.Requests()[before:]
	if len(sent) != 1 {
		t.Fatalf("%d requests", len(sent))
	}
	var body struct {
		Model    string
		System   json.RawMessage
		Messages json.RawMessage
		Tools    json.RawMessage
	}
	testcheck.NoErr(t, json.Unmarshal(sent[0].Body, &body))
	if body.Model != "rose-1" || !strings.Contains(string(body.System), "Name this.") || strings.Count(string(body.Messages), `"text":`) != 1 ||
		!strings.Contains(string(body.Messages), "The roses are dry.") || len(body.Tools) > 0 || strings.Contains(string(sent[0].Body), g.folder) {
		t.Errorf("sent %s", sent[0].Body)
	}
	lib, err := g.host.harness()
	testcheck.NoErr(t, err)
	if all, err := lib.List(t.Context(), ""); err != nil || len(all) != 0 {
		t.Errorf("left %d chats, %v", len(all), err)
	}
}

// A request for a title says so to a gateway, unless the connection has a
// header of its own for it or leaves it out.
func TestCompleteNamesTitles(t *testing.T) {
	for name, tc := range map[string]struct {
		headers map[string]string
		want    []string
	}{
		"by itself": {nil, []string{"Nushi Titles"}},
		"replaced":  {map[string]string{"X-Title": "Greenhouse"}, []string{"Greenhouse"}},
		"removed":   {map[string]string{"X-Title": ""}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGarden(t, fake.Reply{fake.Text("Water the roses")})
			lib, err := g.host.harness()
			testcheck.NoErr(t, err)
			all, err := lib.Connections()
			testcheck.NoErr(t, err)
			all[0].Headers = tc.headers
			testcheck.NoErr(t, lib.SaveConnection(all[0]))
			before := len(g.server.Requests())
			if got, err := g.host.Complete(t.Context(), "shed/rose-1", "Name this.", "The roses are dry."); err != nil || got != "Water the roses" {
				t.Fatalf("Complete = %q, %v", got, err)
			}
			sent := g.server.Requests()[before:]
			if len(sent) != 1 {
				t.Fatalf("%d requests", len(sent))
			}
			if got := sent[0].Header.Values("X-Title"); !slices.Equal(got, tc.want) {
				t.Errorf("X-Title is %q, not %q", got, tc.want)
			}
		})
	}
}

// A model that isn't named whole, or a connection that isn't there, is an
// error with nothing sent: no other model is asked.
func TestCompleteAsksNoOther(t *testing.T) {
	g := newGarden(t, fake.HTTPError{Status: http.StatusBadRequest, Body: `{"type":"error","error":{"type":"invalid_request_error","message":"no soil"}}`})
	before := len(g.server.Requests())
	for _, name := range []string{"", "shed", "shed/", "/rose-1", "barn/rose-1"} {
		if got, err := g.host.Complete(t.Context(), name, "Name this.", "The roses are dry."); err == nil || got != "" {
			t.Errorf("%q: %q, %v", name, got, err)
		}
	}
	if n := len(g.server.Requests()) - before; n != 0 {
		t.Errorf("%d requests", n)
	}
	if got, err := g.host.Complete(t.Context(), "shed/rose-1", "Name this.", "The roses are dry."); err == nil || got != "" || len(g.server.Requests())-before != 1 {
		t.Errorf("refused: %q, %v after %d requests", got, err, len(g.server.Requests())-before)
	}
}
