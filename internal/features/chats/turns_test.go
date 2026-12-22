package chats

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A message the agent answered without words can't be kept by a fork at
// the agent's last words: the message after it can't be rewound to.
func TestRewindNeverDropsAnEarlierMessage(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.updates = []acp.SessionUpdate{chunk("m1", "ok")}
	turn(t, svc, c, "one")
	agent.updates = []acp.SessionUpdate{{SessionUpdate: "tool_call", ToolCall: &acp.ToolCall{ToolCallID: "t1", Title: "ls", Status: "failed"}}}
	turn(t, svc, c, "two")
	agent.updates = nil
	turn(t, svc, c, "three")
	three := c.items[len(c.items)-1]
	if three.ForkAt != "" || three.Rewindable {
		t.Errorf("three: %+v", three)
	}
	if _, err := svc.Rewind(context.Background(), c.id, three.ID); err == nil {
		t.Error("rewound past two")
	}
}

// A message the agent didn't take back goes back to the queue, and out of
// the transcript, wherever it is there, with no notice: it isn't lost.
func TestAFailedSteerTakesTheMessageOut(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.steerable, c.steer = true, true
	agent.gate, agent.steerGate = make(chan struct{}), make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendQueue))
	ranTool(c, "t1")
	eventually(t, c, func() bool { return len(c.queue) == 0 })
	send(c, chunk("m1", "more")) // after the steered item
	agent.mu.Lock()
	agent.steerErr = errors.New("Session not found")
	agent.mu.Unlock()
	close(agent.steerGate)
	eventually(t, c, func() bool { return len(c.queue) == 1 })
	if got := texts(c); slices.Contains(got, "user:two") {
		t.Errorf("transcript %q", got)
	}
	if got := texts(c); slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "notice:") }) {
		t.Errorf("a notice of a failed steer: %q", got)
	}
	agent.release()
}

// A steer that fails isn't tried again at each tool end of that turn: the
// message waits, as a queued one does, and goes as the next prompt, with no
// notice (one there would fail as a turn, saying why).
func TestAFailedSteerWaitsForTheNextTurn(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.steerable, c.steer = true, true
	agent.gate = make(chan struct{})
	agent.steerErr = errors.New("Session not found")
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendQueue))
	notices := func() int {
		n := 0
		for _, s := range texts(c) {
			if strings.HasPrefix(s, "notice:") {
				n++
			}
		}
		return n
	}
	for _, id := range []string{"t1", "t2", "t3"} {
		ranTool(c, id)
		eventually(t, c, func() bool { return !c.steering && len(c.queue) == 1 })
	}
	if n := notices(); n != 0 {
		t.Errorf("%d notices of a failed steer, want none", n)
	}
	agent.release()
	eventually(t, c, func() bool { return len(c.queue) == 0 })
	agent.release() // "two"'s turn
	idle(t, c)
	agent.mu.Lock()
	defer agent.mu.Unlock()
	if !slices.Equal(agent.prompts, []string{"one", "two"}) {
		t.Errorf("prompts %q", agent.prompts)
	}
}

// A message sent while a queued one is out for steering, as the turn ends,
// goes after it, not ahead: the agent gets them in the order sent, also
// when the steer failed (they go as the next prompts).
func TestAPromptWaitsForTheMessageOutForSteering(t *testing.T) {
	for name, steerErr := range map[string]error{"refused": nil, "failed": errors.New("Session not found")} {
		t.Run(name, func(t *testing.T) {
			svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
			agent.steerable, c.steer = true, true
			agent.gate, agent.steerGate = make(chan struct{}), make(chan struct{})
			agent.refuseSteer, agent.steerErr = true, steerErr // the turn ended as it came, or it failed
			prompts := func(want ...string) func() bool {
				return func() bool {
					agent.mu.Lock()
					defer agent.mu.Unlock()
					return slices.Equal(agent.prompts, want)
				}
			}
			testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
			testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendQueue))
			ranTool(c, "t1") // "two" goes out for steering, and waits there
			eventually(t, c, func() bool { return c.steering && len(c.queue) == 0 })
			agent.release()
			eventually(t, c, func() bool { return !c.busyLocked() })
			testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "three"}, SendIdle))
			close(agent.steerGate)
			testcheck.Wait(t, "two as the next prompt", prompts("one", "two"))
			agent.release()
			testcheck.Wait(t, "three after it", prompts("one", "two", "three"))
			agent.release()
			idle(t, c)
		})
	}
}

