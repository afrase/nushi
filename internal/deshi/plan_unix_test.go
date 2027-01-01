//go:build unix

package deshi

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// The model reads what the tool is for in the server's list, and its schema
// before it calls it. A session that nobody sees has no plan to show.
func TestThePlanToolIsFound(t *testing.T) {
	g, sid := tooled(t, asks(`{"server":"nushi"}`), asks(`{"server":"nushi","tool":"update_plan"}`), fake.Reply{fake.Text("Hello.")},
		asks(`{"server":"nushi","tool":"update_plan","arguments":{"steps":[]}}`), fake.Reply{fake.Text("Nobody.")})
	_, err := g.ask(sid, "m-1", "Hello")
	testcheck.NoErr(t, err)
	sent := g.sent()
	if first, _, _ := strings.Cut(planTool.Description, "\n"); !strings.Contains(sent, "- update_plan: "+first) ||
		!strings.Contains(first, "only for large changes") || !strings.Contains(first, "Do not use it for questions, investigations or small changes") {
		t.Errorf("the list doesn't say when to call it: %s", sent)
	}
	if !strings.Contains(sent, `\"enum\":[\"pending\",\"in_progress\",\"completed\"]`) && !strings.Contains(sent, `\\\"enum\\\":[\\\"pending\\\"`) {
		t.Errorf("the model isn't told the schema: %s", sent)
	}
	if !json.Valid(planTool.Schema) {
		t.Errorf("the schema is no JSON: %s", planTool.Schema)
	}
	s, err := g.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: g.folder, MCPServers: entry("hidden")})
	testcheck.NoErr(t, err)
	g.pick(s.SessionID, modelOption, "shed/rose-1")
	g.clear()
	_, err = g.ask(s.SessionID, "m-2", "Dream")
	testcheck.NoErr(t, err)
	if plan, ok := last[model.PlanSet](g); ok || !strings.Contains(g.sent(), "has no tool") {
		t.Errorf("a hidden session set %+v: %s", plan, g.sent())
	}
}

// The example in the description is a plan that the tool takes.
func TestThePlanToolsExample(t *testing.T) {
	_, example, _ := strings.Cut(planTool.Description, "Example: ")
	if plan, err := planSteps(json.RawMessage(example)); err != nil || len(plan) != 3 {
		t.Errorf("it is %+v, %v", plan, err)
	}
}

func TestPlanSteps(t *testing.T) {
	for _, c := range []struct {
		steps string
		want  []model.PlanEntry
		says  string
	}{
		{`[{"content":" Dig\n the bed ","status":"completed"},{"content":"Plant","status":"in_progress"},{"content":"3","status":"pending"}]`,
			[]model.PlanEntry{{Content: "Dig the bed", Status: "completed"}, {Content: "Plant", Status: "in_progress"}, {Content: "3", Status: "pending"}}, "Plan updated: 1 of 3 done."},
		{`[{"content":"Посадить","status":"pending"}]`, []model.PlanEntry{{Content: "Посадить", Status: "pending"}}, "Plan updated: 0 of 1 done."},
		{`[]`, nil, "Plan cleared."},
	} {
		arguments := json.RawMessage(`{"steps":` + c.steps + `}`)
		if got, err := planSteps(arguments); err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, %v", c.steps, got, err)
		}
		if says, err := updatePlan(t.Context(), "", "", arguments); err != nil || says != c.says {
			t.Errorf("%s: it says %q, %v", c.steps, says, err)
		}
	}
	for _, c := range []struct{ arguments, want string }{
		{`{}`, "there are no steps"},
		{`{"steps":null}`, "there are no steps"},
		{`{"steps":"Dig"}`, "the plan can't be read"},
		{`{"steps":["Dig"]}`, "the plan can't be read"},
		{`{"steps":[{"content":"Dig","status":"pending","id":1}]}`, `unknown field "id"`},
		{`{"steps":[],"plan":[]}`, `unknown field "plan"`},
		{`{"steps":[{"content":"Dig","status":"pending"},{"content":" \n","status":"pending"}]}`, "step 2 has no content"},
		{`{"steps":[{"content":"...","status":"pending"}]}`, "step 1 has no content"},
		{`{"steps":[{"content":"Dig"}]}`, `step 1 has the status ""`},
		{`{"steps":[{"content":"Dig","status":"done"}]}`, `step 1 has the status "done". It is pending, in_progress or completed`},
		{`{"steps":[{"content":"Dig","status":"in_progress"},{"content":"Rest","status":"pending"},{"content":"Plant","status":"in_progress"}]}`, "steps 1 and 3 are both in_progress"},
	} {
		if says, err := updatePlan(t.Context(), "", "", json.RawMessage(c.arguments)); err == nil || says != "" || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %q, %v", c.arguments, says, err)
		}
	}
}

