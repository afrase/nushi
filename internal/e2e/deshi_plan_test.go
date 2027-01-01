//go:build unix

package e2e

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// plans is a call that sets the plan to steps, each "x " for a done one, "> " for
// the one in progress or "- " for one to come, and its words.
func plans(steps ...string) fake.Call {
	var out []string
	for _, s := range steps {
		status := map[string]string{"x": "completed", ">": "in_progress", "-": "pending"}[s[:1]]
		out = append(out, `{"content":"`+s[2:]+`","status":"`+status+`"}`)
	}
	return toNushi("update_plan", `{"steps":[`+strings.Join(out, ",")+`]}`)
}

// withPlans is transcript with each plan's steps, as plans takes them.
func withPlans(items []*nushiv1.Item) []string {
	out := strings.Split(transcript(items), "\n")
	if len(out) != len(items) {
		return []string{"an item has more than one line:", transcript(items)}
	}
	for i, it := range items {
		if it.Kind != nushiv1.ItemKind_ITEM_KIND_PLAN {
			continue
		}
		var steps []string
		for _, e := range it.Plan {
			steps = append(steps, map[string]string{"completed": "x", "in_progress": ">", "pending": "-"}[e.Status]+" "+e.Content)
		}
		out[i] = "PLAN " + strings.Join(steps, ", ")
	}
	return out
}

