//go:build unix

package deshi

import (
	"encoding/json"
	"net/http"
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
