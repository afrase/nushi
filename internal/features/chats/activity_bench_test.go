package chats

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/transcripts"
)

// BenchmarkRecentSixMonths is the assistant's chat after six months of 200
// turns a day (a prompt, a message, a tool call and a closing reply each),
// as its copy holds them: Activity over its last day, and what Today
// loads, the Mac's recent part (Daemon.macRecentItems) through Recent.
// Run only with -bench: the copy takes a while to write.
func BenchmarkRecentSixMonths(b *testing.B) {
	const days, turns = 183, 200
	agent := &fakeAgent{}
	must(b, json.Unmarshal([]byte(claudeSession), &agent.session))
	store, err := transcripts.Open(filepath.Join(b.TempDir(), "transcripts"))
	must(b, err)
	first := time.Date(2026, 6, 1, 0, 0, 0, 0, actZone)
	text := strings.Repeat("Mika moved the review with Ben to Thursday. ", 5)
	prev := ""
	for d := range days {
		var items []model.Item
		var after []string
		for i := range turns {
			at := first.AddDate(0, 0, d).Add(7*time.Hour + time.Duration(i)*4*time.Minute)
			id := fmt.Sprintf("d%d-t%d-", d, i)
			for _, it := range []model.Item{
				userAt(id+"u", "What is next for Atlas?", at), agentAt(id+"a", text, at.Add(10*time.Second)),
				callAt(id+"c", at.Add(20*time.Second), at.Add(40*time.Second)), agentAt(id+"r", text, at.Add(50*time.Second)),
			} {
				items, after, prev = append(items, it), append(after, prev), it.ID
			}
		}
		must(b, store.Append("assistant", items, after))
	}
	if copies, err := store.List(); err == nil && len(copies) == 1 {
		b.Logf("the copy: %d MB, %d items", copies[0].Bytes>>20, days*turns*4)
	}
	sessions := &memSessions{}
	last := first.AddDate(0, 0, days-1)
	sessions.stored = []model.ChatRecord{{ID: "assistant", Agent: "claude", Folder: b.TempDir(), Title: "Assistant", Assistant: true, HasMessages: true,
		Created: first, Updated: last.Add(23 * time.Hour)}}
	svc := New(b.Context(), []Kind{{Harness: testHarness{Name: "claude", Title: "Claude"}, Launch: agent.launch}},
		Options{Scratch: b.TempDir(), Copies: store, Sessions: sessions, Remembered: &memModes{}, CopiesOn: func() bool { return true }})
	svc.Run()
	b.Cleanup(func() {
		svc.Close()
		svc.cancel()
		svc.loops.Wait()
	})
	svc.ShowAssistant(true)

	activity := func(b *testing.B) {
		b.Helper()
		for b.Loop() {
			n := 0
			must(b, svc.Activity(last, last.AddDate(0, 0, 1), "", func(a model.ChatActivity) bool {
				n = len(a.Turns)
				return true
			}))
			if n != turns {
				b.Fatalf("%d turns", n)
			}
		}
	}
	// The first read after a start builds the copy's index (transcripts'
	// indexLocked): timed once, apart from the warm reads below.
	cold := time.Now()
	must(b, svc.Activity(last, last.AddDate(0, 0, 1), "", func(model.ChatActivity) bool { return true }))
	b.Logf("the first Activity, its index cold: %v", time.Since(cold))
	b.Run("activity one day", activity)
	b.Run("today recent part", func(b *testing.B) {
		for b.Loop() {
			part, err := svc.Recent("assistant", 200)
			must(b, err)
			if len(part.Chat.Items) < 200 {
				b.Fatalf("%d items", len(part.Chat.Items))
			}
		}
	})
	b.Run("activity one day, chat found", activity)
}

// must fails the benchmark on err.
func must(b *testing.B, err error) {
	b.Helper()
	if err != nil {
		b.Fatal(err)
	}
}
