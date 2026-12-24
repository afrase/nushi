package ante

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/ante/antetest"
	"github.com/afrase/nushi/internal/model"
)

// messageOf is the id of the session's last message of the agent's whose
// text is text.
func (c *peer) messageOf(t *testing.T, sid acp.SessionID, text string) string {
	t.Helper()
	for _, m := range slices.Backward(c.Texts(sid)) {
		if id, said, _ := strings.Cut(strings.TrimPrefix(m, "agent:"), ":"); strings.HasPrefix(m, "agent:") && said == text {
			return id
		}
	}
	t.Fatalf("no message %q in %q", text, c.Texts(sid))
	return ""
}

// forkAfter forks sid at the agent's message id, next what the client says
// it shows after it, and gives the fork's messages, read by another bridge.
func (c *peer) forkAfter(t *testing.T, store *antetest.Store, sid acp.SessionID, id string, next model.ForkNext) ([]string, error) {
	t.Helper()
	meta := model.Merged(anteMeta(forkMeta{AfterMessage: id}), model.ForkNextMeta(next))
	f, err := c.ForkSession(t.Context(), &acp.ForkSessionRequest{SessionID: sid, Cwd: "/work", Meta: meta})
	if err != nil {
		return nil, err
	}
	var said []string
	for _, m := range loadedOn(t, store, f.SessionID).Texts(f.SessionID) {
		said = append(said, strings.SplitN(m, ":", 3)[2])
	}
	return said, nil
}

// loadedOn is a new bridge that has loaded sid, as after a daemon's
// restart.
func loadedOn(t *testing.T, store *antetest.Store, sid acp.SessionID) *peer {
	t.Helper()
	c := start(t, store)
	if _, err := c.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid, Cwd: "/work"}); err != nil {
		t.Fatal(err)
	}
	return c
}

// Ante's fork keeps whole turns, so a fork at a message with one of the
// user's steered in after it is refused, and makes no session: it would
// keep what the client shows as cut. In the session that heard it live,
// in one loaded again, and in one opened only to fork it, also when the
// client can't say what the message is (one it has from a replay alone).
// Any other message forks as before.
func TestAForkBeforeASteeredMessageIsRefused(t *testing.T) {
	store := &antetest.Store{Home: t.TempDir(), Waiting: make(chan string)}
	live := start(t, store)
	s, err := live.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	sid := s.SessionID
	live.Turn(t, sid, "hello")
	wait := live.Begin(t, store.Waiting, sid, "look, then wait")
	if ok, err := live.Steer(t.Context(), sid, acptest.Text("turn left")); !ok || err != nil {
		t.Fatalf("steer: %v %v", ok, err)
	}
	wait()
	live.Turn(t, sid, "bye")
	first := []string{"hello", "You said: hello"}
	second := append(slices.Clone(first), "look, then wait", "Looking.", "turn left", "Steered: turn left")
	third := append(slices.Clone(second), "bye", "You said: bye")
	for name, c := range map[string]*peer{"live": live, "loaded": loadedOn(t, store, sid), "opened to fork": start(t, store)} {
		sessions := func() int {
			dirs, _ := os.ReadDir(filepath.Join(store.Home, "sessions"))
			return len(dirs)
		}
		before := sessions()
		for _, next := range []model.ForkNext{model.NextSteered, model.NextUnknown} {
			_, err := c.forkAfter(t, store, sid, live.messageOf(t, sid, "Looking."), next)
			if err == nil || !strings.Contains(err.Error(), "Ante can only go back to the start of a turn") {
				t.Errorf("%s: a fork before the steered message, next %q: %v, want it refused", name, next, err)
			}
		}
		if n := sessions(); n != before {
			t.Errorf("%s: %d sessions after the refusal, want %d", name, n, before)
		}
		for text, want := range map[string][]string{"You said: hello": first, "Steered: turn left": second, "You said: bye": third} {
			for _, next := range []model.ForkNext{model.NextPrompt, model.NextUnknown} {
				got, err := c.forkAfter(t, store, sid, live.messageOf(t, sid, text), next)
				if err != nil || !slices.Equal(got, want) {
					t.Errorf("%s: a fork at %q, next %q, has %q, %v; want %q", name, text, next, got, err, want)
				}
			}
		}
	}
}

