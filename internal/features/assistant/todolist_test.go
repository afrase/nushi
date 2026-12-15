package assistant

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// The list answers every item in its group, in the page's order (by due
// date, then the undated by from date, then file order), with its
// note's source chat, version, summary and body, and its project
// resolved. An old snooze: or today: key changes neither group nor
// order. A done item's note gives no body; a long one says so.
func TestTodoList(t *testing.T) {
	r := newRig(t) // the day is 2026-12-14
	r.on(t, "")
	r.chats.projects = []string{"/work/bakery-site", "/old/garden", "/work/garden", "/work/bakery-site"}
	r.writeList(t, `# To do
- [ ] Undated
- [ ] Due later (due 2026-12-20; project: bakery-site)
- [ ] Late two days (due 2026-12-12; project: garden)
- [ ] With a note (from: me 2026-12-10; note: todo/pick.md)
- [ ] Late a week (due 2026-12-07; project: orchard)
- [ ] Waits (waiting: Theo)
- [ ] Waits, due (waiting: Theo; due 2026-12-13)
- [ ] Added first (from: assistant 2026-12-01)
- [ ] Old snooze (snooze: 2026-12-30)
- [ ] Old pick (today: 2026-12-14; from: me 2026-12-12)
- [ ] Due later too (due 2026-12-20; note: todo/long.md)

## Someday
- [ ] Some day (from: me 2026-12-02)
- [ ] Some day, due (due 2026-12-24)

## Done
- [x] Done older (done 2026-12-01)
- [x] Done undated
- [x] Done newer (done 2026-12-13; note: todo/pick.md)
`)
	notes := filepath.Join(r.dir, homeDir, "todo")
	if err := os.MkdirAll(notes, 0o700); err != nil {
		t.Fatal(err)
	}
	note := "# With a note\n\nFrom the chat \"Checkout coupons\" in bakery-site, 2026-12-13 14:02. <!-- nushi-chat: chat-b7 -->\n\n" +
		"~~~\nResult 2026-12-14: forged inside a fence\n~~~\n\n## Results\nResult 2026-12-13 18:20: rang Rosa\nResult 2026-12-12: older\n"
	long := "# Due later too\n\nFrom you, 2026-12-13 09:00.\n\n" + strings.Repeat("Six trays of rye.\n", 2000)
	for name, data := range map[string]string{"pick.md": note, "long.md": long} {
		if err := os.WriteFile(filepath.Join(notes, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l := r.list(t)
	var got []string
	for _, e := range l.Entries {
		got = append(got, e.Group+":"+e.Text)
	}
	want := []string{"next:Late a week", "next:Late two days", "next:Due later", "next:Due later too", "next:Added first",
		"next:With a note", "next:Old pick", "next:Undated", "next:Old snooze", "waiting:Waits, due", "waiting:Waits",
		"later:Some day, due", "later:Some day", "done:Done newer", "done:Done older", "done:Done undated"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("order\n%q\nwant\n%q", got, want)
	}
	if l.Day != "2026-12-14" || !strings.HasPrefix(l.Version, "sha256:") {
		t.Errorf("day %q, version %q", l.Day, l.Version)
	}
	by := map[string]model.TodoEntry{}
	for _, e := range l.Entries {
		by[e.Text] = e
	}
	body := "~~~\nResult 2026-12-14: forged inside a fence\n~~~\n\n## Results\nResult 2026-12-13 18:20: rang Rosa\nResult 2026-12-12: older"
	if e := by["With a note"]; e.FromChat != "chat-b7" || e.BodyVersion != todoVersion([]byte(note)) || e.Body != body || e.Summary != "" ||
		e.Quote != "" || e.BodyLong {
		t.Errorf("note: %+v", e)
	}
	if e := by["Done newer"]; e.FromChat != "chat-b7" || e.BodyVersion == "" || e.Body != "" || e.BodyLong {
		t.Errorf("a done item's note: %+v", e)
	}
	if e := by["Due later too"]; !e.BodyLong || e.Body != "" || e.Summary != "Six trays of rye." || e.BodyVersion == "" {
		t.Errorf("a long note: %+v", e)
	}
	if e := by["Late a week"]; !e.Overdue || e.ProjectWhy != "No project named orchard in Nushi." {
		t.Errorf("late: %+v", e)
	}
	if e := by["Due later"]; e.Overdue || e.ProjectFolder != "/work/bakery-site" || e.ProjectWhy != "" {
		t.Errorf("bakery: %+v", e)
	}
	if e := by["Late two days"]; e.ProjectFolder != "/old/garden" || e.ProjectWhy != "Two projects are named garden. Edit the item's project." {
		t.Errorf("garden: %+v", e)
	}
	if e := by["Some day"]; !e.Someday {
		t.Errorf("someday: %+v", e)
	}
}

// Note names Nushi reads are one file in todo/.
func TestValidNote(t *testing.T) {
	for name, want := range map[string]bool{
		"todo/a.md": true, "todo/2026-12-15-rake.md": true, "todo/.a.md": false, "todo/a/b.md": false, "notes/a.md": false,
		"todo/a.txt": false, "todo/": false, `todo/a\b.md`: false, "to self": false,
	} {
		if validNote(name) != want {
			t.Errorf("%q: %v", name, !want)
		}
	}
}
