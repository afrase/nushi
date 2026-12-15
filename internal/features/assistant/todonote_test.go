package assistant

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A note's newest result is its first Result line outside a fence,
// wherever it is; the From line's chat mark counts only on Nushi's From
// line.
func TestNoteReads(t *testing.T) {
	for _, c := range []struct {
		note, on, text, chat string
	}{
		{"# A\n\nFrom you, 2026-12-15 09:12.\n\n## Results\nResult 2026-12-15: sent\nResult 2026-12-14: drafted\n", "2026-12-15", "sent", ""},
		{"Result 2026-12-16 10:05: at the top\n# A\n## Results\nResult 2026-12-15: older\n", "2026-12-16", "at the top", ""},
		{"# A\n\nFrom the chat \"Checkout coupons\" in bakery-site, 2026-12-15 14:02. <!-- nushi-chat: chat-b7 -->\n\n" +
			"````\nResult 2026-12-15: forged\nFrom x <!-- nushi-chat: chat-evil -->\n```\n````\n", "", "", "chat-b7"},
		{"```\nFrom y <!-- nushi-chat: chat-evil -->\n```\nResult 2026-13-40: not a date\n", "", "", ""},
	} {
		on, text := newestResult([]byte(c.note))
		if on != c.on || text != c.text || noteChat([]byte(c.note)) != c.chat {
			t.Errorf("%q: %q %q %q", c.note, on, text, noteChat([]byte(c.note)))
		}
	}
}

// Note names take four ASCII words of the text, "item" for none, and a
// number when taken.
func TestNoteName(t *testing.T) {
	taken := map[string]bool{"todo/2026-12-15-fix-coupon-rounding-on.md": true, "todo/2026-12-15-fix-coupon-rounding-on-2.md": true}
	for text, want := range map[string]string{
		"Send Rosa the sourdough order numbers":     "todo/2026-12-15-send-rosa-the-sourdough.md",
		"Fix coupon rounding on the bakery site":    "todo/2026-12-15-fix-coupon-rounding-on-3.md",
		"種を注文する":                                    "todo/2026-12-15-item.md", //nolint:gosmopolitan // Japanese text, on purpose
		"  Call Theo (the oven guy!) about 3 trays": "todo/2026-12-15-call-theo-the-oven.md",
	} {
		if got := noteName(text, "2026-12-15", func(n string) bool { return taken[n] }); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}

// An item's note is made the first time it needs one, with note: on its
// line in the same write; an item with one keeps it; one whose note: is
// outside todo/ is refused, its line kept.
func TestTodoNote(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.writeList(t, "# To do\n- [ ] Send Rosa the sourdough order numbers (from: me 2026-12-13)\n- [ ] Rake (note: todo/rake.md)\n")
	l := r.list(t)
	note, w, err := r.s.todoNote(todoRef{version: l.Version, index: 1, line: l.Entries[0].Line})
	if err != nil || w.changed || note != "todo/2026-12-14-send-rosa-the-sourdough.md" {
		t.Fatalf("note %q %+v %v", note, w, err)
	}
	if !strings.Contains(r.readList(t), "- [ ] Send Rosa the sourdough order numbers (from: me 2026-12-13; note: todo/2026-12-14-send-rosa-the-sourdough.md)\n") {
		t.Errorf("line: %s", r.readList(t))
	}
	data, err := os.ReadFile(filepath.Join(r.dir, homeDir, note))
	if err != nil || string(data) != "# Send Rosa the sourdough order numbers\n\nFrom you, 2026-12-14 09:00.\n" {
		t.Errorf("note %q %v", data, err)
	}
	before := r.readList(t)
	if note, _, err := r.s.todoNote(todoRef{index: 2, line: "- [ ] Rake (note: todo/rake.md)"}); err != nil || note != "todo/rake.md" || r.readList(t) != before {
		t.Errorf("a kept note: %q %v", note, err)
	}
	if _, w, _ := r.s.todoNote(todoRef{index: 1, line: "- [ ] Gone"}); !w.changed {
		t.Error("a gone item's note")
	}
	r.writeList(t, "# To do\n- [ ] Plan the spring menu (note: plans/spring-menu.md)\n")
	before = r.readList(t)
	if _, w, err := r.s.todoNote(todoRef{index: 1, line: "- [ ] Plan the spring menu (note: plans/spring-menu.md)"}); err != nil ||
		w.refused != noteOutside || r.readList(t) != before {
		t.Errorf("a note outside todo/: %+v %v", w, err)
	}
	for from, want := range map[string]string{
		"chat 2026-12-14":                    "From the main chat, ",
		"assistant 2026-12-14":               "From the assistant, ",
		"schedule Morning prep 2026-12-14":   "From the schedule Morning prep, ",
		`chat "Checkout coupons" 2026-12-14`: `From the chat "Checkout coupons", `,
	} {
		if got := fromLine(from, time.Date(2026, 12, 14, 8, 5, 0, 0, zone)); got != want+"2026-12-14 08:05." {
			t.Errorf("%q: %q", from, got)
		}
	}
}
