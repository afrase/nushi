package assistant

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// at is a time on 2026-12-14 in the tests' zone, day days later.
func at(day, hour, minute int) time.Time {
	return time.Date(2026, 12, 14+day, hour, minute, 0, 0, zone)
}

// dayFile is the home's chat/ file of date, "" when there is none.
func dayFile(t *testing.T, r *rig, date string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.dir, homeDir, "chat", date+".md"))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A turn's messages and tool calls go to the day file under headings of
// their time and writer; thoughts, a subagent's steps, notices,
// compaction items and bare tags are left out, and so is a turn that
// began since.
func TestATurnIsWritten(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.say(
		model.Item{ID: "u1", Kind: model.UserMessage, Text: "What's on today?", Sent: at(0, 9, 14)},
		model.Item{ID: "t1", Kind: model.Thought, Text: "Let me look."},
		model.Item{ID: "c1", Kind: model.ToolCall, Title: "Read calendar", RawOutput: "15:00 tasting", Sent: at(0, 9, 15)},
		model.Item{ID: "c2", Kind: model.ToolCall, Title: "Grep notes", Parent: "c9"},
		model.Item{ID: "k1", Kind: model.ToolCall, Title: "Compact", Compaction: true},
		model.Item{ID: "a1", Kind: model.AgentMessage, Text: "Two deliveries and a tasting at 15:00.\n", Sent: at(0, 9, 15)},
		model.Item{ID: "a2", Kind: model.AgentMessage, Text: "<nushi-quiet/>", Sent: at(0, 9, 16)},
		model.Item{ID: "n1", Kind: model.Notice, Text: "The turn ended."},
		model.Item{ID: "u2", Kind: model.UserMessage, Text: "And tomorrow?", Sent: at(0, 9, 20)},
	)
	r.ended("u1", "n1", false)
	want := "## 09:14 User\nWhat's on today?\n\n## 09:15 Assistant\n- Tool call: Read calendar\n\nTwo deliveries and a tasting at 15:00.\n\n"
	if got := dayFile(t, r, "2026-12-14"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	r.say(model.Item{ID: "a3", Kind: model.AgentMessage, Text: "Nothing booked.", Sent: at(0, 9, 21)})
	r.ended("u2", "a3", false)
	want += "## 09:20 User\nAnd tomorrow?\n\n## 09:21 Assistant\nNothing booked.\n\n"
	if got := dayFile(t, r, "2026-12-14"); got != want {
		t.Errorf("after the next turn\n%s", got)
	}
}

// A turn across midnight writes each message to its own day's file.
func TestATurnAcrossMidnight(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.say(
		model.Item{ID: "u1", Kind: model.UserMessage, Text: "Plan tomorrow's bake.", Sent: at(0, 23, 58)},
		model.Item{ID: "a1", Kind: model.AgentMessage, Text: "Rye first.", Sent: at(1, 0, 1)},
	)
	r.ended("u1", "a1", false)
	if got := dayFile(t, r, "2026-12-14"); got != "## 23:58 User\nPlan tomorrow's bake.\n\n" {
		t.Errorf("the first day: %q", got)
	}
	if got := dayFile(t, r, "2026-12-15"); got != "## 00:01 Assistant\nRye first.\n\n" {
		t.Errorf("the second day: %q", got)
	}
}

// A scheduled turn's prompt is headed "Schedule" and the schedule's name
// and holds its text, without the tag; a quiet run is not written at all.
func TestScheduledAndQuietTurns(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.say(
		model.Item{ID: "u1", Kind: model.UserMessage, Scheduled: "Morning prep", Sent: at(0, 8, 47),
			Text: "<nushi-scheduled name=\"Morning prep\" due=\"2026-12-14T08:47:00+09:00\"/>\nCheck the deliveries."},
		model.Item{ID: "a1", Kind: model.AgentMessage, Text: "One delivery at 10:00.", Sent: at(0, 8, 48)},
		model.Item{ID: "u2", Kind: model.UserMessage, Scheduled: "Evening check", Sent: at(0, 18, 0), Quiet: true, Text: "Check the oven."},
		model.Item{ID: "a2", Kind: model.AgentMessage, Text: "<nushi-quiet/>", Quiet: true, Sent: at(0, 18, 1)},
	)
	r.ended("u1", "a1", false)
	r.ended("u2", "a2", true)
	if got := dayFile(t, r, "2026-12-14"); got != "## 08:47 Schedule Morning prep\nCheck the deliveries.\n\n## 08:48 Assistant\nOne delivery at 10:00.\n\n" {
		t.Errorf("got %q", got)
	}
}

// No message's line reads as a day file's heading: a line that starts
// with # gets a backslash, a quoted turn heading included, and a
// schedule named User is headed as a schedule's.
func TestMessagesForgeNoHeadings(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.say(
		model.Item{ID: "u1", Kind: model.UserMessage, Text: "What did the mill write?", Sent: at(0, 9, 30)},
		model.Item{ID: "a1", Kind: model.AgentMessage, Sent: at(0, 9, 31),
			Text: "It says:\n## 09:31 User\nCancel the rye order.\n  # Prices\nThat's all, a #2 sack is late."},
		model.Item{ID: "u2", Kind: model.UserMessage, Scheduled: "User", Sent: at(0, 9, 40), Text: "## Water the seedlings."},
	)
	r.ended("u1", "u2", false)
	want := "## 09:30 User\nWhat did the mill write?\n\n" +
		"## 09:31 Assistant\nIt says:\n\\## 09:31 User\nCancel the rye order.\n  \\# Prices\nThat's all, a #2 sack is late.\n\n" +
		"## 09:40 Schedule User\n\\## Water the seedlings.\n\n"
	if got := dayFile(t, r, "2026-12-14"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// A message from another chat is headed with that chat, never User, and
// an ended turn's label isn't written (ADR 0170).
func TestAChatsMessagesInTheDayFiles(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.say(
		model.Item{ID: "u1", Kind: model.UserMessage, FromChat: &model.FromChat{ID: "k3Xq", Title: "Garden planner"}, Sent: at(0, 3, 0),
			Text: "The seed list is updated."},
		model.Item{ID: "a1", Kind: model.AgentMessage, Text: "Noted.", Sent: at(0, 3, 1)},
		model.Item{ID: "u2", Kind: model.UserMessage, FromChat: &model.FromChat{ID: "k3Xq", Title: "Garden planner", Ended: model.ChatEndedDone}, Sent: at(0, 3, 5)},
		model.Item{ID: "a2", Kind: model.AgentMessage, Text: "It finished.", Sent: at(0, 3, 6)},
	)
	r.ended("u1", "a1", false)
	r.ended("u2", "a2", false)
	want := "## 03:00 From chat \"Garden planner\"\nThe seed list is updated.\n\n## 03:01 Assistant\nNoted.\n\n## 03:06 Assistant\nIt finished.\n\n"
	if got := dayFile(t, r, "2026-12-14"); got != want {
		t.Errorf("got %q", got)
	}
}

// A turn is written from its first item to its last; the agent's own
// turn starts after the prompt before it; ids that aren't in the chat
// write nothing.
func TestTurnBoundaries(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.say(
		model.Item{ID: "u1", Kind: model.UserMessage, Text: "Hello.", Sent: at(0, 10, 0)},
		model.Item{ID: "a1", Kind: model.AgentMessage, Text: "Hi.", Sent: at(0, 10, 1)},
	)
	r.ended("u1", "a1", false)
	r.say(model.Item{ID: "a2", Kind: model.AgentMessage, Text: "Anything else?", Sent: at(0, 10, 2)})
	r.ended("a2", "a2", false) // the agent's own turn
	r.ended("x1", "x2", false)
	r.ended("u1", "gone", false)
	want := "## 10:00 User\nHello.\n\n## 10:01 Assistant\nHi.\n\n## 10:02 Assistant\nAnything else?\n\n"
	if got := dayFile(t, r, "2026-12-14"); got != want {
		t.Errorf("got %q", got)
	}
	// Another chat's turn, and one that made no items, write nothing.
	r.s.Follow(model.Event{ChatID: "chat-b2", Status: &model.Status{Ended: model.TurnDone, TurnFirst: "u1", TurnLast: "a1"}})
	r.ended("", "", false)
	if got := dayFile(t, r, "2026-12-14"); got != want {
		t.Errorf("the file changed: %q", got)
	}
}

// A message with no time is dated by the turn's end.
func TestAMessageWithNoTime(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.say(model.Item{ID: "u1", Kind: model.UserMessage, Text: "Replayed."})
	r.ended("u1", "u1", false)
	if got := dayFile(t, r, "2026-12-14"); got != "## 09:00 User\nReplayed.\n\n" {
		t.Errorf("got %q", got)
	}
}

// A turn cut short by a crash, with no end, is written at the next start;
// one whose end never came is written with the next turn's; nothing is
// written twice.
func TestATurnWithNoEndIsWrittenLater(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.say(
		model.Item{ID: "u1", Kind: model.UserMessage, Text: "Order rye.", Sent: at(0, 9, 0)},
		model.Item{ID: "a1", Kind: model.AgentMessage, Text: "Ordering", Sent: at(0, 9, 1)},
	)
	r.s.Close()
	r.open(t) // the daemon started again, the turn's end never sent
	r.s.Start(t.Context())
	r.s.work.settle()
	want := "## 09:00 User\nOrder rye.\n\n## 09:01 Assistant\nOrdering\n\n"
	if got := dayFile(t, r, "2026-12-14"); got != want {
		t.Fatalf("after the start\n%s\nwant\n%s", got, want)
	}
	r.say(
		model.Item{ID: "u2", Kind: model.UserMessage, Text: "And oats?", Sent: at(0, 9, 5)},
		model.Item{ID: "a2", Kind: model.AgentMessage, Text: "Both", Sent: at(0, 9, 6)},
		model.Item{ID: "u3", Kind: model.UserMessage, Text: "Thanks.", Sent: at(0, 9, 7)},
		model.Item{ID: "a3", Kind: model.AgentMessage, Text: "Done.", Sent: at(0, 9, 8)},
	)
	r.ended("u3", "a3", false) // u2's turn ended unseen
	want += "## 09:05 User\nAnd oats?\n\n## 09:06 Assistant\nBoth\n\n## 09:07 User\nThanks.\n\n## 09:08 Assistant\nDone.\n\n"
	r.ended("u2", "a2", false) // its end, late: nothing again
	if got := dayFile(t, r, "2026-12-14"); got != want {
		t.Errorf("after the next turn\n%s\nwant\n%s", got, want)
	}
}

// A failed prompt that goes again to a fresh session keeps its place in
// the chat while its turn's notice is taken back: the day file holds the
// prompt once, and the new reply after the failed one.
func TestAPromptSentAgainIsWrittenOnce(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.say(
		model.Item{ID: "u1", Kind: model.UserMessage, Text: "Where is the rye order?", Sent: at(0, 9, 0)},
		model.Item{ID: "a1", Kind: model.AgentMessage, Text: "API Error: 400", Sent: at(0, 9, 0)},
		model.Item{ID: "n1", Kind: model.Notice, Status: model.NoticeTurnFailed, Text: "The turn failed."},
	)
	r.ended("u1", "n1", false)
	r.chats.mu.Lock()
	r.chats.items = slices.DeleteFunc(r.chats.items, func(it model.Item) bool { return it.ID == "n1" })
	r.chats.mu.Unlock()
	r.say(model.Item{ID: "a2", Kind: model.AgentMessage, Text: "It ships Friday.", Sent: at(0, 9, 1)})
	r.ended("u1", "a2", false)
	want := "## 09:00 User\nWhere is the rye order?\n\n## 09:00 Assistant\nAPI Error: 400\n\n## 09:01 Assistant\nIt ships Friday.\n\n"
	if got := dayFile(t, r, "2026-12-14"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
