package acptest

import (
	"context"
	"io"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/testcheck"
)

// Bridge is one of Nushi's bridges (Ante's, Pi's, Freehand's) on its fake
// program, as BridgeLifecycle runs it.
type Bridge struct {
	// Serve runs the bridge for the client on in and out, its own lines
	// to errOut, until the client goes.
	Serve func(in io.Reader, out, errOut io.Writer)
	// Wait is a prompt the fake answers only once it is stopped ("wait").
	Wait string
	// Waiting, when set, gets the text of each prompt the fake waits in,
	// once it does; nil: the fake can't say (a program of its own).
	Waiting <-chan string
	// Sent counts what has reached the program to stop a turn (Ante's
	// Interrupts, pi's aborts); nil for a proxy, which passes every Stop
	// on to an agent that speaks ACP itself.
	Sent func() int
	// Die ends every program the bridge has started as a crash would:
	// its output ends, its input goes nowhere.
	Die func()
	// Pids are the process ids of the programs the bridge has started;
	// nil: its fakes run in the test's own process.
	Pids func() []int
	// Packages are the import paths whose goroutines are the bridge's
	// and its fake's ("github.com/afrase/nushi/internal/ante"; one names
	// those below it too).
	Packages []string
}

// daemonWait is how long the daemon gives a bridge it stops before it
// kills the bridge's process group: the bridge must have ended its
// programs and returned by then.
const daemonWait = agentproc.DaemonStopGrace

// rounds is how many prompts each get a Stop right behind them.
const rounds = 30

// BridgeLifecycle runs what every bridge must do over ACP however its
// program speaks, each case on a bridge of its own that start makes:
//   - a Stop sent right after a prompt stops it, round after round, and
//     a prompt then runs;
//   - a Stop with no turn running sends the program nothing, and the next
//     turn runs;
//   - the program dying mid-turn ends that turn with an error, and the
//     next prompt then runs on the session opened again, or the bridge
//     ends (Serve returns) so the daemon opens the chat again, its last
//     line, which the chat shows as why its agent quit, saying how a
//     program of its own (Pids) ended;
//   - the client leaving mid-turn ends the bridge within the daemon's
//     wait;
//   - the client leaving between turns ends it too.
//
// After each, once Serve has returned: none of the bridge's goroutines is
// left (runtime.Stack's, filtered to Packages, against those running
// before it began, waited for a bounded time), nothing more is written to
// its log, and none of its programs runs. What depends on the order the
// bridge's own handlers are scheduled in stays a test of its package.
func BridgeLifecycle(t *testing.T, start func(t *testing.T) Bridge) {
	t.Helper()
	t.Run("a Stop right after a prompt", func(t *testing.T) {
		r := run(t, start)
		sid := r.open()
		for i := range rounds {
			w := r.begin(sid, r.b.Wait, false)
			if err := r.p.Cancel(context.Background(), &acp.CancelNotification{SessionID: sid}); err != nil {
				t.Fatal(err)
			}
			if resp, err := w(); err != nil || resp.StopReason != acp.StopReasonCancelled {
				t.Fatalf("round %d: %+v, %v; want cancelled", i, resp, err)
			}
		}
		r.said(sid, "hello")
		r.leave()
	})
	t.Run("a Stop with no turn running", func(t *testing.T) {
		r := run(t, start)
		sid := r.open()
		r.said(sid, "hello")
		if err := r.p.Cancel(context.Background(), &acp.CancelNotification{SessionID: sid}); err != nil {
			t.Fatal(err)
		}
		r.said(sid, "again")
		if r.b.Sent != nil {
			if n := r.b.Sent(); n != 0 {
				t.Errorf("a Stop with nothing to stop sent the program %d stops", n)
			}
		}
		r.leave()
	})
	t.Run("the program dying mid-turn", func(t *testing.T) {
		r := run(t, start)
		sid := r.open()
		w := r.begin(sid, r.b.Wait, true)
		r.b.Die()
		if resp, err := w(); err == nil {
			t.Errorf("the turn its program died in: %+v; want an error", resp)
		}
		resp, err := r.try(sid, "hello")
		if err != nil || resp.StopReason != acp.StopReasonEndTurn {
			select {
			case <-r.p.Served():
				if last := r.log.last(); r.b.Pids != nil && !strings.Contains(last, "SIGKILL") && !strings.Contains(last, "signal: killed") {
					t.Errorf("the bridge's last line %q doesn't say its program was killed", last)
				}
			case <-time.After(daemonWait):
				t.Errorf("the next prompt: %+v, %v, and the bridge lived on", resp, err)
			}
		}
		r.leave()
	})
	t.Run("the client leaving mid-turn", func(t *testing.T) {
		r := run(t, start)
		sid := r.open()
		r.begin(sid, r.b.Wait, true)
		r.leave()
	})
	t.Run("the client leaving between turns", func(t *testing.T) {
		r := run(t, start)
		sid := r.open()
		r.said(sid, "hello")
		r.leave()
	})
}

// running is a bridge BridgeLifecycle runs, and its client.
type running struct {
	t      *testing.T
	b      Bridge
	p      *Peer
	log    *lateLog
	waits  chan string     // what Waiting said, kept so the fake never blocks on it
	before map[string]bool // the goroutines of Packages before the bridge began
	ctx    context.Context //nolint:containedctx // the case's bound on a wait
}

