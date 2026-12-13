package assistant

import (
	"context"
	"fmt"
	"testing"
)

// Every turn of one dream run records the same run id; the next run,
// even at the same instant, gets another.
func TestDreamRunSharesOneID(t *testing.T) {
	r, _, _ := dreamRig(t, func(context.Context, string) (string, error) { return "Done.", nil })
	for day := 8; day <= 13; day++ {
		putHome(t, r, fmt.Sprintf("chat/2026-12-%02d.md", day), "## 09:00 User\nHello.\n\n")
	}
	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	putHome(t, r, "chat/2026-12-13.md", "## 09:00 User\nHello.\n\n## 09:30 User\nAgain.\n\n")
	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	dreams := readDreamsOf(t, r)
	if len(dreams) != 3 {
		t.Fatalf("%d records, want 3", len(dreams))
	}
	first, second := dreams[0].Run, dreams[2].Run
	if first == "" || dreams[1].Run != first {
		t.Errorf("the first run's turns: %q and %q", first, dreams[1].Run)
	}
	if second == "" || second == first {
		t.Errorf("the second run's id %q, the first's %q", second, first)
	}
}