// A message sent while a steer is out, after the turn failed (its queue
// held), goes as the next prompt, ahead of the held queue, as in any held
// chat; the message out for steering goes back to the queue's front.
func TestAPromptAfterAFailedTurnGoesAheadOfTheSteer(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.steerable, c.steer = true, true
	agent.gate, agent.steerGate = make(chan struct{}), make(chan struct{})
	agent.refuseSteer = true // the turn ended as it came
	prompts := func(want ...string) func() bool {
		return func() bool {
			agent.mu.Lock()
			defer agent.mu.Unlock()
			return slices.Equal(agent.prompts, want)
		}
	}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendQueue))
	ranTool(c, "t1") // "two" goes out for steering, and waits there
	eventually(t, c, func() bool { return c.steering && len(c.queue) == 0 })
	agent.mu.Lock()
	agent.turnErr = errors.New("overloaded")
	agent.mu.Unlock()
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() && c.held })
	agent.mu.Lock()
	agent.turnErr = nil
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "three"}, SendIdle))
	close(agent.steerGate)
	testcheck.Wait(t, "three as the next prompt", prompts("one", "three"))
	agent.release()
	testcheck.Wait(t, "two after it", prompts("one", "three", "two"))
	agent.release()
	idle(t, c)
}

// A permission prompt in a turn the agent started itself: Stop cancels it,
// and nothing rewinds past it meanwhile.
func TestAPromptInTheAgentsOwnTurn(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	turn(t, svc, c, "one")
	answer := make(chan *acp.RequestPermissionResponse)
	go func() {
		resp, _ := c.RequestPermission(context.Background(), &acp.RequestPermissionRequest{SessionID: "s1",
			ToolCall: acp.ToolCallUpdate{ToolCallID: "t9", Title: "rm -rf build"}, Options: []acp.PermissionOption{{OptionID: "yes", Name: "Yes", Kind: "allow_once"}}})
		answer <- resp
	}()
	eventually(t, c, func() bool { return len(c.waiting) == 1 })
	first := c.items[0].ID
	if _, err := svc.Rewind(context.Background(), c.id, first); err == nil {
		t.Error("rewound under a pending prompt")
	}
	if _, err := svc.Stop(context.Background(), c.id, false); err != nil {
		t.Fatal(err)
	}
	if resp := <-answer; !resp.Outcome.Cancelled || svc.Status(model.ChatRecord{ID: c.id}).Waiting {
		t.Errorf("after Stop: %+v, waiting %v", resp.Outcome, svc.Status(model.ChatRecord{ID: c.id}).Waiting)
	}
	if got := agent.wired(); got[len(got)-1] != "cancel" {
		t.Errorf("the agent got %q", got)
	}
	// Item ids are never reused, cut or not.
	c.mu.Lock()
	c.items = c.items[:1]
	id := c.addLocked(model.Item{Kind: model.Notice})
	c.mu.Unlock()
	if id == "item-2" {
		t.Errorf("a reused id %s", id)
	}
}

// askedCard is the card a permission request for call shows in c, the
// request then withdrawn.
func askedCard(t *testing.T, c *chat, call acp.ToolCallUpdate) model.Item {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		_, _ = c.RequestPermission(ctx, &acp.RequestPermissionRequest{SessionID: "s1", ToolCall: call,
			Options: []acp.PermissionOption{{OptionID: "yes", Name: "Yes", Kind: "allow_once"}}})
	}()
	eventually(t, c, func() bool { return len(c.waiting) == 1 })
	c.mu.Lock()
	it := c.items[len(c.items)-1]
	c.mu.Unlock()
	cancel()
	eventually(t, c, func() bool { return len(c.waiting) == 0 })
	return it
}