// Only a call of Nushi's own tool that succeeded, in a turn that Nushi ran, sets
// the plan, and it has no row. Any other shows as calls do.
func TestWhichCallSetsThePlan(t *testing.T) {
	const dig = `"tool":"update_plan","arguments":{"steps":[{"content":"Dig","status":"pending"}]}}`
	const own = `{"server":"nushi",` + dig
	ended := harness.CommandResult{How: "ended", Written: []string{"Plan updated: 0 of 1 done."}}
	for name, c := range map[string]struct {
		program, input string
		gives          harness.CommandResult
		row            string // "" for the plan
	}{
		"done":                 {program, own, ended, ""},
		"with its text":        {program, `{"server":"nushi","tool":"update_plan","arguments":"{\"steps\":[{\"content\":\"Dig\",\"status\":\"pending\"}]}"}`, ended, ""},
		"failed":               {program, own, harness.CommandResult{How: "ended", Failed: true, Written: []string{"No."}}, "failed ```\nNo.\n```"},
		"stopped":              {program, own, harness.CommandResult{How: "stopped"}, "failed Stopped"},
		"not run":              {program, own, harness.CommandResult{How: "not run", Reason: "the turn was stopped"}, "failed Not run: the turn was stopped"},
		"cut off":              {program, own, harness.CommandResult{How: "unknown"}, "failed Outcome unknown"},
		"looked up":            {program, `{"server":"nushi","tool":"update_plan"}`, harness.CommandResult{How: "ended", Written: []string{"Shows."}}, "completed Shows."},
		"another server's":     {program, `{"server":"shelf",` + dig, ended, "completed Plan updated: 0 of 1 done."},
		"in another program":   {"deshi", own, ended, "completed Plan updated: 0 of 1 done."},
		"no plan, by its word": {program, `{"server":"nushi","tool":"update_plan","arguments":{"steps":[{"content":"Dig"}]}}`, ended, "completed Plan updated: 0 of 1 done."},
	} {
		t.Run(name, func(t *testing.T) {
			var told []model.AgentEvent
			v := newView(func(e model.AgentEvent) { told = append(told, e) })
			v.take(harness.Event{N: 1, Body: harness.TurnStarted{Turn: 1, Program: c.program}})
			v.called(harness.Call{Call: "c1", Tool: toolServers, Input: []byte(c.input)}, time.Time{})
			v.take(harness.Event{N: 3, Body: harness.CommandStarted{Call: "c1", Server: "nushi", Tool: "update_plan"}})
			c.gives.Call = "c1"
			v.take(harness.Event{N: 4, Body: c.gives})
			if len(told) == 0 || len(v.commands) != 0 {
				t.Fatalf("it told %+v and keeps %v", told, v.commands)
			}
			if c.row == "" {
				want := model.PlanSet{ID: "pc1", Entries: []model.PlanEntry{{Content: "Dig", Status: "pending"}}}
				if len(told) != 1 || !reflect.DeepEqual(told[0], want) {
					t.Errorf("it told %+v", told)
				}
				return
			}
			for _, e := range told {
				if _, ok := e.(model.PlanSet); ok {
					t.Errorf("it told %+v", e)
				}
			}
			if row := call(told[len(told)-1]); row.Status+" "+row.Text != c.row || !row.Rewindable {
				t.Errorf("the row is %+v", row)
			}
		})
	}
}
