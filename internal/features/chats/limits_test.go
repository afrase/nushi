package chats

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// limitsAsked is a harness whose agents say their account's limits: the
// process of session sid answers what ask says for it, and one started
// alone what alone says.
type limitsAsked struct {
	model.HarnessInfo
	ask   func(sid string) (model.LimitsReport, error)
	alone func(run model.AgentRun) (model.LimitsReport, error)
}

func (h limitsAsked) AccountLimits(_ context.Context, _ func(ctx context.Context, method string, params, result any) error, sid string) (model.LimitsReport, error) {
	return h.ask(sid)
}

func (h limitsAsked) LimitsAlone(_ context.Context, run model.AgentRun) (model.LimitsReport, error) {
	return h.alone(run)
}

// bakers are chats whose agents started in this order, s1's first, an hour
// apart, and answer as says has it by session (nothing: with their limits).
type bakers struct {
	svc   *Service
	agent *fakeAgent
	chats []*chat
	says  map[string]func() (model.LimitsReport, error)
	asked []string
}

var firstBaker = time.Date(2027, 3, 8, 4, 0, 0, 0, time.UTC)

func newBakers(t *testing.T, n int, info model.HarnessInfo) *bakers {
	t.Helper()
	b := &bakers{agent: &fakeAgent{numberSessions: true}, says: map[string]func() (model.LimitsReport, error){}}
	info.Name = "codex"
	h := limitsAsked{HarnessInfo: info, ask: func(sid string) (model.LimitsReport, error) {
		b.asked = append(b.asked, sid)
		if say := b.says[sid]; say != nil {
			return say()
		}
		return model.LimitsReport{State: model.LimitsRead, Login: sid, Whole: true}, nil
	}}
	b.svc = newService(t, []Kind{{Harness: h, Launch: b.agent.launch}, {Harness: model.HarnessInfo{Name: "ante"}, Launch: b.agent.launch}}, Options{})
	t.Cleanup(b.svc.Close)
	for i := range n {
		c := startChat(t, b.svc, t.TempDir())
		c.mu.Lock()
		c.agentBegan = firstBaker.Add(time.Duration(i) * time.Hour)
		c.mu.Unlock()
		b.chats = append(b.chats, c)
	}
	return b
}

// ask asks for the limits, "nobody" when no chat is awake and "busy" when
// those that are can't be asked, and returns whose came and who was asked.
func (b *bakers) ask(t *testing.T) (login string, asked []string, err error) {
	t.Helper()
	b.asked = nil
	ask, awake := b.svc.LimitsFromChat("codex")
	switch {
	case ask == nil && awake:
		return "busy", nil, nil
	case ask == nil:
		return "nobody", nil, nil
	}
	r, err := ask(t.Context())
	return r.Login, b.asked, err
}

func refuses(state model.LimitsState) func() (model.LimitsReport, error) {
	return func() (model.LimitsReport, error) { return model.LimitsReport{State: state}, nil }
}

func failsWith(err error) func() (model.LimitsReport, error) {
	return func() (model.LimitsReport, error) { return model.LimitsReport{}, err }
}

