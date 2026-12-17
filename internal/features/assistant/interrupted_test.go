package assistant

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// memoryCut is MEMORY.md as the cut-short dream of these tests left it.
const memoryCut = memoryBefore + "- 2026-12-13 Calls the mill on Fridays.\n"

// A dream turn that fails after it edited the home is kept in
// dreams.json as interrupted: the Memory page lists it, with its
// change counted, and names it for Undo. The next dream takes the same
// days again, from the files as the cut turn left them; Undo then steps
// the cut run back.
func TestInterruptedDreamIsKept(t *testing.T) {
	var r *rig
	var seen []string
	fail := true
	r = storeRig(t, func(context.Context, string) (string, error) {
		seen = append(seen, read(t, r, memoryFile))
		if fail {
			putHome(t, r, memoryFile, memoryCut)
			return "", errors.New("agent exited")
		}
		return "Nothing new.", nil
	})
	putHome(t, r, memoryFile, memoryBefore)
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill on Fridays.\n\n")
	if _, err := r.s.Dream(t.Context(), false, func() {}); err == nil {
		t.Fatal("no error")
	}
	recs := readDreamsOf(t, r)
	if len(recs) != 1 {
		t.Fatalf("dreams.json %+v", recs)
	}
	rec := recs[0]
	if !rec.Interrupted || rec.Report != interruptedReport || len(rec.Offsets) != 0 || rec.Added != 1 || rec.Removed != 0 ||
		!slices.Equal(rec.Days, []string{"2026-12-13"}) || rec.Run == "" || rec.Before == "" || rec.Commit == rec.Before {
		t.Errorf("the cut turn's record %+v", rec)
	}
	if st := r.s.current(); st.DreamInProgress || st.DreamTurn != nil || len(st.Dreamed) != 0 {
		t.Errorf("state %+v", st)
	}
	d, err := r.s.Dreams(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.List) != 1 || d.Next != rec.Run || d.List[0].Report != interruptedReport || len(d.List[0].Files) != 1 {
		t.Errorf("the Memory page's dreams %+v", d)
	}

	fail = false
	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[1] != memoryCut {
		t.Errorf("the next dream started on MEMORY.md\n%s", seen[len(seen)-1])
	}
	if got := r.s.current().Dreamed["chat/2026-12-13.md"]; got == 0 {
		t.Error("the next dream didn't take the cut run's day")
	}
	if _, err := r.s.Undo(t.Context(), rec.Run); err != nil {
		t.Fatal(err)
	}
	if got := read(t, r, memoryFile); got != memoryBefore {
		t.Errorf("MEMORY.md after the undo:\n%s", got)
	}
}

// A dream cut short by the daemon's end is kept as interrupted at the
// next start, and shared, as the home may have been written before it;
// one cut short before it changed anything keeps no record.
func TestInterruptedDreamByTheDaemonsEnd(t *testing.T) {
	for _, edits := range []bool{true, false} {
		r := storeRig(t, nil)
		putHome(t, r, memoryFile, memoryBefore)
		started := r.clock.now()
		if _, err := r.s.beginDream(t.Context(), dreamRecord{Run: "run-1", Started: started, Days: []string{"2026-12-13"}}); err != nil {
			t.Fatal(err)
		}
		if edits {
			putHome(t, r, memoryFile, memoryCut)
		}
		chats := r.s.chats
		r.open(t)
		r.s.chats, r.s.git = chats, storeGit{}
		r.s.Start(t.Context())
		recs := readDreamsOf(t, r)
		if !edits {
			if len(recs) != 0 {
				t.Errorf("a cut with no change kept %+v", recs)
			}
			continue
		}
		if len(recs) != 1 || recs[0].Run != "run-1" || !recs[0].Interrupted || recs[0].Added != 1 || !recs[0].Started.Equal(started) ||
			!recs[0].Shared { // anything may have written the home while no daemon ran
			t.Fatalf("dreams.json %+v", recs)
		}
		if st := r.s.current(); st.DreamInProgress || st.DreamTurn != nil {
			t.Errorf("state %+v", st)
		}
	}
}

// The dream's text asks to check that a line is not there before adding
// it: the turn after a cut one starts from what the cut one left.
func TestDreamTextChecksForALine(t *testing.T) {
	if !strings.Contains(dreamText, "\n- Before adding a line, check that it is not already there.\n") {
		t.Errorf("the dream's text:\n%s", dreamText)
	}
}
