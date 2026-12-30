//go:build unix

package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// A gateway that lists its models by name alone: their windows, which it
// tells at a second address, fill the context meter, and each chat's
// requests carry one id, a fork's another.
func TestDeshiBehindAGateway(t *testing.T) {
	b := newBakery(t,
		fake.Reply{fake.Text("Kneaded.")},
		fake.Reply{fake.Text("Shaped.")},
		fake.Reply{fake.Text("Baked.")})
	b.server.SetModels(fake.Model{ID: "oat-1", Window: 120_000, Output: 9000, Silent: true})
	b.server.SetInfo(fake.InfoGroups)
	b.server.SetSessionHeader("X-Session-Id")
	if r := must(b.c.TestConnection(t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{Name: "oven"}))); r.Models != 1 || r.Problem != "" {
		t.Fatalf("the test says %v", r)
	}
	b.pick(b.id, "model", "oven/oat-1")
	b.say(b.id, "Knead it")
	b.say(b.id, "Shape it")
	if u := b.get(b.id).Usage; u.GetContextSize() != 120_000 || u.GetContextUsed() == 0 {
		t.Errorf("the usage is %v", u)
	}
	fork := must(b.c.ForkChat(t.Context(), connect.NewRequest(&nushiv1.ForkChatRequest{ChatId: b.id}))).ChatId
	b.say(fork, "Bake it")

	var ids []string // without those sent again for a refused field
	for _, r := range modelRequests(b.server) {
		if r.Header.Get("X-Title") != "Deshi" {
			t.Error("each request should identify Deshi, including after a fork")
		}
		ids = append(ids, r.Header.Get("X-Session-Id"))
	}
	if ids = slices.Compact(ids); len(ids) != 2 || slices.Contains(ids, "") || ids[0] == ids[1] {
		t.Errorf("the chats' ids are %q", ids)
	}
}

// These APIs accept a cache key but can reject the Messages cache field.
// A cache write price alone must not make the daemon send the prompt twice.
func TestDeshiGatewayCacheDefaults(t *testing.T) {
	for api, path := range map[deshi.API]string{deshi.APIResponses: "/responses", deshi.APIChat: "/chat/completions"} {
		t.Run(string(api), func(t *testing.T) {
			b := newBakery(t, fake.Reply{fake.Text("Kneaded.")})
			saysOfOven(t, func(c *deshi.Connection) {
				c.API = api
				c.Models = map[string]deshi.Said{"rye-1": {Prices: &deshi.Prices{CacheWrite: new(3.0)}}}
			})
			b.say(b.id, "Knead it")
			requests := slices.DeleteFunc(b.server.Requests(), func(r fake.Request) bool { return len(r.Body) == 0 })
			if len(requests) != 1 || !strings.HasSuffix(requests[0].Path, path) {
				t.Fatalf("expected one request to %s", path)
			}
			var sent struct {
				Key     string          `json:"prompt_cache_key"`
				Control json.RawMessage `json:"cache_control"`
			}
			testcheck.NoErr(t, json.Unmarshal(requests[0].Body, &sent))
			if sent.Key == "" || sent.Control != nil || requests[0].Header.Get("X-Title") != "Deshi" {
				t.Error("expected a cache key and Deshi title without cache_control")
			}
		})
	}
}
