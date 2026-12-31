package chats

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// branchWorktrees has its folders on branch.
type branchWorktrees struct {
	stuckWorktrees
	branch string
}

func (w *branchWorktrees) Branch(context.Context, string) string { return w.branch }

// pullCall is one of testdata/pull_calls.json's calls, which the app's
// pull_link_test.dart and pull_live_card_test.dart read too: a tool call,
// completed unless Status says otherwise, its output naming a pull
// request; Opens says it links that pull request, Pushes that it pushed.
type pullCall struct {
	Title, Input, Tool, ToolKind, MCPTool, Status string
	Opens, Pushes                                 bool
}

// item is c as the chat has it.
func (c pullCall) item() model.Item {
	return model.Item{Kind: model.ToolCall, Status: cmp.Or(c.Status, "completed"), Title: c.Title, Input: c.Input,
		Tool: c.Tool, ToolKind: c.ToolKind, MCPTool: c.MCPTool, Text: "https://github.com/a/b/pull/7"}
}

// pullCalls reads testdata/pull_calls.json.
func pullCalls(t *testing.T) []pullCall {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "pull_calls.json"))
	testcheck.NoErr(t, err)
	var file struct{ Calls []pullCall }
	testcheck.NoErr(t, json.Unmarshal(b, &file))
	if len(file.Calls) == 0 {
		t.Fatal("no calls")
	}
	return file.Calls
}

// TestPushed: a completed tool call that ran git push or gh pr create, or
// a create_pull_request tool, pushed, by the calls the app reads too; one
// that didn't, or didn't complete, didn't, nor did a message.
func TestPushed(t *testing.T) {
	for _, c := range pullCalls(t) {
		if pushed(c.item()) != c.Pushes {
			t.Errorf("pushed %+v: %v", c, !c.Pushes)
		}
	}
	if pushed(model.Item{Kind: model.AgentMessage, Status: "completed", Text: "Run git push next."}) {
		t.Error("a message pushed")
	}
}

// branches are the branches of pushes.
func branches(pushes []model.BranchPush) []string {
	out := []string{}
	for _, p := range pushes {
		out = append(out, p.Branch)
	}
	return out
}

// TestFoundPullOnlyPushed (ADR 0059's amendment of 2026-11-16): a new chat
// on a branch with a pull request links nothing; once a tool call of its
// pushed the branch, that branch's is linked, and not in another chat on
// the same folder that didn't push; it goes when the branch changes and
// comes back with it; a fork keeps the pushed branches and its parent's
// life; a replayed push isn't one.
func TestFoundPullOnlyPushed(t *testing.T) {
	svc, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	other, err := svc.Start(t.Context(), "", c.record.Folder, false)
	testcheck.NoErr(t, err)
	wts := &branchWorktrees{branch: "sub"}
	c.mu.Lock()
	c.worktrees = wts
	c.mu.Unlock()
	opened := time.Now().Add(time.Hour)
	all := func(id string) string {
		s, err := svc.Session(id)
		testcheck.NoErr(t, err)
		return fmt.Sprint(numbers(s.AllPulls()))
	}
	found := func(id, branch string, n int) {
		var p *model.ChatGitHub
		if n > 0 {
			l := pullLink(n, branch)
			p = &l
		}
		testcheck.NoErr(t, svc.FoundPull(id, branch, p, opened))
	}
	update := func(u acp.SessionUpdate) {
		testcheck.NoErr(t, c.SessionUpdate(t.Context(), &acp.SessionNotification{SessionID: acp.SessionID(c.sid), Update: u}))
	}
	run := func(id, command string) {
		update(acp.SessionUpdate{SessionUpdate: "tool_call", ToolCall: &acp.ToolCall{ToolCallID: acp.ToolCallID(id), Title: command, Kind: "execute", Status: "pending"}})
		update(acp.SessionUpdate{SessionUpdate: "tool_call_update", ToolCallUpdate: &acp.ToolCallUpdate{ToolCallID: acp.ToolCallID(id), Status: "completed"}})
	}

	found(c.id, "sub", 7)
	run("t1", "git status")
	found(c.id, "sub", 7)
	if got := all(c.id); got != "[]" {
		t.Fatalf("a new chat took its branch's pull request: %s", got)
	}
	c.mu.Lock()
	c.replaying = true
	c.pushedLocked(model.Item{Kind: model.ToolCall, Status: "completed", Title: "git push"})
	c.replaying = false
	c.mu.Unlock()
	found(c.id, "sub", 7)
	if got := all(c.id); got != "[]" {
		t.Fatalf("a replayed push: %s", got)
	}

	run("t2", "git push -u origin sub")
	run("t3", "git push")
	s, _ := svc.Session(c.id)
	if p := s.Pushed; fmt.Sprint(branches(p)) != "[sub]" || p[0].First.IsZero() || p[0].Last.Before(p[0].First) {
		t.Fatalf("pushed: %+v", p)
	}
	found(c.id, "sub", 7)
	found(other, "sub", 7)
	if got, theirs := all(c.id), all(other); got != "[7]" || theirs != "[]" {
		t.Fatalf("after its push: %s; the other chat's: %s", got, theirs)
	}
	found(c.id, "main", 0)
	if got := all(c.id); got != "[]" {
		t.Fatalf("its branch left: %s", got)
	}
	found(c.id, "sub", 7)
	if got := all(c.id); got != "[7]" {
		t.Fatalf("back on its branch: %s", got)
	}

	s, _ = svc.Session(c.id)
	f := forkRecord("f", "s2", s)
	if fmt.Sprint(branches(f.Pushed)) != "[sub]" || fmt.Sprint(numbers(f.AllPulls())) != "[7]" || !f.Since.Equal(s.Created) || !f.Lived(s.Created) {
		t.Fatalf("the fork: %+v", f)
	}
}