// A message steered in while the agent's text streams is in Ante's log
// before that text, and in the client's transcript on either side of it:
// after it when it was sent once the text had begun, before it when it was
// sent before and Ante took it later. Only the client's word tells these
// apart, live and in a session read back: the first refuses a fork at the
// text, the second doesn't. Without a word the log's order stands, which a
// replay gave the client.
func TestAForkAtTheTextAMessageWasSteeredInto(t *testing.T) {
	store := &antetest.Store{Home: t.TempDir(), Waiting: make(chan string)}
	live := start(t, store)
	s, err := live.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	sid := s.SessionID
	wait := live.Begin(t, store.Waiting, sid, "slowly, then wait")
	if ok, err := live.Steer(t.Context(), sid, acptest.Text("turn left")); !ok || err != nil {
		t.Fatalf("steer: %v %v", ok, err)
	}
	wait()
	at := live.messageOf(t, sid, "Slowly.")
	want := []string{"slowly, then wait", "turn left", "Slowly.", "Steered: turn left"}
	for name, c := range map[string]*peer{"live": live, "loaded": loadedOn(t, store, sid), "opened to fork": start(t, store)} {
		if got, err := c.forkAfter(t, store, sid, at, model.NextSteered); err == nil || !strings.Contains(err.Error(), "Ante can only go back to the start of a turn") {
			t.Errorf("%s: the fork before the steered message has %q, %v; want it refused", name, got, err)
		}
		for _, next := range []model.ForkNext{model.NextPrompt, model.NextUnknown} {
			if got, err := c.forkAfter(t, store, sid, at, next); err != nil || !slices.Equal(got, want) {
				t.Errorf("%s: the fork, next %q, has %q, %v; want %q", name, next, got, err, want)
			}
		}
	}
}

// The bridge's own notes aren't in Ante's history: a fork at one keeps the
// turn it came in or after, and no more; before the first turn, nothing.
// Live, in a session read back, and in a fork of it. With a message
// steered in after the note, in its turn, it is refused.
func TestAForkAtANoteOfTheBridges(t *testing.T) {
	store := &antetest.Store{Home: t.TempDir(), Waiting: make(chan string)}
	live := start(t, store)
	s, err := live.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	sid := s.SessionID
	img := base64.StdEncoding.EncodeToString(screenshot(t, 300, 200, 255))
	tooBig := func(text string) []acp.ContentBlock {
		return append(acptest.Text(text), acp.ContentBlock{Type: "image", Image: &acp.ImageContent{Data: img, MimeType: "image/png"}})
	}
	note := func() string { // the last one
		t.Helper()
		for _, m := range slices.Backward(live.Texts(sid)) {
			id, _, _ := strings.Cut(strings.TrimPrefix(m, "agent:"), ":")
			if _, ok := noteOp(id); ok {
				return id
			}
		}
		t.Fatalf("no note in %q", live.Texts(sid))
		return ""
	}
	live.Turn(t, sid, "/model")
	beforeAll := note()
	live.Turn(t, sid, "one")
	live.Turn(t, sid, "/model")
	afterOne := note()
	if _, err := live.Prompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: tooBig("two")}); err != nil {
		t.Fatal(err)
	}
	inTwo := note()
	wait := live.Begin(t, store.Waiting, sid, "three waits quietly, in steps")
	for _, steer := range [][]acp.ContentBlock{tooBig("see this"), acptest.Text("turn left")} {
		if ok, err := live.Steer(t.Context(), sid, steer); !ok || err != nil {
			t.Fatalf("steer: %v %v", ok, err)
		}
		<-store.Waiting
	}
	inThree := note()
	if err := live.Cancel(t.Context(), &acp.CancelNotification{SessionID: sid}); err != nil {
		t.Fatal(err)
	}
	wait()
	live.Turn(t, sid, "four")

	copied, err := live.ForkSession(t.Context(), &acp.ForkSessionRequest{SessionID: sid, Cwd: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		on   *peer
		sid  acp.SessionID
	}{{"live", live, sid}, {"loaded", loadedOn(t, store, sid), sid}, {"a fork", live, copied.SessionID}} {
		for _, at := range []struct {
			name, id string
			want     []string // the first word of each of the user's messages kept
		}{{"before the first turn", beforeAll, nil}, {"after one", afterOne, []string{"one"}}, {"in two", inTwo, []string{"one", "two"}}} {
			for _, next := range []model.ForkNext{model.NextPrompt, model.NextUnknown} {
				got, err := c.on.forkAfter(t, store, c.sid, at.id, next)
				var yours []string
				for i, m := range got {
					if i%2 == 0 { // each is answered
						yours = append(yours, strings.Fields(m)[0])
					}
				}
				if err != nil || !slices.Equal(yours, at.want) {
					t.Errorf("%s: a fork at the note %s, next %q, has %q, %v; want %q", c.name, at.name, next, got, err, at.want)
				}
			}
		}
		for _, next := range []model.ForkNext{model.NextSteered, model.NextUnknown} {
			if got, err := c.on.forkAfter(t, store, c.sid, inThree, next); err == nil || !strings.Contains(err.Error(), "Ante can only go back to the start of a turn") {
				t.Errorf("%s: a fork at the note before a steered message, next %q, has %q, %v; want it refused", c.name, next, got, err)
			}
		}
		if got, err := c.on.forkAfter(t, store, c.sid, "someone-elses", model.NextPrompt); err == nil {
			t.Errorf("%s: a fork at a message Ante doesn't have has %q, want it refused", c.name, got)
		}
	}
}