// A show call's card keeps its input, the file being allowed: Claude's in
// the request, Codex's only on the call it refers to. Another's doesn't,
// which would keep a command's or a file's text twice.
func TestAShowPromptSaysWhichFile(t *testing.T) {
	_, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	c.mu.Lock()
	c.addLocked(model.Item{ID: "codex", Kind: model.ToolCall, Title: "mcp.nushi.show", MCPServer: "nushi", MCPTool: "show", Input: `{"arguments":{"path":"b.md"}}`})
	c.mu.Unlock()
	if it := askedCard(t, c, acp.ToolCallUpdate{ToolCallID: "claude", Title: "mcp__nushi__show", RawInput: json.RawMessage(`{"path":"a.md"}`)}); !strings.Contains(it.Input, "a.md") {
		t.Errorf("Claude's card: %+v", it)
	}
	if it := askedCard(t, c, acp.ToolCallUpdate{ToolCallID: "codex"}); it.Title != "mcp.nushi.show" || !strings.Contains(it.Input, "b.md") {
		t.Errorf("Codex's card: %+v", it)
	}
	if it := askedCard(t, c, acp.ToolCallUpdate{ToolCallID: "other", Title: "Bash", RawInput: json.RawMessage(`{"command":"ls"}`)}); it.Input != "" {
		t.Errorf("another card: %+v", it)
	}
}

// An ask for a call the chat never saw (a Codex subagent's) says the
// command or the files it asks about, whichever agent sent it; one whose
// call shows, or whose title says it already, keeps its title.
func TestAnAskForAnUnseenCallSaysWhat(t *testing.T) {
	_, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	c.mu.Lock()
	c.addLocked(model.Item{ID: "seen", Kind: model.ToolCall, Title: "rm -rf crumbs"})
	folder := c.record.Folder
	c.mu.Unlock()
	command := func(cmd string) json.RawMessage {
		b, err := json.Marshal(map[string]string{"command": cmd, "cwd": folder})
		testcheck.NoErr(t, err)
		return b
	}
	at := func(names ...string) (out []acp.ToolCallLocation) {
		for _, n := range names {
			out = append(out, acp.ToolCallLocation{Path: filepath.Join(folder, n)})
		}
		return out
	}
	long := strings.Repeat("oven ", 20<<10)
	for name, tc := range map[string]struct {
		call acp.ToolCallUpdate
		want string
	}{
		"a command":         {acp.ToolCallUpdate{Title: "Run command", Kind: "execute", RawInput: command("rm -rf build")}, "Run command: rm -rf build"},
		"a short one":       {acp.ToolCallUpdate{Title: "List files", Kind: "execute", RawInput: command("ls"), Locations: at("beds")}, "List files: ls"},
		"files":             {acp.ToolCallUpdate{Title: "Edit files", Kind: "edit", Locations: at("beds/tulips.txt", "oven.txt")}, "Edit files: beds/tulips.txt, oven.txt"},
		"not in a word":     {acp.ToolCallUpdate{Title: "Show all tools", Kind: "execute", RawInput: command("ls\n")}, "Show all tools: ls"},
		"no title":          {acp.ToolCallUpdate{Kind: "execute", RawInput: command("make bread")}, "make bread"},
		"nothing more":      {acp.ToolCallUpdate{Title: "Run command", RawInput: json.RawMessage(`{"command":["ls"]}`)}, "Run command"},
		"the title says it": {acp.ToolCallUpdate{Title: "`make bread`", RawInput: command("make bread")}, "`make bread`"},
		"another says it":   {acp.ToolCallUpdate{Title: "Safe, unlike rm -rf build", RawInput: command("rm -rf build")}, "Safe, unlike rm -rf build: rm -rf build"},
		"quoted in it":      {acp.ToolCallUpdate{Title: "Run `make bread`", RawInput: command("make bread")}, "Run `make bread`"},
		"a key in capitals": {acp.ToolCallUpdate{Title: "Run command", RawInput: json.RawMessage(`{"command":"rm -rf build","Command":"ls"}`)}, "Run command: rm -rf build"},
		"a file it names":   {acp.ToolCallUpdate{Title: "Edit beds/tulips.txt", Locations: at("beds/tulips.txt")}, "Edit beds/tulips.txt"},
		"in a sentence":     {acp.ToolCallUpdate{Title: "$ make bread", RawInput: command("make bread\n")}, "$ make bread"},
		"its diff shows it": {acp.ToolCallUpdate{Title: "Edit files", Locations: at("oven.txt"),
			Content: []acp.ToolCallContent{{Diff: &acp.Diff{Path: filepath.Join(folder, "oven.txt"), NewText: "hot"}}}}, "Edit files"},
		"a secret":      {acp.ToolCallUpdate{Title: "Run command", RawInput: command("OVEN_TOKEN=rye-and-spelt bake")}, "Run command: OVEN_TOKEN=•••• bake"},
		"cut, and said": {acp.ToolCallUpdate{Title: "Run command", RawInput: command(long)}, "Run command: " + long[:shellCap] + "\n…"},
		"a seen call":   {acp.ToolCallUpdate{ToolCallID: "seen", Title: "Run command", RawInput: command("rm -rf crumbs")}, "Run command"},
	} {
		if tc.call.ToolCallID == "" {
			tc.call.ToolCallID = "unseen"
		}
		if got := askedCard(t, c, tc.call).Title; got != tc.want {
			t.Errorf("%s: titled %.200q (%d bytes), want %.200q (%d bytes)", name, got, len(got), tc.want, len(tc.want))
		}
	}
}

