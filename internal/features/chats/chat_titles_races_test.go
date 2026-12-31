package chats

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// testLog keeps what is logged.
type testLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *testLog) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(b)
}

func (l *testLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// logged keeps what the test logs.
func logged(t *testing.T) *testLog {
	t.Helper()
	l, was := &testLog{}, slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(l, nil)))
	t.Cleanup(func() { slog.SetDefault(was) })
	return l
}

// agentTitles has c's agent give its session title.
func agentTitles(c *chat, title string) {
	send(c, acp.SessionUpdate{SessionUpdate: "session_info_update",
		SessionInfoUpdate: &acp.SessionInfoUpdate{Title: acp.Nullable[string]{Value: new(title), Present: true}}})
}

// The turn doesn't wait for the title, which shows once it comes.
func TestATurnDoesNotWaitForItsTitle(t *testing.T) {
	maker := newCompleter("Bread")
	maker.gate = make(chan struct{})
	svc, _, c := titledChat(t, maker)
	turn(t, svc, c, "Bake bread")
	<-maker.asked
	if r := recordOf(c); r.DisplayTitle() != "Bake bread" {
		t.Errorf("meanwhile it shows %q", r.DisplayTitle())
	}
	close(maker.gate)
	if r := titleSettled(svc, c); r.DisplayTitle() != "Bread" {
		t.Errorf("then %q", r.DisplayTitle())
	}
}

// What the user or the agent did while a title was made calls it off, for
// good: it doesn't show once it comes, even if what was done is undone.
func TestATitleComesTooLate(t *testing.T) {
	for name, tc := range map[string]struct {
		do   func(*Service, *chat) error
		show string
	}{
		"renamed, then cleared": {func(s *Service, c *chat) error {
			return errors.Join(s.Rename(c.id, "Loaves"), s.Rename(c.id, ""))
		}, "Bake bread"},
		"archived, then back": {func(s *Service, c *chat) error {
			return errors.Join(s.Archive(c.id, true), s.Archive(c.id, false))
		}, "Bake bread"},
		"rewound": {func(s *Service, c *chat) error {
			_, err := s.Rewind(context.Background(), c.id, c.items[0].ID)
			return err
		}, ""},
		"the setting changed":             {func(s *Service, _ *chat) error { s.DropTitles(); return nil }, "Bake bread"},
		"the agent's own title":           {func(_ *Service, c *chat) error { agentTitles(c, "Loaves"); return nil }, "Loaves"},
		"a name from the opening's words": {func(_ *Service, c *chat) error { agentTitles(c, "Bake"); return nil }, "Bake"},
	} {
		t.Run(name, func(t *testing.T) {
			maker := newCompleter("Bread")
			maker.gate = make(chan struct{})
			svc, _, c := titledChat(t, maker)
			turn(t, svc, c, "Bake bread")
			<-maker.asked
			testcheck.NoErr(t, tc.do(svc, c))
			c.mu.Lock()
			naming := c.naming
			c.mu.Unlock()
			close(maker.gate)
			if r := titleSettled(svc, c); naming != nil || r.GeneratedTitle != "" || r.DisplayTitle() != tc.show {
				t.Errorf("it shows %q, generated %q", r.DisplayTitle(), r.GeneratedTitle)
			}
		})
	}
}

// A chat deleted while its title is made isn't saved again by it.
func TestADeletedChatTakesNoTitle(t *testing.T) {
	maker := newCompleter("Bread")
	maker.gate = make(chan struct{})
	sessions := &liveSessions{}
	svc, _ := titledService(t, maker, testHarness{Name: "claude"}, Options{Sessions: sessions})
	c := startChat(t, svc, t.TempDir())
	turn(t, svc, c, "Bake bread")
	<-maker.asked
	testcheck.NoErr(t, svc.Delete(t.Context(), c.id, nil))
	close(maker.gate)
	titleSettled(svc, c)
	if left, _ := sessions.Sessions(); len(left) != 0 {
		t.Errorf("stored again: %+v", left)
	}
}

// Back to no messages, a chat's next opening is titled anew.
func TestARewoundChatIsTitledAgain(t *testing.T) {
	maker := newCompleter("Bread")
	svc, _, c := titledChat(t, maker)
	turn(t, svc, c, "Bake bread")
	if r := titleSettled(svc, c); r.GeneratedTitle != "Bread" {
		t.Fatalf("generated %q", r.GeneratedTitle)
	}
	_, err := svc.Rewind(t.Context(), c.id, c.items[0].ID)
	testcheck.NoErr(t, err)
	if r := recordOf(c); r.DisplayTitle() != "" {
		t.Errorf("empty, it shows %q", r.DisplayTitle())
	}
	maker.title = "Cake"
	turn(t, svc, c, "Bake cake")
	if r := titleSettled(svc, c); r.DisplayTitle() != "Cake" || len(maker.asked) != 2 {
		t.Errorf("it shows %q after %d requests", r.DisplayTitle(), len(maker.asked))
	}
}

