package daemon

import (
	"errors"
	"testing"

	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/model"
)

// records are chats' records by id, for pushTitle; a record whose
// Title is "hidden" is one the clients don't hear of now.
type records map[string]model.ChatRecord

func (r records) Hides(id string) bool { return r[id].Title == "hidden" }

func (r records) Session(id string) (model.ChatRecord, error) {
	rec, ok := r[id]
	if !ok {
		return model.ChatRecord{}, errors.New("no such chat")
	}
	return rec, nil
}

// A push names the chat's agent, but in the assistant's chat, which it
// names "Assistant" whichever agent runs it (ADR 0168); a chat that's
// gone, of an agent no kind knows, or hidden from the clients (the
// assistant's while it is off) gets none, so nothing is pushed.
func TestPushTitle(t *testing.T) {
	kinds := []chats.Kind{{Harness: model.HarnessInfo{Name: "claude", Title: "Claude"}}, {Harness: model.HarnessInfo{Name: "codex", Title: "Codex"}}}
	title := pushTitle(records{
		"c1":   {Agent: "codex"},
		"home": {Agent: "claude", Assistant: true},
		"odd":  {Agent: "unknown"},
		"off":  {Agent: "claude", Assistant: true, Title: "hidden"},
	}, kinds)
	for id, want := range map[string]string{"c1": "Codex", "home": "Assistant", "odd": "", "gone": "", "off": ""} {
		got, ok := title(id)
		if got != want || ok != (want != "") {
			t.Errorf("%s: %q %v, want %q", id, got, ok, want)
		}
	}
}