// The chat whose agent started last is asked, and another only when that
// one has nothing to say or is gone, three at most.
func TestWhichChatIsAskedForLimits(t *testing.T) {
	down := errors.New("the mill is closed")
	for _, tc := range []struct {
		name  string
		says  map[string]func() (model.LimitsReport, error)
		login string
		asked []string
		err   error
		state model.LimitsState
	}{
		{"the last one", nil, "s4", []string{"s4"}, nil, model.LimitsRead},
		{"an API key in one project", map[string]func() (model.LimitsReport, error){"s4": refuses(model.LimitsNone)}, "s3", []string{"s4", "s3"}, nil, model.LimitsRead},
		{"one that just went to sleep", map[string]func() (model.LimitsReport, error){"s4": failsWith(acp.ErrClosed)}, "s3", []string{"s4", "s3"}, nil, model.LimitsRead},
		{"signed out since the others started", map[string]func() (model.LimitsReport, error){"s4": refuses(model.LimitsSignedOut)}, "", []string{"s4"}, nil, model.LimitsSignedOut},
		{"a service that is down", map[string]func() (model.LimitsReport, error){"s4": failsWith(down)}, "", []string{"s4"}, down, model.LimitsUnread},
		{"three that can't say", map[string]func() (model.LimitsReport, error){"s4": failsWith(acp.ErrClosed), "s3": refuses(model.LimitsNone), "s2": refuses(model.LimitsUnsupported)}, "", []string{"s4", "s3", "s2"}, nil, model.LimitsNone},
	} {
		b := newBakers(t, 4, model.HarnessInfo{})
		b.says = tc.says
		ask, _ := b.svc.LimitsFromChat("codex")
		r, err := ask(t.Context())
		if r.Login != tc.login || !slices.Equal(b.asked, tc.asked) || !errors.Is(err, tc.err) || r.State != tc.state {
			t.Errorf("%s: %+v, %v, asked %q", tc.name, r, err, b.asked)
		}
		if err == nil && r.State == model.LimitsRead && (r.Agent != "codex" || r.Since.Before(firstBaker)) {
			t.Errorf("%s: who says it: %+v", tc.name, r)
		}
	}
}

// Asking wakes no chat, holds none up and leaves nothing in one.
func TestAskingForLimitsLeavesChatsAlone(t *testing.T) {
	b := newBakers(t, 3, model.HarnessInfo{})
	testcheck.NoErr(t, b.svc.Sleep(b.chats[2].id))
	b.agent.mu.Lock()
	b.agent.gate = make(chan struct{})
	b.agent.mu.Unlock()
	testcheck.NoErr(t, b.svc.Prompt(t.Context(), b.chats[1].id, model.Message{Text: "bake"}, SendIdle))
	eventually(t, b.chats[1], func() bool { return !b.chats[1].started.IsZero() })
	b.chats[0].mu.Lock()
	seq, active := b.chats[0].seq, b.chats[0].active
	b.chats[0].mu.Unlock()
	if login, asked, err := b.ask(t); login != "s1" || err != nil {
		t.Errorf("one asleep and one at work: %q answered of %q, %v", login, asked, err)
	}
	b.chats[0].mu.Lock()
	if c := b.chats[0]; c.seq != seq || !c.active.Equal(active) || len(c.items) != 0 {
		t.Error("the ask left a trace")
	}
	b.chats[0].mu.Unlock()
	testcheck.NoErr(t, b.svc.Sleep(b.chats[0].id))
	if login, _, _ := b.ask(t); login != "busy" {
		t.Errorf("%q answered with one chat at work", login)
	}
	b.chats[1].mu.Lock()
	b.chats[1].kind.LimitsInTurn = true
	b.chats[1].mu.Unlock()
	if login, _, _ := b.ask(t); login != "s2" {
		t.Errorf("%q answered; the agent takes the ask beside its turn", login)
	}
	if b.agent.launches != 3 {
		t.Errorf("%d launches", b.agent.launches)
	}
	b.agent.release()
	idle(t, b.chats[1])
	testcheck.NoErr(t, b.svc.Sleep(b.chats[1].id))
	if login, _, _ := b.ask(t); login != "nobody" {
		t.Errorf("%q answered with every chat asleep", login)
	}
}

// A chat that starts to work after it was found isn't asked.
func TestAChatThatIsNoLongerFree(t *testing.T) {
	b := newBakers(t, 1, model.HarnessInfo{})
	ask, _ := b.svc.LimitsFromChat("codex")
	testcheck.NoErr(t, b.svc.Sleep(b.chats[0].id))
	if r, err := ask(t.Context()); !errors.Is(err, errNotFree) || len(b.asked) != 0 {
		t.Errorf("%+v, %v, asked %q", r, err, b.asked)
	}
}