// An agent that titles its session by the opening message (Codex) leaves a
// generated title, and so does the title said again; a name of the
// session's own takes its place.
func TestAnAgentsTitleBesideAGeneratedOne(t *testing.T) {
	const opening = "Bake  bread\nwith seeds and a good crust"
	for _, tc := range []struct{ title, show string }{
		{"Bake bread", "Bread"},
		{"Bake bread with seeds and a good crust", "Bread"},
		{"Bake bread with seeds and…", "Bread"},
		{"Bake", "Bake"},
		{"Bake bread with seeds", "Bake bread with seeds"},
		{"Bake bread for Sunday", "Bake bread for Sunday"},
		{"Loaves…", "Loaves…"},
	} {
		svc, _, c := titledChat(t, newCompleter("Bread"))
		turn(t, svc, c, opening)
		titleSettled(svc, c)
		agentTitles(c, tc.title)
		agentTitles(c, tc.title)
		if r := recordOf(c); r.DisplayTitle() != tc.show || r.Title != tc.title {
			t.Errorf("titled %q, it shows %q, want %q", tc.title, r.DisplayTitle(), tc.show)
		}
	}
}

// Close ends a request for a title without a word in the chat.
func TestCloseEndsATitle(t *testing.T) {
	asked := make(chan struct{})
	maker := completerFunc(func(ctx context.Context) (string, error) {
		close(asked)
		<-ctx.Done()
		return "Bread", nil // answered all the same
	})
	svc, _, c := titledChat(t, maker)
	turn(t, svc, c, "Bake bread")
	<-asked
	svc.Close()
	if r := recordOf(c); r.GeneratedTitle != "" {
		t.Errorf("generated %q", r.GeneratedTitle)
	}
}

type completerFunc func(context.Context) (string, error)

func (f completerFunc) Complete(ctx context.Context, _, _, _ string) (string, error) { return f(ctx) }

// A few titles are made at once; the next chat's waits its turn.
func TestFewTitlesAtOnce(t *testing.T) {
	maker := newCompleter("Bread")
	maker.gate = make(chan struct{})
	svc, _ := titledService(t, maker, testHarness{Name: "claude"}, Options{})
	var cs []*chat
	for range chatTitlesAtOnce + 1 {
		c := startChat(t, svc, t.TempDir())
		turn(t, svc, c, "Bake bread")
		cs = append(cs, c)
	}
	for range chatTitlesAtOnce {
		<-maker.asked
	}
	if len(maker.asked) != 0 {
		t.Error("too many at once")
	}
	close(maker.gate)
	for _, c := range cs {
		if r := titleSettled(svc, c); r.GeneratedTitle != "Bread" {
			t.Errorf("generated %q", r.GeneratedTitle)
		}
	}
}

// After a restart a chat keeps its generated title, and one that had none
// yet isn't sent again.
func TestTitlesAfterARestart(t *testing.T) {
	sessions := &liveSessions{}
	maker := newCompleter("Bread")
	svc, _ := titledService(t, maker, testHarness{Name: "claude"}, Options{Sessions: sessions})
	made := startChat(t, svc, t.TempDir())
	turn(t, svc, made, "Bake bread")
	titleSettled(svc, made)
	<-maker.asked
	svc.UseTitles(Titles{})
	none := startChat(t, svc, t.TempDir())
	turn(t, svc, none, "Bake cake")
	svc.Close()

	again, _ := titledService(t, maker, testHarness{Name: "claude"}, Options{Sessions: sessions})
	records := map[string]model.ChatRecord{}
	list, err := again.sessions.Sessions()
	testcheck.NoErr(t, err)
	for _, r := range list {
		records[r.ID] = r
	}
	if got := records[made.id]; got.DisplayTitle() != "Bread" || got.Title != "Bake bread" {
		t.Errorf("it shows %q", got.DisplayTitle())
	}
	c, err := again.lookup(none.id)
	testcheck.NoErr(t, err)
	turn(t, again, c, "And icing")
	if r := titleSettled(again, c); len(maker.asked) != 0 || r.DisplayTitle() != "Bake cake" {
		t.Errorf("%d asked, it shows %q", len(maker.asked), r.DisplayTitle())
	}
}

// A fork, and a side chat kept in Archived, show the title the chat showed,
// marked as theirs, and ask for none.
func TestForksOfAChatWithAGeneratedTitle(t *testing.T) {
	maker := newCompleter("Bread")
	svc, agent, c := titledChat(t, maker)
	agent.updates = []acp.SessionUpdate{chunk("m1", "ok")}
	turn(t, svc, c, "Bake bread")
	titleSettled(svc, c)
	<-maker.asked
	id, err := svc.ForkAsChat(t.Context(), c.id, "")
	testcheck.NoErr(t, err)
	fork := svc.opened(id)
	turn(t, svc, fork, "And seeds")
	if r := titleSettled(svc, fork); r.DisplayTitle() != "Bread (fork)" || r.WrittenTitle() != "Bake bread (fork)" {
		t.Errorf("the fork shows %q, written %q", r.DisplayTitle(), r.WrittenTitle())
	}
	side, err := svc.Fork(t.Context(), c.id)
	testcheck.NoErr(t, err)
	turn(t, svc, svc.opened(side), "Which flour?")
	kept, err := svc.ArchiveSide(t.Context(), side)
	testcheck.NoErr(t, err)
	k, err := svc.stored(kept)
	testcheck.NoErr(t, err)
	if r := recordOf(k); r.DisplayTitle() != "Side chat of Bread" || r.WrittenTitle() != "Side chat of Bake bread" {
		t.Errorf("the side chat shows %q, written %q", r.DisplayTitle(), r.WrittenTitle())
	}
	if len(maker.asked) != 0 {
		t.Error("asked again")
	}
}
