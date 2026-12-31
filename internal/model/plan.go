package model

import "slices"

// PlacePlan is where an agent's plan goes in items, a transcript: at is
// the item it takes the place of, or len(items) for a new one. It replaces
// the plan of the current turn (since the last user message), or starts
// one. ok is false when there is nothing to show: the plan is the latest
// one unchanged, from an earlier turn, or it clears a plan that isn't there.
//
// Claude sends its plan again as each prompt starts (docs/facts/claude.md),
// which session/load doesn't replay: a card for it would repeat the plan
// in every turn, and live and a reload would differ.
func PlacePlan(items []Item, plan []PlanEntry) (at int, ok bool) {
	turn := true // still in the current turn, going back
	for i := len(items) - 1; i >= 0; i-- {
		switch it := &items[i]; {
		case it.Kind == UserMessage:
			turn = false
		case it.Kind == Plan && turn:
			return i, true
		case it.Kind == Plan:
			return len(items), !slices.Equal(it.Plan, plan)
		}
	}
	return len(items), len(plan) > 0
}
