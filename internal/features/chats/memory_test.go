package chats

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// Sizes are of the content in memory, not the transcript file, referenced
// images, or a character count. Buffer capacity includes unused space.
func TestTranscriptBytes(t *testing.T) {
	items := make([]model.Item, 1, 3)
	items[0] = model.Item{
		Text: "パン", Input: "test", Sent: time.Now(),
		Images:            []model.Image{{Size: 1 << 22}, {Data: make([]byte, 10, 20)}},
		Fields:            []model.Field{{Values: []string{"rye"}}},
		BackgroundCommand: &model.BackgroundCommand{Output: "ok"},
	}
	want := 3*reflect.TypeFor[model.Item]().Size() + 6 + 4 + 2*reflect.TypeFor[model.Image]().Size() + 20 +
		reflect.TypeFor[model.Field]().Size() + reflect.TypeFor[string]().Size() + 3 + reflect.TypeFor[model.BackgroundCommand]().Size() + 2
	if n := transcriptBytes(items, nil); n != uint64(want) {
		t.Fatalf("transcript takes %d bytes, want %d", n, want)
	}
	// RestoreSide splits one array into the inherited part and the rest.
	side := []model.Item{items[0], {Text: "bun"}}
	if n := transcriptBytes(side[1:], side[:1]); n != 2*uint64(reflect.TypeFor[model.Item]().Size())+3 {
		t.Errorf("restored side chat takes %d bytes", n)
	}
}

// A side chat counts with its parent, without counting their shared content
// twice. An empty open chat still has a row, a stopped chat has none.
func TestAgentMemory(t *testing.T) {
	svc, _, parent, _ := insideChat(t)
	roots, transcripts := svc.AgentMemory()
	if n, ok := transcripts[parent.id]; !ok || n != 0 || len(roots) != 0 {
		t.Fatalf("empty chat: %v, %v", roots, transcripts)
	}
	parent.mu.Lock()
	parent.items = []model.Item{{Kind: model.UserMessage, Text: "rolls"}}
	parent.mu.Unlock()
	id, err := svc.Fork(t.Context(), parent.id)
	testcheck.NoErr(t, err)
	side := svc.opened(id)
	side.mu.Lock()
	side.items = []model.Item{{Text: "soup"}}
	side.mu.Unlock()
	_, transcripts = svc.AgentMemory()
	want := 3*uint64(reflect.TypeFor[model.Item]().Size()) + 5 + 4
	if len(transcripts) != 1 || transcripts[parent.id] != want {
		t.Errorf("with a side chat: %v, want one row of %d bytes", transcripts, want)
	}
	testcheck.NoErr(t, svc.CloseSide(id))
	testcheck.NoErr(t, svc.Sleep(parent.id))
	if _, transcripts := svc.AgentMemory(); len(transcripts) != 0 {
		t.Errorf("asleep: %v", transcripts)
	}
}

func BenchmarkTranscriptBytes(b *testing.B) {
	items := make([]model.Item, 5600)
	text := strings.Repeat("output", 1000)
	for i := range items {
		items[i] = model.Item{Text: text, Input: "input", Sent: time.Now()}
	}
	b.ReportAllocs()
	for b.Loop() {
		transcriptBytes(items, nil)
	}
}
