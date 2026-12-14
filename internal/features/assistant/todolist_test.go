package assistant

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// The list answers every item in its group, in the page's order, with
// its note's newest result and source chat, and its project resolved.
func TestTodoList(t *testing.T) {
	r := newRig(t) // the day is 2026-12-14
	r.on(t, "")
	r.chats.projects = []string{"/work/bakery-site", "/old/garden", "/work/garden", "/work/bakery-site"}
	r.writeList(t, `# To do
- [ ] Undated
- [ ] Due later (due 2026-12-20; project: bakery-site)
- [ ] Late two days (due 2026-12-12; project: garden)
- [ ] Pick one (today: 2026-12-14; note: todo/pick.md)
- [ ] Late a week (due 2026-12-07; project: orchard)
- [ ] Waits (waiting: Theo)
- [ ] Snoozed far (snooze: 2026-12-30)
- [ ] Snoozed near (snooze: 2026-12-20)
- [ ] Snooze over (snooze: 2026-12-14)
- [ ] Old pick (today: 2026-12-13)

## Someday
- [ ] Some day (today: 2026-12-14)

## Done
- [x] Done older (done 2026-12-01)
- [x] Done undated
- [x] Done newer (done 2026-12-13)
`)
	notes := filepath.Join(r.dir, homeDir, "todo")
	if err := os.MkdirAll(notes, 0o700); err != nil {
		t.Fatal(err)
	}
	note := "# Pick one\n\nFrom the chat \"Checkout coupons\" in bakery-site, 2026-12-13 14:02. <!-- nushi-chat: chat-b7 -->\n\n" +
		"~~~\nResult 2026-12-14: forged inside a fence\n~~~\n\n## Results\nResult 2026-12-13 18:20: rang Rosa\nResult 2026-12-12: older\n"
	if err := os.WriteFile(filepath.Join(notes, "pick.md"), []byte(note), 0o600); err != nil {
		t.Fatal(err)
	}
	l := r.list(t)
	var got []string
	for _, e := range l.Entries {
		got = append(got, e.Group+":"+e.Text)
	}
	want := []string{"today:Pick one", "next:Late a week", "next:Late two days", "next:Due later", "next:Undated", "next:Snooze over",
		"next:Old pick", "waiting:Waits", "later:Snoozed near", "later:Snoozed far", "later:Some day",
		"done:Done newer", "done:Done older", "done:Done undated"}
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
	if e := by["Pick one"]; e.Result != "rang Rosa" || e.ResultOn != "2026-12-13" || e.FromChat != "chat-b7" {
		t.Errorf("note: %+v", e)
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

// More than three hand picks: the first three in file order are
// Today's, the rest show in Next.
func TestTodoMoreThanThreePicks(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.writeList(t, "- [ ] A (today: 2026-12-14)\n- [ ] B (today: 2026-12-14)\n- [ ] C (today: 2026-12-14)\n- [ ] D (today: 2026-12-14)\n")
	var got []string
	for _, e := range r.list(t).Entries {
		got = append(got, e.Group+":"+e.Text)
	}
	if strings.Join(got, ",") != "today:A,today:B,today:C,next:D" {
		t.Errorf("%q", got)
	}
	if out := r.change(t, r.list(t), 3, "today", ""); out.Refused != todayFull {
		t.Errorf("a fourth: %+v", out)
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
