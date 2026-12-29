//go:build unix

package e2e

import (
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

func TestDeshiInspection(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Command{Command: "cat .agents/skills/topping/SKILL.md"}}, fake.Reply{fake.Text("Bread is ready.")}, fake.Reply{fake.Text("Kept summary.")})
	saysOfOven(t, func(c *deshi.Connection) {
		c.Models = map[string]deshi.Said{"rye-1": {Prices: &deshi.Prices{Input: new(2.0), Output: new(4.0), CacheRead: new(0.2), CacheWrite: new(3.0)}}}
	})
	b.skill(b.folder, "proof", proof("Check the dough.", "Keep covered."))
	b.skill(b.folder, "topping", "Use sesame seeds.")
	b.say(b.id, "/proof Which topping?")
	view := func(at int64, section int32) *nushiv1.InspectSessionResponse {
		t.Helper()
		return must(b.c.InspectSession(t.Context(), connect.NewRequest(&nushiv1.InspectSessionRequest{ChatId: b.id, At: at, Section: section})))
	}
	r := view(0, 0)
	if r.Capabilities != nil || len(r.Activity.GetTools()) != 1 || r.Activity.Tools[0].Kind != "bash" || r.Activity.Tools[0].ResultTokens <= 0 {
		t.Fatal("missing session activity or unsolicited inventory")
	}
	if len(r.Activity.Skills) != 1 || r.Activity.Skills[0].Name != "proof" || r.Activity.Skills[0].Loads != 1 || r.Activity.Skills[0].Tokens <= 0 || r.Activity.SkillTokens <= 0 {
		t.Fatal("only /proof should count as a skill load")
	}
	inventory := must(b.c.InspectSession(t.Context(), connect.NewRequest(&nushiv1.InspectSessionRequest{ChatId: b.id, At: r.At, Capabilities: true})))
	c := inventory.Capabilities
	if inventory.At != r.At || inventory.Activity != nil || len(c.GetSkills()) != 2 || c.Skills[0].Display != "whole" || c.Skills[0].Name != "proof" || len(c.NativeTools) < 2 {
		t.Fatal("wrong skills or native tools")
	}
	if len(c.Servers) == 0 || c.Servers[0].Scope != "host" || len(c.Servers[0].Tools) == 0 || c.Servers[0].Tools[0].InputSchema == "" {
		t.Error("missing host tool schemas")
	}
	if r.Total.Requests != 2 || r.Total.Estimated <= 0 || r.Total.Reported != 0 || len(r.Turns) != 1 || r.Providers["oven"].Output != r.Total.Output || r.Text != "" {
		t.Fatalf("request counts or estimate: %v", r.Total)
	}
	if u := b.get(b.id).Usage; u.GetEstimatedUsd() != r.Total.Estimated || u.GetCost() != 0 || r.Total.EstimatedRequests != 2 {
		t.Fatal("wrong live price")
	}
	if r.Window != 200000 || r.CompactAt != 170000 || r.Tokens == 0 {
		t.Fatal("wrong context limits")
	}
	if r.Turns[0].Title != "/proof Which topping?" {
		t.Errorf("the turn is named %q", r.Turns[0].Title)
	}
	var seen bool
	for i, s := range r.Sections {
		if s.Kind == "Tool results" && s.Title != "cat .agents/skills/topping/SKILL.md" {
			t.Errorf("the result is named %q", s.Title)
		}
		if s.Kind == "Tool results" && s.HasContent {
			seen = strings.Contains(view(r.At, int32(i+1)).Text, "sesame")
		}
	}
	if !seen {
		t.Fatal("missing retained command output")
	}
	summary := must(b.c.GetContextUsage(t.Context(), connect.NewRequest(&nushiv1.GetContextUsageRequest{ChatId: b.id})))
	if summary.GetAutoCompact().GetWindow() != r.CompactAt || summary.Markdown != "" {
		t.Fatal("wrong summary")
	}
	if len(modelRequests(b.server)) != 2 {
		t.Fatal("inspection sent a model request")
	}
	b.compact("/compact", 5)
	now := view(0, 0)
	if len(now.Compactions) != 1 || now.Total.Requests != 3 || now.Turns[1].Attempts[0].Purpose != "compact" {
		t.Fatal("missing summary cost")
	}
	all := must(b.c.GetDeshiSpending(t.Context(), connect.NewRequest(&nushiv1.GetDeshiSpendingRequest{})))
	if len(all.Activity.GetSkills()) != 1 || all.Activity.Skills[0].Loads != 1 || all.Activity.Skills[0].Tokens != r.Activity.Skills[0].Tokens || len(all.Activity.Tools) != 1 {
		t.Error("missing aggregated activity")
	}
	if all.Total.Requests != 3 || all.Providers["oven"].Estimated != now.Total.Estimated || len(all.Folders) != 1 {
		t.Fatal("wrong spending across sessions")
	}
	usage := must(b.c.GetUsage(t.Context(), connect.NewRequest(&nushiv1.GetUsageRequest{})))
	if u := usage.GetTotals(); u.GetTurns() != 2 || u.GetEstimatedUsd() != now.Total.Estimated || len(u.GetCost()) > 0 || len(usage.GetNoCost()) > 0 {
		t.Fatalf("usage for three requests: %v, want %v", u, now.Total)
	}
	change := now.Compactions[0]
	if view(change.Record-1, 0).Tokens != change.Before || view(change.Record, 0).Tokens != change.After {
		t.Fatal("wrong context at compaction")
	}
}

func TestDeshiInspectionAfterForkAndRewind(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Ready.")}, fake.Reply{fake.Text("Cooling.")})
	saysOfOven(t, func(c *deshi.Connection) {
		c.Models = map[string]deshi.Said{"rye-1": {Prices: &deshi.Prices{Input: new(2.0), Output: new(4.0), CacheRead: new(0.2), CacheWrite: new(3.0)}}}
	})
	b.say(b.id, "Bake it")
	parent := b.get(b.id).Usage.GetEstimatedUsd()
	if parent <= 0 {
		t.Fatal("missing estimate")
	}
	fork := must(b.c.ForkAsChat(t.Context(), connect.NewRequest(&nushiv1.ForkAsChatRequest{ChatId: b.id}))).ChatId
	b.say(fork, "Cool it")
	child := must(b.c.InspectSession(t.Context(), connect.NewRequest(&nushiv1.InspectSessionRequest{ChatId: fork})))
	if child.Total.Requests != 1 || child.Total.Estimated != b.get(fork).Usage.GetEstimatedUsd() {
		t.Fatal("inherited spending")
	}
	b.rewind("Bake it")
	b.until(1)
	if b.get(b.id).Usage.GetEstimatedUsd() != parent {
		t.Fatal("rewind lost the cost")
	}
	all := must(b.c.GetDeshiSpending(t.Context(), connect.NewRequest(&nushiv1.GetDeshiSpendingRequest{})))
	if all.Total.Requests != 2 || all.Folders[b.folder].Estimated != parent+child.Total.Estimated {
		t.Fatal("wrong total after fork and rewind")
	}
	usage := must(b.c.GetUsage(t.Context(), connect.NewRequest(&nushiv1.GetUsageRequest{})))
	if u := usage.GetTotals(); u.GetTurns() != 2 || u.GetEstimatedUsd() != all.Total.Estimated {
		t.Fatalf("usage after fork and rewind: %v, want %v", u, all.Total)
	}
}