// plansShown says what chat id shows, now and after the daemon starts again.
func (b *bakery) plansShown(id string, want ...string) {
	b.t.Helper()
	until(b.t, "the chat to settle", func() bool { return !b.get(id).Status.Busy })
	for _, when := range []string{"live", "after a restart"} {
		if got := withPlans(b.get(id).Items); !slices.Equal(got, want) {
			b.t.Errorf("%s it shows\n%s\nwant\n%s", when, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if when == "live" {
			was := b.items(id)
			b.reopen(id)
			if got := b.items(id); got != was {
				b.t.Errorf("after a restart it shows\n%s\nwas\n%s", got, was)
			}
		}
	}
}

// A plan is one card that each call changes at once, with no row of its own. A
// later turn's is a new card, a finished one stays, and [] clears one. The chat
// opened again shows the same, and asks the model nothing for it.
func TestDeshiKeepsAPlan(t *testing.T) {
	b := newBakery(t,
		fake.Reply{fake.Text("I plan."), plans("> Knead", "- Bake")},
		fake.Reply{fake.Command{Command: untilFile("risen") + "; true", Wait: 60}},
		fake.Reply{plans("x Knead", "> Shape", "- Bake"), plans("x Knead", "x Shape", "> Bake")},
		fake.Reply{plans("x Knead", "x Shape", "x Bake")},
		fake.Reply{fake.Text("Baked.")},
		fake.Reply{plans("> Slice")},
		fake.Reply{fake.Text("Sliced a bit.")},
		fake.Reply{plans()},
		fake.Reply{fake.Text("Never mind.")})
	b.send(b.id, "Bake")
	until(t, "the plan while its first step runs", func() bool {
		got := withPlans(b.get(b.id).Items)
		return len(got) == 4 && got[2] == "PLAN > Knead, - Bake" && strings.HasSuffix(got[3], "in_progress")
	})
	if sent := b.model(); !strings.Contains(sent, "Plan updated: 0 of 2 done.") {
		t.Errorf("the model got %s", sent)
	}
	testcheck.Write(t, filepath.Join(b.folder, "risen"), "")
	first := []string{"USER_MESSAGE:Bake:", "AGENT_MESSAGE:I plan.:", "PLAN x Knead, x Shape, x Bake", "TOOL_CALL::completed", "AGENT_MESSAGE:Baked.:"}
	b.plansShown(b.id, first...)
	b.say(b.id, "Slice it")
	second := append(slices.Clone(first), "USER_MESSAGE:Slice it:", "PLAN > Slice", "AGENT_MESSAGE:Sliced a bit.:")
	b.plansShown(b.id, second...)
	b.say(b.id, "Leave it")
	b.plansShown(b.id, append(second, "USER_MESSAGE:Leave it:", "PLAN ", "AGENT_MESSAGE:Never mind.:")...)
	if n := len(modelRequests(b.server)); n != 9 {
		t.Errorf("the model was asked %d times", n)
	}
}

// The setting changes the tools of an open chat without changing history.
func TestDeshiLivePlansSwitch(t *testing.T) {
	yes := fake.Reply{fake.Text("Yes.")}
	b := newBakery(t, fake.Reply{plans("x Knead")}, yes,
		listNushi(), fake.Reply{plans("> Bake")}, yes,
		fake.Reply{plans("x Bake")}, yes)
	set := func(value string) {
		t.Helper()
		must(b.c.EditSettings(t.Context(), connect.NewRequest(&nushiv1.EditSettingsRequest{
			Edits: []*nushiv1.SettingsEdit{{Key: "deshi.livePlans", Value: value}},
		})))
	}
	b.say(b.id, "Knead")
	set("false")
	b.say(b.id, "Bake")
	if got := b.model(); !strings.Contains(got, "- ask: ") || strings.Contains(got, "- update_plan: ") || !strings.Contains(got, "has no tool") {
		t.Fatal("expected ask but no plan tool, even for a direct call")
	}
	set("true")
	b.say(b.id, "Try again")
	var shown []string
	for _, it := range b.get(b.id).Items {
		if it.Kind == nushiv1.ItemKind_ITEM_KIND_PLAN {
			shown = append(shown, withPlans([]*nushiv1.Item{it})...)
		}
	}
	if !slices.Equal(shown, []string{"PLAN x Knead", "PLAN x Bake"}) {
		t.Errorf("expected only the plans made while enabled, got %q", shown)
	}
}

// A call that fails or doesn't run leaves the plan as it was, and has a row that
// says why. The model hears what to mend.
func TestDeshisPlanStaysAfterAFailedCall(t *testing.T) {
	b := newBakery(t,
		fake.Reply{plans("> Knead", "- Bake")},
		fake.Reply{plans("> Knead", "> Bake")},
		fake.Reply{fake.Command{Command: "echo hot; sleep 50", Wait: 60}, plans("x Knead", "x Bake")})
	b.send(b.id, "Bake")
	b.sees("hot")
	if sent := b.model(); !strings.Contains(sent, "steps 1 and 2 are both in_progress. Only one can be") {
		t.Errorf("the model got %s", sent)
	}
	b.stop()
	check := func() {
		t.Helper()
		var plan, rows []string
		for _, it := range b.get(b.id).Items {
			switch {
			case it.Kind == nushiv1.ItemKind_ITEM_KIND_PLAN:
				plan = append(plan, withPlans([]*nushiv1.Item{it})...)
			case it.McpTool == "update_plan":
				rows = append(rows, it.Status+" "+it.Text)
			}
		}
		if !slices.Equal(plan, []string{"PLAN > Knead, - Bake"}) {
			t.Errorf("the plans are %q", plan)
		}
		if len(rows) != 2 || !strings.Contains(rows[0], "both in_progress") || !strings.HasPrefix(rows[0], "failed ") || !strings.HasPrefix(rows[1], "failed Not run") {
			t.Errorf("the rows are %q", rows)
		}
	}
	check()
	b.reopen(b.id)
	check()
}

// A rewind and a fork have the plan as it was at that step, also when the same
// turn changed it later. Undoing the rewind brings the later one back.
func TestDeshisPlanGoesBack(t *testing.T) {
	b := newBakery(t,
		fake.Reply{plans("> Knead", "- Bake")},
		fake.Reply{fake.Text("I knead."), fake.Command{Command: "true"}},
		fake.Reply{plans("x Knead", "> Bake")},
		fake.Reply{fake.Text("Kneaded.")},
		fake.Reply{plans("x Knead", "x Bake")},
		fake.Reply{fake.Text("Baked.")})
	b.say(b.id, "Bake")
	b.say(b.id, "Go on")
	step := []string{"USER_MESSAGE:Bake:", "PLAN > Knead, - Bake", "AGENT_MESSAGE:I knead.:", "TOOL_CALL::completed"}
	turn := []string{step[0], "PLAN x Knead, > Bake", step[2], step[3], "AGENT_MESSAGE:Kneaded.:"}
	all := append(slices.Clone(turn), "USER_MESSAGE:Go on:", "PLAN x Knead, x Bake", "AGENT_MESSAGE:Baked.:")

	fork := func(text string) string {
		t.Helper()
		r := &nushiv1.ForkAsChatRequest{ChatId: b.id}
		if text != "" {
			r.ItemId = b.find(b.id, text).Id
		}
		return must(b.c.ForkAsChat(t.Context(), connect.NewRequest(r))).ChatId
	}
	forks := map[string][]string{fork(""): all, fork("I knead."): step}
	for id, want := range forks {
		if got := withPlans(b.get(id).Items); len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
			t.Errorf("a fork shows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	b.rewind("Go on")
	b.plansShown(b.id, append(slices.Clone(turn), rewoundLine)...)
	b.rewind("I knead.")
	b.plansShown(b.id, append(slices.Clone(step), rewoundLine)...)
	b.rewind("Rewound")
	if got := withPlans(b.get(b.id).Items); got[1] != turn[1] {
		t.Errorf("undone it shows\n%s", strings.Join(got, "\n"))
	}
}

// Compacting takes nothing from the plan, and what comes after it still
// changes it.
func TestDeshisPlanOutlivesACompaction(t *testing.T) {
	b := newBakery(t,
		fake.Reply{plans("> Knead", "- Bake")},
		fake.Reply{fake.Text("Kneading.")},
		fake.Reply{fake.Text("The dough is being kneaded.")},
		fake.Reply{plans("x Knead", "> Bake")},
		fake.Reply{fake.Text("Baking.")})
	b.say(b.id, "Bake")
	b.compact("/compact", 4)
	now := func() []string {
		return slices.DeleteFunc(withPlans(b.get(b.id).Items), func(l string) bool { return !strings.HasPrefix(l, "PLAN") })
	}
	if got := now(); !slices.Equal(got, []string{"PLAN > Knead, - Bake"}) {
		t.Errorf("after the compaction the plans are %q", got)
	}
	b.say(b.id, "Go on")
	for range 2 {
		if got := now(); !slices.Equal(got, []string{"PLAN > Knead, - Bake", "PLAN x Knead, > Bake"}) {
			t.Errorf("then the plans are %q", got)
		}
		b.reopen(b.id)
	}
}

// Two chats at work at once each keep a plan of their own.
func TestDeshisPlansStayInTheirChats(t *testing.T) {
	hold := make(chan struct{})
	b := newBakery(t,
		fake.Reply{plans("> Knead")},
		fake.Reply{fake.Silence(hold), plans("x Knead")},
		fake.Reply{plans("> Dig")},
		fake.Reply{fake.Text("Dug.")},
		fake.Reply{fake.Text("Kneaded.")})
	other := deshiChat(b.app, b.folder)
	b.send(b.id, "Bake")
	until(t, "the second request", func() bool { return len(modelRequests(b.server)) == 2 })
	b.say(other, "Dig the beds")
	if got := withPlans(b.get(b.id).Items); !slices.Equal(got, []string{"USER_MESSAGE:Bake:", "PLAN > Knead"}) {
		t.Errorf("the first chat shows %q", got)
	}
	close(hold)
	b.sees("Kneaded.")
	b.plansShown(b.id, "USER_MESSAGE:Bake:", "PLAN x Knead", "AGENT_MESSAGE:Kneaded.:")
	b.plansShown(other, "USER_MESSAGE:Dig the beds:", "PLAN > Dig", "AGENT_MESSAGE:Dug.:")
}
