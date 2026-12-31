package model

import "testing"

func TestPlacePlan(t *testing.T) {
	user, said, call := Item{Kind: UserMessage}, Item{Kind: AgentMessage}, Item{Kind: ToolCall}
	knead := []PlanEntry{{Content: "Knead", Status: "in_progress"}}
	kneaded := []PlanEntry{{Content: "Knead", Status: "completed"}}
	of := func(plan []PlanEntry) Item { return Item{Kind: Plan, Plan: plan} }
	for name, c := range map[string]struct {
		items []Item
		plan  []PlanEntry
		at    int
		ok    bool
	}{
		"the first":                   {[]Item{user, said}, knead, 2, true},
		"changed in its turn":         {[]Item{user, of(knead), call, said}, kneaded, 1, true},
		"cleared in its turn":         {[]Item{user, of(knead), call}, nil, 1, true},
		"changed in a later turn":     {[]Item{user, of(knead), user, said}, kneaded, 4, true},
		"unchanged in a later turn":   {[]Item{user, of(knead), user, said}, knead, 4, false},
		"cleared in a later turn":     {[]Item{user, of(knead), user}, nil, 3, true},
		"cleared, and in a later one": {[]Item{user, of(nil), user}, nil, 3, false},
		"cleared before there is one": {[]Item{user, said}, nil, 2, false},
	} {
		if at, ok := PlacePlan(c.items, c.plan); at != c.at || ok != c.ok {
			t.Errorf("%s: at %d, %v; want %d, %v", name, at, ok, c.at, c.ok)
		}
	}
}