// Only agents that are there and can say it are asked; an older adapter
// that doesn't know the question can't.
func TestAgentsThatSayLimits(t *testing.T) {
	missing := &fakeAgent{notReady: errors.New("no codex on PATH")}
	agent := &fakeAgent{}
	svc := newService(t, []Kind{
		{Harness: testHarness{Name: "claude"}, Launch: agent.launch},
		{Harness: limitsAsked{Name: "codex"}, Launch: missing.launch, Ready: missing.ready},
		{Harness: model.HarnessInfo{Name: "ante"}, Launch: agent.launch},
	}, Options{})
	t.Cleanup(svc.Close)
	if got := svc.LimitsAgents(); !slices.Equal(got, []string{"claude"}) {
		t.Errorf("agents %q", got)
	}
	startChat(t, svc, t.TempDir())
	ask, _ := svc.LimitsFromChat("claude")
	if r, err := ask(t.Context()); err != nil || r.State != model.LimitsUnsupported {
		t.Errorf("an older adapter: %+v, %v", r, err)
	}
}

// An agent that can speak without a chat runs as its chats do.
func TestLimitsAlone(t *testing.T) {
	none := func() (model.AgentRun, error) { return model.AgentRun{}, errors.New("no codex on PATH") }
	run := func() (model.AgentRun, error) { return model.AgentRun{CLI: "/bakery/codex"}, nil }
	alone := limitsAsked{Name: "codex"}
	alone.alone = func(r model.AgentRun) (model.LimitsReport, error) {
		return model.LimitsReport{State: model.LimitsRead, Login: r.CLI}, nil
	}
	svc := newService(t, []Kind{{Harness: alone, Run: run}, {Harness: testHarness{Name: "claude"}, Run: run}}, Options{})
	r, err := svc.LimitsAlone("codex")(t.Context())
	if err != nil || r.Login != "/bakery/codex" || r.Agent != "codex" || r.Since.IsZero() {
		t.Errorf("%+v, %v", r, err)
	}
	if svc.LimitsAlone("claude") != nil || svc.LimitsAlone("rye") != nil {
		t.Error("an agent without such a process has one")
	}
	svc = newService(t, []Kind{{Harness: alone, Run: none}}, Options{})
	if _, err := svc.LimitsAlone("codex")(t.Context()); err == nil {
		t.Error("ran without its CLI")
	}
}

// What an agent says of its limits by itself is told with when its process
// started, a side chat's too: that says whose login is the latest.
func TestToldLimitsSayWhoseTheyAre(t *testing.T) {
	svc, _, c, m := meteredChat(t, testHarness{Name: "claude"}, `{"sessionId":"s1"}`)
	c.mu.Lock()
	began := c.agentBegan
	c.mu.Unlock()
	side, err := svc.Fork(t.Context(), c.id)
	testcheck.NoErr(t, err)
	meta := map[string]any{"_claude/account": "b4ker", "_claude/rateLimit": map[string]any{"status": "allowed_warning", "rateLimitType": "five_hour", "unknown": true}}
	send(c, acp.SessionUpdate{SessionUpdate: "usage_update", UsageUpdate: &acp.UsageUpdate{Used: 1, Size: 2, Meta: meta}})
	testcheck.NoErr(t, c.SessionUpdate(t.Context(), &acp.SessionNotification{SessionID: acp.SessionID(side),
		Update: acp.SessionUpdate{SessionUpdate: "session_info_update", SessionInfoUpdate: &acp.SessionInfoUpdate{Meta: meta}}}))
	want := model.LimitsReport{Agent: "claude", State: model.LimitsRead, Login: "b4ker", Since: began,
		Limits: []model.Limit{{Kind: "five_hour", Window: 5 * time.Hour, Status: "allowed_warning"}}}
	m.mu.Lock()
	defer m.mu.Unlock()
	if began.IsZero() || len(m.limits) != 2 || !reflect.DeepEqual(m.limits[0], want) || !reflect.DeepEqual(m.limits[1], want) {
		t.Errorf("told %+v, want %+v twice", m.limits, want)
	}
}
