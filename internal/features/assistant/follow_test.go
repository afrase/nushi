package assistant

import (
	"fmt"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// Another chat's event, as every streamed chunk of a coding chat is,
// costs the assistant no copy of its state, and nor does the scheduler's
// Active, however long the dream's record has grown.
func TestOtherChatsEventsCopyNoState(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	dreamed := map[string]int64{}
	for d := range 300 {
		dreamed[fmt.Sprintf("chat/2026-%02d-%02d.md", d/28+1, d%28+1)] = int64(d)
	}
	if err := r.s.update(func(st *state) { st.Dreamed = dreamed }); err != nil {
		t.Fatal(err)
	}
	chunk := model.Event{ChatID: "chat-b7", Item: &model.Item{ID: "m1", Text: "Proof the sourdough overnight"}, Append: true}
	if n := testing.AllocsPerRun(50, func() { r.s.Follow(chunk) }); n != 0 {
		t.Errorf("Follow of another chat's chunk allocated %v times, want none", n)
	}
	if n := testing.AllocsPerRun(50, func() { r.s.Active() }); n != 0 {
		t.Errorf("Active allocated %v times, want none", n)
	}
	if chat, ok := r.s.Active(); chat != "chat-a1" || !ok {
		t.Errorf("Active = %q, %v, want chat-a1, true", chat, ok)
	}
}
