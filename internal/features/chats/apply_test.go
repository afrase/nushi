package chats

import (
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// A chat takes an agent's work with no ACP in it: messages stream, a call
// given whole each time keeps what the chat knows of it, and a turn of the
// agent's own is a chapter that ends with a verdict and its cost.
func TestAChatTakesEventsWithoutACP(t *testing.T) {
	var shown []model.Item
	var ends []model.TurnEnd
	m := &fakeMeter{}
	c := &chat{svc: &Service{remembered: &memModes{}, sessions: &memSessions{}, meter: m}, id: "c1", kind: testKind(claudeHarness), agent: &fakeAgent{},
		record: model.ChatRecord{ID: "c1", Folder: "/bakery"},
		publish: func(e model.Event) {
			shown = applyEvent(shown, e)
			if e.Status != nil && e.Status.Ended != model.NotEnded {
				ends = append(ends, e.Status.Ended)
			}
		}}
	command := func(text, status string) model.CallChanged {
		return model.CallChanged{Item: model.Item{ID: "c7", Kind: model.ToolCall, Title: "make bread", ToolKind: "execute", Text: text, Status: status}}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.addLocked(model.Item{ID: "u1", Kind: model.UserMessage, Text: "Bake"})
	started := time.Now()
	for _, e := range []model.AgentEvent{
		model.TurnStarted{Shown: true},
		model.MessagePiece{Kind: model.Thought, ID: "t5", Text: "Hot "},
		model.MessagePiece{Kind: model.Thought, ID: "t5", Text: "enough"},
		model.MessagePiece{Kind: model.AgentMessage, ID: "r5", Text: "Baking."},
		command("", "in_progress"),
		command("kneading\n", "in_progress"),
		command("kneading\nbaked\n", "completed"),
		model.UsageTold{Used: 90, Size: 1000, Costed: true, Cost: 0.2, Currency: "USD", Model: "small"},
		model.TurnEnded{},
	} {
		c.applyLocked(e)
	}
	var got []string
	for _, it := range c.items {
		got = append(got, it.ID+":"+it.Text)
	}
	want := []string{"u1:Bake", "item-1:On its own", "t5:Hot enough", "r5:Baking.", "c7:kneading\nbaked\n"}
	if !slices.Equal(got, want) {
		t.Errorf("items %q, want %q", got, want)
	}
	if len(shown) != len(want) || shown[len(shown)-1].Text != c.items[len(c.items)-1].Text {
		t.Errorf("the app shows %+v", shown)
	}
	if call := c.items[len(c.items)-1]; call.Started.Before(started) || call.Ended.IsZero() {
		t.Errorf("the call ran from %v to %v", call.Started, call.Ended)
	}
	if c.ownTurn || !slices.Equal(ends, []model.TurnEnd{model.TurnDone}) {
		t.Errorf("its own turn runs: %v, ended as %v, want one done", c.ownTurn, ends)
	}
	if turns := m.told(); len(turns) != 1 || turns[0].Total != 0.2 || turns[0].Model != "small" || turns[0].End != model.UsageOwn {
		t.Errorf("the meter was told %+v", turns)
	}
}