// SendNow stops the turn that runs when it comes, and only that one: a
// turn ending on its own meanwhile doesn't start the queue first.
func TestSendNowStopsOnlyTheTurnItCameFor(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.gate, agent.ignoreCancel = make(chan struct{}), true
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "held"}, SendQueue))
	now := make(chan error)
	go func() { now <- svc.Prompt(t.Context(), c.id, model.Message{Text: "now"}, SendNow) }()
	eventually(t, c, func() bool { return slices.Contains(agent.wired(), "cancel") })
	agent.release() // the turn ends on its own (end_turn), crossing the cancel
	if err := <-now; err != nil {
		t.Fatal(err)
	}
	eventually(t, c, func() bool { return len(agent.wired()) == 3 })
	if got := agent.wired(); !slices.Equal(got, []string{"prompt one", "cancel", "prompt now"}) {
		t.Errorf("the agent got %q", got)
	}
	agent.release()
	eventually(t, c, func() bool { got, _ := agent.texts(); return slices.Equal(got, []string{"one", "now", "held"}) })
	agent.release()
}

// A queued message of a side chat can be taken back, and a taken-back
// message keeps the files it mentioned.
func TestTakingBackKeepsWhatAMessageHad(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	side, _ := svc.Fork(context.Background(), c.id)
	agent.gate = make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), side, model.Message{Text: "one"}, SendIdle))
	testcheck.NoErr(t, svc.Prompt(t.Context(), side, model.Message{Text: "two"}, SendQueue))
	q := svc.opened(side)
	q.mu.Lock()
	id := q.queue[0].ID
	q.mu.Unlock()
	if m, err := svc.Unqueue(side, id); err != nil || m.Text != "two" {
		t.Errorf("Unqueue of a side chat's = %+v, %v", m, err)
	}
	agent.release()
	idle(t, q)

	agent.gate = make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "look at @a.go", Files: []string{"a.go"}}, SendIdle))
	m, err := svc.Stop(context.Background(), c.id, true)
	if err != nil || m == nil || !slices.Equal(m.Files, []string{"a.go"}) {
		t.Errorf("taken back: %+v, %v", m, err)
	}
}

// A number that isn't one is refused before the card says answered.
func TestAnAnswerOfTheWrongType(t *testing.T) {
	svc, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	c.mu.Lock()
	q := c.addLocked(model.Item{Kind: model.Question, Fields: []model.Field{{ID: "n", Title: "N", Type: model.Number}, {ID: "b", Title: "B", Type: model.Boolean}}})
	c.questions[q] = make(chan []model.Field, 1)
	c.mu.Unlock()
	for _, v := range []map[string][]string{{"n": {"abc"}}, {"b": {"maybe"}}} {
		if err := svc.AnswerQuestion(c.id, q, v); err == nil {
			t.Errorf("%v was taken", v)
		}
	}
	if err := svc.AnswerQuestion(c.id, q, map[string][]string{"n": {"4.5"}, "b": {"true"}}); err != nil {
		t.Error(err)
	}
}

// Reload while the agent asks on its own: the prompt is cancelled, and
// what the old agent sends as it goes doesn't land in the new transcript.
func TestReloadLeavesNothingOfTheOldAgent(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.updates = []acp.SessionUpdate{chunk("m1", "hi")}
	turn(t, svc, c, "one")
	agent.updates = nil
	answer := make(chan *acp.RequestPermissionResponse)
	go func() {
		resp, _ := c.RequestPermission(context.Background(), &acp.RequestPermissionRequest{SessionID: "s1",
			ToolCall: acp.ToolCallUpdate{ToolCallID: "t9", Title: "rm -rf build"}, Options: []acp.PermissionOption{{OptionID: "yes", Name: "Yes", Kind: "allow_once"}}})
		answer <- resp
	}()
	eventually(t, c, func() bool { return len(c.waiting) == 1 })
	last := chunk("late", "last words")
	agent.lastWords = &last
	c.mu.Lock()
	c.mcpChanged = true
	c.mu.Unlock()
	if err := svc.Reload(c.id); err != nil {
		t.Fatal(err)
	}
	if resp := <-answer; !resp.Outcome.Cancelled {
		t.Errorf("the prompt got %+v", resp.Outcome)
	}
	idle(t, c)
	if got := texts(c); slices.Contains(got, "agent:last words") || svc.Status(model.ChatRecord{ID: c.id}).Waiting || svc.Status(model.ChatRecord{ID: c.id}).MCPChanged {
		t.Errorf("after Reload: %q, %+v", got, svc.Status(model.ChatRecord{ID: c.id}))
	}
}