// Ops' ids rise in the order they are made, also within a millisecond and
// with the clock set back, which finds a note's place among the turns.
func TestOpIDsRise(t *testing.T) {
	last := opID()
	for i := range 2000 {
		if i == 1000 {
			ulidTime.Add(5000) // as a clock since set back leaves it
		}
		id := opID()
		if !isOpID(id) || id <= last {
			t.Fatalf("%s after %s", id, last)
		}
		last = id
	}
}

// A turn that failed, was stopped, or was cut short as its host died
// forks at its last message as one that ended, live and loaded again:
// nothing was steered into it. Of the one cut short Ante saves no end, so
// the next prompt comes while it still seems to run.
func TestAForkAfterATurnThatDidNotFinish(t *testing.T) {
	for name, text := range map[string]string{"failed": "look, then fail", "stopped": "look, then wait", "cut short": "look, then wait"} {
		t.Run(name, func(t *testing.T) {
			store := &antetest.Store{Home: t.TempDir(), Waiting: make(chan string)}
			c := start(t, store)
			s, err := c.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: "/work"})
			if err != nil {
				t.Fatal(err)
			}
			sid := s.SessionID
			switch name {
			case "failed":
				if _, err := c.Prompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: acptest.Text(text)}); err == nil {
					t.Fatal("the turn didn't fail")
				}
			case "stopped":
				wait := c.Begin(t, store.Waiting, sid, text)
				if err := c.Cancel(t.Context(), &acp.CancelNotification{SessionID: sid}); err != nil {
					t.Fatal(err)
				}
				wait()
			case "cut short":
				if _, err := c.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: acptest.Text(text)}); err != nil {
					t.Fatal(err)
				}
				<-store.Waiting
				c.killHost(0)
				c = loadedOn(t, store, sid)
			}
			c.Turn(t, sid, "bye")
			want := []string{text, "Looking."}
			for how, on := range map[string]*peer{"live": c, "loaded": loadedOn(t, store, sid)} {
				if got, err := on.forkAfter(t, store, sid, on.messageOf(t, sid, "Looking."), model.NextPrompt); err != nil || !slices.Equal(got, want) {
					t.Errorf("%s: the fork has %q, %v; want %q", how, got, err, want)
				}
			}
		})
	}
}
