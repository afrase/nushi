package daemon

import (
	"errors"
	"testing"

	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/model"
)

// records are chats' records by id, for pushTitle.
type records map[string]model.ChatRecord

func (r records) Session(id string) (model.ChatRecord, error) {
	rec, ok := r[id]
	if !ok {
		return model.ChatRecord{}, errors.New("no such chat")
	}
	return rec, nil
}

// A push names the chat's agent, but in the assistant's chat, which it
// names "Assistant" whichever agent runs it (ADR 0168); a chat that's
// gone, or of an agent no kind knows, gets none.
func TestPushTitle(t *testing.T) {
	kinds := []chats.Kind{{Harness: model.HarnessInfo{Name: "claude", Title: "Claude"}}, {Harness: model.HarnessInfo{Name: "codex", Title: "Codex"}}}
	title := pushTitle(records{
		"c1":   {Agent: "codex"},
		"home": {Agent: "claude", Assistant: true},
		"odd":  {Agent: "unknown"},
	}, kinds)
	for id, want := range map[string]string{"c1": "Codex", "home": "Assistant", "odd": "", "gone": ""} {
		got, ok := title(id)
		if got != want || ok != (want != "") {
			t.Errorf("%s: %q %v, want %q", id, got, ok, want)
		}
	}
}