// A chat reopened on a new agent has the MCP servers as they are now.
func TestANewAgentClearsTheMCPChange(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	turn(t, svc, c, "one")
	c.mu.Lock()
	c.mcpChanged = true // as MCPChanged leaves a chat of an agent with MCP servers
	c.mu.Unlock()
	if !svc.Status(model.ChatRecord{ID: c.id}).MCPChanged {
		t.Fatal("no banner to clear")
	}
	agent.quit()
	eventually(t, c, func() bool { return c.agent == nil })
	turn(t, svc, c, "two")
	if svc.Status(model.ChatRecord{ID: c.id}).MCPChanged {
		t.Error("the banner outlived the agent it was about")
	}
}

// A permission's diff paths are read under the chat's lock (go test -race).
func TestAPermissionWhileTheSessionChanges(t *testing.T) {
	svc, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	done := make(chan struct{})
	go func() { // Stop cancels the request: only the race matters
		_, _ = c.RequestPermission(context.Background(), &acp.RequestPermissionRequest{SessionID: "s1", ToolCall: acp.ToolCallUpdate{ToolCallID: "t1",
			Content: []acp.ToolCallContent{{Type: "diff", Diff: &acp.Diff{Path: "/w/a.go", NewText: "x"}}}}})
		close(done)
	}()
	for i := range 200 {
		testcheck.NoErr(t, svc.Rename(c.id, strconv.Itoa(i)))
	}
	eventually(t, c, func() bool { return len(c.waiting) == 1 })
	if _, err := svc.Stop(context.Background(), c.id, false); err != nil {
		t.Fatal(err)
	}
	<-done
}

// The agent working on its own (after a background task, or on a goal
// Codex was given: the notice doesn't say which) starts with a notice, once
// per such turn; a late update to a call it made before
// doesn't count. Its turn ends with the usage_update that has a cost (its
// result's); the ones Claude sends after each model call in it don't, so
// the chat stays working between its steps.
func TestTheAgentsOwnTurnIsMarked(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.updates = []acp.SessionUpdate{
		{SessionUpdate: "tool_call", ToolCall: &acp.ToolCall{ToolCallID: "t1", Title: "make build", Status: "in_progress"}},
		chunk("m1", "Building in the background."),
	}
	turn(t, svc, c, "build it")
	send(c, acp.SessionUpdate{SessionUpdate: "tool_call_update", ToolCallUpdate: &acp.ToolCallUpdate{ToolCallID: "t1", Status: "completed"}})
	send(c, chunk("m2", "The build "))
	send(c, chunk("m2", "passed."))
	send(c, acp.SessionUpdate{SessionUpdate: "usage_update", UsageUpdate: &acp.UsageUpdate{Used: 1, Size: 2}}) // a model call's
	c.mu.Lock()
	own := c.ownTurn
	c.mu.Unlock()
	if !own {
		t.Error("a model call's usage ended the agent's own turn")
	}
	send(c, chunk("m2b", " Now the tests."))
	send(c, acp.SessionUpdate{SessionUpdate: "usage_update", UsageUpdate: &acp.UsageUpdate{Used: 1, Size: 2, Cost: &acp.Cost{Amount: 0.1, Currency: "USD"}}})
	c.mu.Lock()
	own = c.ownTurn
	c.mu.Unlock()
	if own {
		t.Error("its result's usage didn't end it")
	}
	send(c, chunk("m3", "And the tests."))
	want := []string{"user:build it", ":", "agent:Building in the background.",
		"notice:On its own", "agent:The build passed.", "agent: Now the tests.",
		"notice:On its own", "agent:And the tests."}
	if got := texts(c); !slices.Equal(got, want) {
		t.Errorf("the transcript: %q", got)
	}
}
