package api

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// A chat's archive time goes out in Unix milliseconds; one archived
// before the daemon kept the time, or not archived, says 0.
func TestChatProtoArchivedAt(t *testing.T) {
	at := time.UnixMilli(1_700_000_000_123)
	for _, tc := range []struct {
		name string
		rec  model.ChatRecord
		want int64
	}{
		{"archived", model.ChatRecord{Archived: true, ArchivedAt: at}, at.UnixMilli()},
		{"archived before the time was kept", model.ChatRecord{Archived: true}, 0},
		{"not archived", model.ChatRecord{}, 0},
	} {
		if got := chatProto(tc.rec).GetArchivedUnixMs(); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

// A queue event to a client that takes references names each large
// queued image by its hash, as items do, instead of sending its bytes
// with every change of the queue; a client without refs, and a small
// image, still get the bytes, and so does a message handed back to send
// again (Unqueue).
func TestQueueEventImagesGoAsReferences(t *testing.T) {
	large := model.Image{MimeType: "image/png", Data: bytes.Repeat([]byte{1}, refAbove+1), Hash: "h"}
	small := model.Image{MimeType: "image/png", Data: []byte{2}, Hash: "s"}
	queue := []model.Message{{ID: "m", Images: []model.Image{large, small}}}
	event := model.Event{ChatID: "c", Queue: &queue}

	got := toProto(event, true).GetQueue().GetMessages()[0].GetImages()
	if got[0].GetSha256() != "h" || got[0].GetData() != nil || got[0].GetSize() != refAbove+1 {
		t.Errorf("large image with refs: %q, %d bytes, size %d; want its hash and no bytes",
			got[0].GetSha256(), len(got[0].GetData()), got[0].GetSize())
	}
	if !bytes.Equal(got[1].GetData(), small.Data) {
		t.Error("small image with refs came without its bytes")
	}
	inline := toProto(event, false).GetQueue().GetMessages()[0].GetImages()
	if !bytes.Equal(inline[0].GetData(), large.Data) {
		t.Errorf("large image without refs: %d bytes, want %d", len(inline[0].GetData()), len(large.Data))
	}
	if back := messageProto(queue[0]).GetImages()[0]; !bytes.Equal(back.GetData(), large.Data) {
		t.Errorf("a message handed back to send again: %d bytes, want %d", len(back.GetData()), len(large.Data))
	}
}

// Where a tool call says the agent works goes out on its item: the
// worktree it entered, an empty path for its folder again, and nothing
// for any other call (API 152).
func TestItemProtoWorksIn(t *testing.T) {
	entered := itemProto(&model.Item{ID: "c", Kind: model.ToolCall, WorksIn: &model.AgentWorktree{Path: "/r/.claude/worktrees/made"}}, false)
	if w := entered.GetWorksIn(); w == nil || w.GetPath() != "/r/.claude/worktrees/made" {
		t.Errorf("entered: %v", w)
	}
	left := itemProto(&model.Item{ID: "c", Kind: model.ToolCall, WorksIn: &model.AgentWorktree{}}, false)
	if w := left.GetWorksIn(); w == nil || w.GetPath() != "" {
		t.Errorf("left: %v", w)
	}
	if w := itemProto(&model.Item{ID: "c", Kind: model.ToolCall}, false).GetWorksIn(); w != nil {
		t.Errorf("another call: %v", w)
	}
}

// A retry that waits says when its next try starts (API 186).
func TestItemProtoAgain(t *testing.T) {
	at := time.UnixMilli(1_790_000_000_123)
	if got := itemProto(&model.Item{Again: at}, false).Again; got != 1_790_000_000_123 {
		t.Errorf("the next try is at %d", got)
	}
	if got := itemProto(&model.Item{}, false).Again; got != 0 {
		t.Errorf("no try is at %d", got)
	}
}

// A retried mark says why the try before failed (API 195).
func TestItemProtoRetriedWhy(t *testing.T) {
	if got := itemProto(&model.Item{RetriedWhy: "Overloaded"}, false).RetriedWhy; got != "Overloaded" {
		t.Errorf("got %q", got)
	}
}

// A related worktree carries its workflow's run id; a subagent's has none.
// One the chat's own agent's command made says so (API 169); the others
// don't.
func TestRelatedProtoRunID(t *testing.T) {
	got := relatedProto([]model.RelatedWorktree{{Path: "/repo/wt", CallID: "wf", RunID: "wf_1"}, {Path: "/repo/sub", CallID: "toolu_1"},
		{Path: "/repo/.worktrees/tidy-feed", CallID: "toolu_2", Own: true}})
	if got[0].GetRunId() != "wf_1" || got[0].GetCallId() != "wf" || got[1].GetRunId() != "" {
		t.Errorf("run ids: %v", got)
	}
	if got[0].GetOwn() || got[1].GetOwn() || !got[2].GetOwn() || got[2].GetCallId() != "toolu_2" {
		t.Errorf("own: %v", got)
	}
}

// A turn's time worked goes out once the daemon counted it: worked, and
// when it began to work again (0 while it waits); unset when not known,
// so the app counts from the turn's start as with an older daemon.
func TestStatusProtoWorked(t *testing.T) {
	since := time.UnixMilli(1_700_000_000_123)
	st := statusProto(model.Status{Busy: true, Started: since.Add(-time.Minute), Worked: 42 * time.Second, Working: since, Timed: true})
	if st.Worked == nil || st.GetWorked() != 42_000 || st.WorkingSince != since.UnixMilli() {
		t.Errorf("working: worked %v, since %d", st.Worked, st.WorkingSince)
	}
	st = statusProto(model.Status{Busy: true, Worked: 42 * time.Second, Timed: true})
	if st.Worked == nil || st.WorkingSince != 0 {
		t.Errorf("waiting: worked %v, since %d", st.Worked, st.WorkingSince)
	}
	if st = statusProto(model.Status{Busy: true, Started: since}); st.Worked != nil || st.WorkingSince != 0 {
		t.Errorf("not known: worked %v, since %d", st.Worked, st.WorkingSince)
	}
}

// The assistant's fields go out as the daemon has them (API 170): the
// chat's mark, an item's schedule, quiet and compaction flags, a turn
// end's quiet flag and item range, and the two events with no chat.
func TestAssistantFieldsProto(t *testing.T) {
	if !chatProto(model.ChatRecord{ID: "c", Assistant: true}).GetAssistant() || chatProto(model.ChatRecord{ID: "c"}).GetAssistant() {
		t.Error("the chat's assistant mark")
	}
	it := itemProto(&model.Item{ID: "u", Kind: model.UserMessage, Scheduled: "Morning prep", Quiet: true}, false)
	if it.GetScheduled() != "Morning prep" || !it.GetQuiet() || it.GetCompaction() {
		t.Errorf("a scheduled message: %v", it)
	}
	if it := itemProto(&model.Item{ID: "t", Kind: model.ToolCall, Compaction: true}, false); !it.GetCompaction() || it.GetQuiet() || it.GetScheduled() != "" {
		t.Errorf("a compaction: %v", it)
	}
	st := statusProto(model.Status{Ended: model.TurnDone, Quiet: true})
	if !st.GetQuiet() {
		t.Errorf("a quiet turn's end: %v", st)
	}
	a := model.Assistant{On: true, ChatID: "c_8f2a", Agent: "claude", Home: "/data/assistant/home", Problem: "Install git first.",
		OffersOff: true, OffersProblem: "Can't read options.json: bad JSON", AgentNext: "codex",
		AgentNextSideChat: true, AgentProblem: "the agent's session didn't open"}
	got := toProto(model.Event{Assistant: &a}, false).GetAssistant()
	if got.GetOn() != a.On || got.GetChatId() != a.ChatID || got.GetAgent() != a.Agent || got.GetHome() != a.Home || got.GetProblem() != a.Problem ||
		got.GetOffersOff() != a.OffersOff || got.GetOffersProblem() != a.OffersProblem || got.GetAgentNext() != a.AgentNext ||
		got.GetAgentNextSideChat() != a.AgentNextSideChat || got.GetAgentProblem() != a.AgentProblem {
		t.Errorf("the assistant's event: %v", got)
	}
	if e := toProto(model.Event{SchedulesChanged: true}, false); !e.GetSchedulesChanged() || e.GetChatId() != "" {
		t.Errorf("the schedules' event: %v", e)
	}
}

// A message from another chat goes out with that chat, on its item and
// on its queue entry, and an ended label with how it ended; a chat
// another chat started names it (ADR 0170).
func TestFromChatProto(t *testing.T) {
	from := &model.FromChat{ID: "k3Xq", Title: "Checkout rework"}
	it := itemProto(&model.Item{ID: "u", Kind: model.UserMessage, Text: "Run the tests.", FromChat: from}, false)
	if f := it.GetFromChat(); f.GetId() != "k3Xq" || f.GetTitle() != "Checkout rework" || f.GetEnded() != "" {
		t.Errorf("a message from a chat: %v", it)
	}
	label := itemProto(&model.Item{ID: "e", Kind: model.UserMessage, FromChat: &model.FromChat{ID: "p1", Title: "Price labels", Ended: model.ChatEndedDone}}, false)
	if label.GetFromChat().GetEnded() != "done" || label.GetText() != "" {
		t.Errorf("an ended label: %v", label)
	}
	if itemProto(&model.Item{ID: "m", Kind: model.UserMessage}, false).GetFromChat() != nil {
		t.Error("the user's own message names a chat")
	}
	q := queueProto([]model.Message{{ID: "q1", Text: "Update the seed list.", FromChat: from}, {ID: "q2", Text: "mine"}}, false)
	if q.GetMessages()[0].GetFromChat().GetId() != "k3Xq" || q.GetMessages()[1].GetFromChat() != nil {
		t.Errorf("the queue: %v", q)
	}
	if chatProto(model.ChatRecord{ID: "n", StartedBy: "k3Xq"}).GetStartedBy() != "k3Xq" || chatProto(model.ChatRecord{ID: "u"}).GetStartedBy() != "" {
		t.Error("started_by")
	}
}

// A schedule goes out with its times in Unix milliseconds (0 for none),
// and its last and running runs only when it has them.
func TestScheduleProto(t *testing.T) {
	at := func(m int64) time.Time { return time.UnixMilli(1_765_000_000_000 + m) }
	last := model.ScheduleRun{ID: "r1", File: "morning-prep.md", Name: "Morning prep", Due: at(1), Started: at(2), Ended: at(3),
		Outcome: model.OutcomeQuiet, Note: "nothing to prep", Report: "Tidied 4 notes."}
	sc := model.Schedule{File: "morning-prep.md", Name: "Morning prep", When: "weekdays sometime 08:00-10:00",
		Words: "Weekdays, sometime 08:00 to 10:00", On: true, Dream: true, Late: true, OnceADay: true, Problem: "Can't read schedules/morning-prep.md: no when.",
		Added: at(4), Next: at(5), NextEnd: at(6), Last: &last}
	got := scheduleProto(&sc)
	if got.GetFile() != sc.File || got.GetName() != sc.Name || got.GetWhen() != sc.When || got.GetWords() != sc.Words ||
		!got.GetOn() || !got.GetDream() || !got.GetLate() || !got.GetOnceADay() || got.GetProblem() != sc.Problem ||
		got.GetAdded() != at(4).UnixMilli() || got.GetNext() != at(5).UnixMilli() || got.GetNextEnd() != at(6).UnixMilli() {
		t.Errorf("the schedule: %v", got)
	}
	r := got.GetLast()
	if r.GetId() != "r1" || r.GetFile() != last.File || r.GetName() != last.Name || r.GetDue() != at(1).UnixMilli() ||
		r.GetStarted() != at(2).UnixMilli() || r.GetEnded() != at(3).UnixMilli() || r.GetOutcome() != "quiet" ||
		r.GetNote() != last.Note || r.GetReport() != last.Report {
		t.Errorf("its last run: %v", r)
	}
	if got.GetRunning() != nil {
		t.Errorf("a running run it doesn't have: %v", got.GetRunning())
	}
	queued := scheduleProto(&model.Schedule{File: "weekly.md", Running: &model.ScheduleRun{ID: "r2", Due: at(7)}})
	if queued.GetNext() != 0 || queued.GetLate() || queued.GetOnceADay() || queued.GetLast() != nil || queued.GetRunning().GetStarted() != 0 || queued.GetRunning().GetOutcome() != "" {
		t.Errorf("a queued run: %v", queued)
	}
}

// A dream run goes out with every field, its times in Unix milliseconds
// (0 for one not undone), and its files' lines as they are.
func TestDreamProto(t *testing.T) {
	at := func(m int64) time.Time { return time.UnixMilli(1_765_000_000_000 + m) }
	d := model.Dream{Run: "run-1", Commit: "c2", Before: "c0", Started: at(1), Ended: at(2), Report: "Added 3 lines, journal for Sat 12 Dec.",
		Days: []string{"2026-12-12", "2026-12-13"}, Added: 3, Removed: 1, TrackedBefore: 120, ChatChanged: true, NewRules: true,
		Undone: at(3), Restored: "restored/2026-12-14-3f9a0c1e", Kept: []string{"memory/garden.md"}, NoUndo: true,
		Files: []model.DreamFile{{Path: "MEMORY.md", Added: []string{"- 2026-12-12 Mika prefers short 1:1s"}, Removed: []string{"- Mika likes long 1:1s"}, More: 2}}}
	got := dreamProto(&d)
	if got.GetRun() != d.Run || got.GetCommit() != d.Commit || got.GetBefore() != d.Before || got.GetStarted() != at(1).UnixMilli() ||
		got.GetEnded() != at(2).UnixMilli() || got.GetReport() != d.Report || !slices.Equal(got.GetDays(), d.Days) ||
		got.GetAdded() != 3 || got.GetRemoved() != 1 || got.GetTrackedBefore() != 120 || !got.GetChatChanged() || !got.GetNewRules() ||
		got.GetUndone() != at(3).UnixMilli() || got.GetRestored() != d.Restored || !slices.Equal(got.GetKept(), d.Kept) || !got.GetNoUndo() {
		t.Errorf("the dream: %v", got)
	}
	f := got.GetFiles()
	if len(f) != 1 || f[0].GetPath() != "MEMORY.md" || !slices.Equal(f[0].GetAdded(), d.Files[0].Added) ||
		!slices.Equal(f[0].GetRemoved(), d.Files[0].Removed) || f[0].GetMore() != 2 {
		t.Errorf("its files: %v", f)
	}
	if in := dreamProto(&model.Dream{Run: "run-2"}); in.GetUndone() != 0 || len(in.GetFiles()) != 0 || in.GetRestored() != "" || len(in.GetKept()) != 0 || in.GetNoUndo() {
		t.Errorf("a dream in place with no files: %v", in)
	}
}

func TestItemProtoPullActions(t *testing.T) {
	it := model.Item{Kind: model.ToolCall, ToolKind: "execute", Title: "Run", Input: `{"command":"git push && gh pr create && gh pr merge 42"}`}
	for _, status := range []string{"failed", "in_progress", "completed"} {
		it.Status = status
		got := itemProto(&it, false)
		if got.CommandSummary != "git push && gh pr create && gh pr merge" {
			t.Errorf("summary %q", got.CommandSummary)
		}
		a := got.PullActions
		if status != "completed" {
			if a != nil {
				t.Errorf("%s: unexpected actions %v", status, a)
			}
			continue
		}
		if a == nil || !a.Push || a.Creates != 1 || !a.Merge || a.MergeNumber != "42" {
			t.Errorf("actions %v", a)
		}
	}
}