// run starts a bridge of start's for t and initializes it.
func run(t *testing.T, start func(t *testing.T) Bridge) *running {
	t.Helper()
	b := start(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	r := &running{t: t, b: b, log: &lateLog{}, waits: make(chan string, rounds+1), before: goroutines(b.Packages), ctx: ctx}
	if b.Waiting != nil {
		go func() {
			for {
				select {
				case text := <-b.Waiting:
					select {
					case r.waits <- text:
					default:
					}
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	r.p = Connect(t, func(in io.Reader, out io.Writer) {
		b.Serve(in, out, r.log)
		r.log.end()
	})
	if _, err := r.p.Initialize(ctx, &acp.InitializeRequest{ProtocolVersion: acp.LatestProtocolVersion}); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	return r
}

// open opens a session in a folder of the test's own.
func (r *running) open() acp.SessionID {
	r.t.Helper()
	s, err := r.p.NewSession(r.ctx, &acp.NewSessionRequest{Cwd: r.t.TempDir()})
	if err != nil {
		r.t.Fatalf("session/new: %v", err)
	}
	return s.SessionID
}

// begin sends a prompt, and with waits returns once the fake waits in it
// (when it can say); wait gives its answer.
func (r *running) begin(sid acp.SessionID, text string, waits bool) (wait func() (*acp.PromptResponse, error)) {
	r.t.Helper()
	w, err := r.p.StartPrompt(r.ctx, &acp.PromptRequest{SessionID: sid, Prompt: Text(text)})
	if err != nil {
		r.t.Fatalf("prompt %q: %v", text, err)
	}
	if waits && r.b.Waiting != nil {
		select {
		case <-r.waits:
		case <-r.ctx.Done():
			r.t.Fatalf("prompt %q: the fake never waited", text)
		}
	}
	return func() (*acp.PromptResponse, error) { return w(r.ctx) }
}

// try sends a prompt the fake answers at once and gives its answer, or
// why there is none (the bridge has gone).
func (r *running) try(sid acp.SessionID, text string) (*acp.PromptResponse, error) {
	w, err := r.p.StartPrompt(r.ctx, &acp.PromptRequest{SessionID: sid, Prompt: Text(text)})
	if err != nil {
		return nil, err
	}
	return w(r.ctx)
}

// said sends a prompt the fake answers at once, and wants its turn to end
// as one does.
func (r *running) said(sid acp.SessionID, text string) {
	r.t.Helper()
	if resp, err := r.begin(sid, text, false)(); err != nil || resp.StopReason != acp.StopReasonEndTurn {
		r.t.Fatalf("prompt %q: %+v, %v; want end_turn", text, resp, err)
	}
}

// leave ends the client's side, as the daemon stopping the bridge closes
// its input, and checks what is left once Serve has returned.
func (r *running) leave() {
	r.t.Helper()
	began := time.Now()
	r.p.Leave()
	select {
	case <-r.p.Served():
	case <-time.After(daemonWait):
		r.t.Fatalf("Serve didn't return within the daemon's %s", daemonWait)
	}
	if took := time.Since(began); took >= daemonWait {
		r.t.Errorf("Serve took %s, past the daemon's %s", took, daemonWait)
	}
	var left []string
	if !testcheck.Eventually(func() bool {
		left = r.left()
		return len(left) == 0
	}) {
		r.t.Errorf("the bridge's goroutines outlived Serve:\n%s", strings.Join(left, "\n\n"))
	}
	if late := r.log.late(); late != "" {
		r.t.Errorf("written to the bridge's log after Serve returned: %q", late)
	}
	if r.b.Pids != nil {
		var still []int
		if !testcheck.Eventually(func() bool {
			still = slices.DeleteFunc(r.b.Pids(), func(pid int) bool { return !alive(pid) })
			return len(still) == 0
		}) {
			r.t.Errorf("programs outlived the bridge: %v", still)
		}
	}
}

// left are the goroutines of the bridge's packages that weren't running
// before it began.
func (r *running) left() []string {
	var out []string
	for id, stack := range goroutinesStacks(r.b.Packages) {
		if !r.before[id] {
			out = append(out, stack)
		}
	}
	return out
}

// goroutines are the ids of the goroutines of pkgs.
func goroutines(pkgs []string) map[string]bool {
	ids := map[string]bool{}
	for id := range goroutinesStacks(pkgs) {
		ids[id] = true
	}
	return ids
}

// goroutinesStacks are the stacks of the goroutines running code of
// pkgs, or started by it, by id.
func goroutinesStacks(pkgs []string) map[string]string {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	out := map[string]string{}
	for g := range strings.SplitSeq(string(buf), "\n\n") {
		head, _, _ := strings.Cut(g, "\n") // "goroutine 12 [running]:"
		f := strings.Fields(head)
		if len(f) < 2 || f[0] != "goroutine" {
			continue
		}
		for _, p := range pkgs {
			if strings.Contains(g, p+".") || strings.Contains(g, p+"/") {
				out[f[1]] = g
				break
			}
		}
	}
	return out
}

// lateLog is a bridge's log, which keeps what is written to it once Serve
// has returned, and its last line.
type lateLog struct {
	mu     sync.Mutex
	served bool
	after  strings.Builder
	all    strings.Builder
}

func (l *lateLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.served {
		l.after.Write(p)
	}
	l.all.Write(p)
	return len(p), nil
}

// last is the last line written that the daemon takes as why the agent
// quit: not empty, and not one logged only at DEBUG (agentproc's tail).
func (l *lateLog) last() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, line := range slices.Backward(strings.Split(l.all.String(), "\n")) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, agentproc.DebugPrefix) {
			return line
		}
	}
	return ""
}

func (l *lateLog) end() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.served = true
}

func (l *lateLog) late() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.after.String()
}
