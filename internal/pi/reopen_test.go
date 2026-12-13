package pi

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/pi/pitest"
)

// A chat's pi that dies while a side chat is open on the same bridge
// (side chats share the chat's agent) leaves the bridge running for the
// side chat, so the chat's session opens again on its file at its next
// prompt, also once the side chat has closed. Before, every later prompt
// of the chat failed as "no open session", for good.
func TestADeadSessionOpensAgainBesideAnother(t *testing.T) {
	store := &pitest.Store{Sessions: t.TempDir(), Waiting: make(chan string, 1)}
	c := start(t, store, io.Discard)
	cwd := t.TempDir()
	main := openNew(t, c, cwd)
	side := openNew(t, c, cwd)
	ctx, cancel := context.WithTimeout(t.Context(), turnTimeout)
	defer cancel()
	deaf := func(n int) { // a turn on main whose pi, the nth, dies in it
		t.Helper()
		w, err := c.StartPrompt(ctx, &acp.PromptRequest{SessionID: main.SessionID, Prompt: []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: "deaf"}}}})
		if err != nil {
			t.Fatal(err)
		}
		next(ctx, t, store.Waiting, "the deaf turn's wait")
		c.killPi(n)
		if r, err := w(ctx); err == nil { // its answer comes once the bridge has handled the death
			t.Errorf("the turn its pi died in: %+v; want an error", r)
		}
	}
	deaf(0)
	if r := c.Turn(t, main.SessionID, "hello"); r.StopReason != "end_turn" {
		t.Errorf("the chat's next prompt: %+v", r)
	}
	deaf(2) // the pi it opened again (the side chat's is the 1st)
	if _, err := c.CloseSession(ctx, &acp.CloseSessionRequest{SessionID: side.SessionID}); err != nil {
		t.Fatal(err)
	}
	if r := c.Turn(t, main.SessionID, "again"); r.StopReason != "end_turn" {
		t.Errorf("the chat's prompt after the side chat closed: %+v", r)
	}
	if texts := c.Texts(main.SessionID); len(texts) == 0 || !strings.HasSuffix(texts[len(texts)-1], ":You said: again") {
		t.Errorf("the chat's texts: %q", texts)
	}
}

// A prompt sent once its pi's output has ended, but before the bridge has
// seen the death (the pump waits for the exit first, a second or more),
// finds the dead session: its write fails, and the prompt runs on the
// session opened again, as nothing of it reached pi. Before, it failed as
// "the agent has stopped" though a side chat kept the bridge up. The
// first pi's Said holds the pump in that window.
func TestAPromptAsItsPiDiesRunsOnTheReopenedSession(t *testing.T) {
	store := &pitest.Store{Sessions: t.TempDir()}
	inWindow, failed, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	var kills []func()
	// Said is asked by the pump and by a call whose write failed (as a
	// Piped's, it may be asked more than once): the window opens once.
	var opened sync.Once
	spawn := func(cwd string, args ...string) (agentproc.Program, error) {
		inR, inW := io.Pipe()
		outR, outW := io.Pipe()
		go func() { store.Serve(inR, outW, cwd, args); _ = outW.Close() }()
		p := agentproc.Program{In: inW, Out: outR, Kill: func() { _, _ = inR.Close(), outW.Close() }}
		mu.Lock()
		defer mu.Unlock()
		if len(kills) == 0 {
			p.In = &failsOnce{WriteCloser: inW, failed: failed}
			p.Said = func() string { // the pump's, once the output ended
				opened.Do(func() { close(inWindow) })
				<-release
				return ""
			}
		}
		kills = append(kills, p.Kill)
		return p, nil
	}
	c := acptest.Connect(t, func(in io.Reader, out io.Writer) {
		Serve(in, out, Config{Flavor: PiG, Spawn: spawn, Dirs: Dirs{Sessions: store.Sessions}, Version: PiG.Version})
	})
	ctx, cancel := context.WithTimeout(t.Context(), turnTimeout)
	defer cancel()
	if _, err := c.Initialize(ctx, &acp.InitializeRequest{ProtocolVersion: acp.LatestProtocolVersion}); err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	main, err := c.NewSession(ctx, &acp.NewSessionRequest{Cwd: cwd})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.NewSession(ctx, &acp.NewSessionRequest{Cwd: cwd}); err != nil { // the side chat
		t.Fatal(err)
	}
	c.Turn(t, main.SessionID, "hello") // pi has saved it
	mu.Lock()
	kills[0]()
	mu.Unlock()
	<-inWindow
	w, err := c.StartPrompt(ctx, &acp.PromptRequest{SessionID: main.SessionID, Prompt: acptest.Text("again")})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-failed:
	case <-ctx.Done():
		t.Fatal("the prompt never wrote to the dead pi")
	}
	close(release)
	if r, err := w(ctx); err != nil || r.StopReason != "end_turn" {
		t.Errorf("the prompt: %+v, %v; want end_turn", r, err)
	}
	if texts := c.Texts(main.SessionID); len(texts) == 0 || !strings.HasSuffix(texts[len(texts)-1], ":You said: again") {
		t.Errorf("texts %q", texts)
	}
}

// failsOnce is a pi's input that says when a write to it first fails.
type failsOnce struct {
	io.WriteCloser
	once   sync.Once
	failed chan struct{}
}

func (f *failsOnce) Write(p []byte) (int, error) {
	n, err := f.WriteCloser.Write(p)
	if err != nil {
		f.once.Do(func() { close(f.failed) })
	}
	return n, err
}
