//go:build unix

package deshi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/tools"
)

// planTool keeps the chat's plan, on the card that every agent's stands on. A
// lookup of the server shows the first 160 characters, which say when to call it.
var planTool = harness.Tool{
	Name: "update_plan",
	Description: "Shows the user your plan for the work in this chat as a live checklist. Call it before work with several steps, and again when a step starts or is done. " +
		"Each call replaces the whole plan, so give all steps in order, the completed ones too. Each step is {content, status}. " +
		"content says in a few concrete words, for the user, what gets done. status is pending, in_progress or completed, and at most one step is in_progress. " +
		"Mark a step in_progress when you begin it and completed as soon as it is finished, never while it is unfinished or blocked. " +
		"Add, remove, reorder or reword steps when the work changes. Leave a finished plan as it is. An empty list of steps clears a plan that no longer applies. " +
		"Don't make a plan for simple questions, trivial tasks or small changes. " +
		`Example: {"steps":[{"content":"Find where dates are read","status":"completed"},{"content":"Accept both formats","status":"in_progress"},{"content":"Run the tests","status":"pending"}]}`,
	Schema: tools.Schema(`"steps":{"type":"array","items":{"type":"object","properties":{`+
		`"content":{"type":"string"},"status":{"type":"string","enum":["pending","in_progress","completed"]}},`+
		`"required":["content","status"],"additionalProperties":false}}`, "steps"),
}

// updatePlan checks a plan and tells the model that it stands. The chat takes it
// from the log's record of the call (planned), live as when it is read again.
func updatePlan(_ context.Context, _, _ string, arguments json.RawMessage) (string, error) {
	plan, err := planSteps(arguments)
	if err != nil {
		return "", err
	}
	if len(plan) == 0 {
		return "Plan cleared.", nil
	}
	done := 0
	for _, step := range plan {
		if step.Status == string(acp.PlanEntryStatusCompleted) {
			done++
		}
	}
	return fmt.Sprintf("Plan updated: %d of %d done.", done, len(plan)), nil
}

// planSteps reads update_plan's arguments; none are left of an empty list. Its
// errors say what to mend.
func planSteps(arguments json.RawMessage) ([]model.PlanEntry, error) {
	var in struct {
		Steps []struct{ Content, Status string }
	}
	if err := strictly(arguments, &in); err != nil {
		return nil, fmt.Errorf("the plan can't be read (%w). Give all of it as steps, each {content, status}", err)
	}
	if in.Steps == nil { // null is no word to clear it
		return nil, errors.New("there are no steps. Give all of the plan's, or an empty list to clear it")
	}
	var plan []model.PlanEntry
	running := 0 // the number of the step in progress
	for i, s := range in.Steps {
		n, content := i+1, strings.Join(strings.Fields(s.Content), " ")
		if !strings.ContainsFunc(content, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) {
			return nil, fmt.Errorf("step %d has no content. Say in a few words what gets done", n)
		}
		switch acp.PlanEntryStatus(s.Status) {
		case acp.PlanEntryStatusPending, acp.PlanEntryStatusCompleted:
		case acp.PlanEntryStatusInProgress:
			if running != 0 {
				return nil, fmt.Errorf("steps %d and %d are both in_progress. Only one can be", running, n)
			}
			running = n
		default:
			return nil, fmt.Errorf("step %d has the status %q. It is pending, in_progress or completed", n, s.Status)
		}
		plan = append(plan, model.PlanEntry{Content: content, Status: s.Status})
	}
	return plan, nil
}

// planned tells the plan that a call set. It is false for one that failed or
// didn't run: the plan stays as it was, and the call gets its row.
//
// Such a call is known by the name of Nushi's server, which no other server can
// have in Nushi (Config.ServerNames), in a turn that Nushi ran.
func (v *view) planned(c *command, b harness.CommandResult) bool {
	if !c.plan || b.How != "ended" || b.Failed {
		return false
	}
	plan, err := planSteps(json.RawMessage(c.item.Input))
	if err != nil {
		return false
	}
	v.tell(model.PlanSet{ID: "p" + c.item.ID, Entries: plan})
	return true
}
