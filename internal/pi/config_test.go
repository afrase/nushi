package pi

import "testing"

func TestModelChoices(t *testing.T) {
	models := []availableModel{
		{ID: "rye", Name: "Rye", Provider: "mill"},
		{ID: "rye", Name: "Rye", Provider: "bakery"},
		{ID: "oat/v2", Name: "Oat", Provider: "mill"},
	}
	single := modelChoices(models[:1])
	if len(single.Grouped) != 0 || len(single.Ungrouped) != 1 || single.Ungrouped[0].Value != "mill/rye" {
		t.Fatalf("one provider: %+v", single)
	}
	choices := modelChoices(models)
	groups := choices.Grouped
	if len(choices.Ungrouped) != 0 || len(groups) != 2 || groups[0].Name != "mill" || groups[1].Name != "bakery" {
		t.Fatalf("providers: %+v", choices)
	}
	if got := groups[0].Options; len(got) != 2 || got[0].Value != "mill/rye" || got[1].Value != "mill/oat/v2" || got[1].Name != "Oat" {
		t.Errorf("mill: %+v", got)
	}
	if got := groups[1].Options; len(got) != 1 || got[0].Value != "bakery/rye" || got[0].Name != "Rye" {
		t.Errorf("bakery: %+v", got)
	}
}