// TestFoundPullOthersStay: a found pull request leaves one opened in the
// chat, one linked by hand and the one it was started from as they were,
// and one unlinked isn't found again; a chat remembers its last
// model.MaxPushed branches.
func TestFoundPullOthersStay(t *testing.T) {
	svc, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	c.gitHubHost = func(h string) bool { return h == "github.com" }
	c.mu.Lock()
	c.saveLocked(func(s *model.ChatRecord) { p := pullLink(3, ""); s.GitHub = &p })
	c.openedPullLocked(model.Item{Kind: model.ToolCall, Status: "completed", Input: `{"command": "gh pr create"}`, Text: "https://github.com/a/b/pull/12"})
	c.mu.Unlock()
	testcheck.NoErr(t, svc.AddPull(c.id, pullLink(8, "")))
	testcheck.NoErr(t, svc.FoundPull(c.id, "main", nil, time.Time{}))
	p3 := pullLink(3, "sub")
	testcheck.NoErr(t, svc.FoundPull(c.id, "sub", &p3, time.Time{}))
	if s, _ := svc.Session(c.id); fmt.Sprint(numbers(s.AllPulls())) != "[3 12 8]" {
		t.Fatalf("%v", numbers(s.AllPulls()))
	}

	wts := &branchWorktrees{}
	c.mu.Lock()
	c.worktrees = wts
	for i := range model.MaxPushed + 1 {
		wts.branch = fmt.Sprint("b", i)
		c.pushedLocked(model.Item{Kind: model.ToolCall, Status: "completed", Title: "git push"})
	}
	c.mu.Unlock()
	s, _ := svc.Session(c.id)
	if len(s.Pushed) != model.MaxPushed || s.Pushed[0].Branch != "b1" || s.PushedBranch("b0") {
		t.Fatalf("%v", branches(s.Pushed))
	}
	testcheck.NoErr(t, svc.UnlinkPull(c.id, pullLink(8, "")))
	p8 := pullLink(8, "b5")
	testcheck.NoErr(t, svc.FoundPull(c.id, "b5", &p8, time.Time{}))
	if s, _ := svc.Session(c.id); fmt.Sprint(numbers(s.AllPulls())) != "[3 12]" {
		t.Fatalf("found again once unlinked: %v", numbers(s.AllPulls()))
	}
}

// TestOpensPull: a completed tool call that opens a pull request, by the
// calls the app reads too, links the address in its output; one that
// doesn't, doesn't.
func TestOpensPull(t *testing.T) {
	known := func(h string) bool { return h == "github.com" }
	for _, c := range pullCalls(t) {
		if ok := len(openedPulls(c.item(), known)) > 0; ok != c.Opens {
			t.Errorf("openedPull %+v: %v", c, ok)
		}
	}
}

// A tool call that arrives completed (as Codex's image views do, and as
// ACP allows any call) ends there: a push in it counts, as one ended by
// an update does.
func TestACallThatArrivesCompletedPushed(t *testing.T) {
	svc, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	c.mu.Lock()
	c.worktrees = &branchWorktrees{branch: "sub"}
	c.mu.Unlock()
	testcheck.NoErr(t, c.SessionUpdate(t.Context(), &acp.SessionNotification{SessionID: acp.SessionID(c.sid), Update: acp.SessionUpdate{SessionUpdate: "tool_call",
		ToolCall: &acp.ToolCall{ToolCallID: "t1", Title: "git push -u origin sub", Kind: "execute", Status: "completed"}}}))
	s, err := svc.Session(c.id)
	testcheck.NoErr(t, err)
	if got := fmt.Sprint(branches(s.Pushed)); got != "[sub]" {
		t.Errorf("pushed %s", got)
	}
}

// TestPushedFromChanges: a push from Changes in the chat's folder is the
// chat's, as a tool call's is, so its branch's pull request is found; one
// from another folder isn't.
func TestPushedFromChanges(t *testing.T) {
	svc, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	testcheck.NoErr(t, svc.Pushed(c.id, t.TempDir(), "elsewhere"))
	testcheck.NoErr(t, svc.Pushed(c.id, c.record.Folder+"/", "sub"))
	s, err := svc.Session(c.id)
	testcheck.NoErr(t, err)
	if got := fmt.Sprint(branches(s.Pushed)); got != "[sub]" {
		t.Fatalf("pushed: %s", got)
	}
	testcheck.NoErr(t, svc.FoundPull(c.id, "sub", new(pullLink(7, "sub")), time.Now().Add(time.Hour)))
	if s, _ = svc.Session(c.id); fmt.Sprint(numbers(s.AllPulls())) != "[7]" {
		t.Fatalf("its pull request: %v", numbers(s.AllPulls()))
	}
	if err := svc.Pushed("no such chat", c.record.Folder, "sub"); err == nil {
		t.Error("a chat that isn't")
	}
}

// A chat working in a second checkout can link the tool's result even
// while its own folder is on main. Neither a source search nor another
// chat started in that folder gets to claim the example it printed.
func TestPullFromMultilineCommand(t *testing.T) {
	svc, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	c.mu.Lock()
	c.gitHubHost = func(h string) bool { return h == "github.com" }
	c.worktrees = &branchWorktrees{branch: "main"}
	c.mu.Unlock()
	run := func(id, script, output string) {
		input, err := json.Marshal(map[string]string{"command": script})
		testcheck.NoErr(t, err)
		c.mu.Lock()
		defer c.mu.Unlock()
		c.applyLocked(model.CallChanged{Item: model.Item{
			ID: id, Kind: model.ToolCall, ToolKind: "execute", Tool: "bash",
			Title: "cd ../orchard …", Input: string(input), Status: "completed", Text: output,
		}})
	}
	run("lookup", "cd ../orchard\nrg 'gh pr create|create_pull_request' tests", "https://github.com/example/fixtures/pull/3")
	s, err := svc.Session(c.id)
	testcheck.NoErr(t, err)
	if len(s.AllPulls()) != 0 || len(s.Pushed) != 0 {
		t.Fatal("a source search claimed a push or a link")
	}
	run("open", `cd ../orchard
cat >body <<'END'
New fruit
END
gh pr create --body-file body && git status`,
		"https://github.com/example/orchard/pull/17\nOn branch pears")
	testcheck.NoErr(t, svc.FoundPull(c.id, "main", nil, time.Time{}))
	s, err = svc.Session(c.id)
	testcheck.NoErr(t, err)
	if got := s.AllPulls(); len(got) != 1 || got[0].Number != 17 || !got[0].Opened {
		t.Fatalf("linked: %+v", got)
	}
	other, err := svc.Start(t.Context(), "", s.Folder, false)
	testcheck.NoErr(t, err)
	p := s.AllPulls()[0]
	p.Branch = "pears"
	testcheck.NoErr(t, svc.FoundPull(other, p.Branch, &p, time.Now().Add(time.Minute)))
	fresh, err := svc.Session(other)
	testcheck.NoErr(t, err)
	if len(fresh.AllPulls()) != 0 {
		t.Fatal("another chat inherited the link")
	}
}
