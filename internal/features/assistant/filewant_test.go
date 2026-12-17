package assistant

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// started is the chats the fake started, as "agent folder".
func (r *rig) started() []string {
	r.chats.mu.Lock()
	defer r.chats.mu.Unlock()
	return slices.Clone(r.chats.started)
}

// poked says RunWanted was woken, and takes the wake.
func (r *rig) poked() bool {
	select {
	case <-r.s.wantPoke:
		return true
	default:
		return false
	}
}

// The settings file turns the assistant on, on Claude where it names no
// agent, with the starter SOUL.md, and off; a value it has already
// changes nothing.
func TestTheFileTurnsItOnAndOff(t *testing.T) {
	r := newRig(t)
	r.s.UseOn(true)
	if !r.poked() {
		t.Fatal("UseOn didn't wake RunWanted")
	}
	r.s.applyWant(t.Context())
	if a := r.s.State(); !a.On || a.Agent != DefaultAgent {
		t.Fatalf("after the file's true: %+v", a)
	}
	if got := r.started(); len(got) != 1 || got[0] != DefaultAgent+" "+r.s.homePath() {
		t.Fatalf("started %q", got)
	}
	if p := r.published(); len(p) == 0 || !p[len(p)-1].On {
		t.Fatalf("published %+v", p)
	}
	r.s.applyWant(t.Context())
	if got := r.started(); len(got) != 1 {
		t.Fatalf("applied again: started %q", got)
	}

	r.s.UseOn(false)
	r.s.applyWant(t.Context())
	if a := r.s.State(); a.On || a.ChatID != "chat-a1" {
		t.Fatalf("after the file's false: %+v", a)
	}
	if p := r.published(); len(p) == 0 || p[len(p)-1].On {
		t.Fatalf("published %+v", p)
	}
}

// A Turn on from the file that fails says why on the page, and isn't
// tried again for the same values: a change of the file tries again.
func TestAFailedTurnOnFromTheFileWaitsForAChange(t *testing.T) {
	r := newRig(t)
	r.chats.mu.Lock()
	r.chats.startErr = errors.New("codex isn't installed")
	r.chats.mu.Unlock()
	r.s.UseAgent("codex")
	r.s.UseOn(true)
	r.s.applyWant(t.Context())
	if a := r.s.State(); a.On || a.Problem != "starting the assistant's chat: codex isn't installed" {
		t.Fatalf("after a failed Turn on: %+v", a)
	}
	r.chats.mu.Lock()
	r.chats.startErr = nil
	r.chats.mu.Unlock()
	r.s.applyWant(t.Context())
	if r.s.State().On {
		t.Fatal("the same values were tried again")
	}
	r.s.UseAgent("claude")
	r.s.applyWant(t.Context())
	if a := r.s.State(); !a.On || a.Agent != "claude" || a.Problem != "" {
		t.Fatalf("after the file changed: %+v", a)
	}
}

// An agent from the file switches the chat; one the chat can't take now
// waits, says so (AgentNext), and is tried again at a tick and as a
// turn ends, until it switches.
func TestAnAgentFromTheFileWaitsForTheChat(t *testing.T) {
	r, sw := switching(t)
	busy := errors.New("the assistant is busy; switch its agent once it's done")
	sw.mu.Lock()
	sw.busy = busy
	sw.mu.Unlock()
	r.s.UseAgent("codex")
	r.s.applyWant(t.Context())
	if a := r.s.State(); a.Agent != "claude" || a.AgentNext != "codex" || len(sw.calls()) != 0 {
		t.Fatalf("while busy: %+v, %d switches", a, len(sw.calls()))
	}
	if p := r.published(); p[len(p)-1].AgentNext != "codex" {
		t.Fatalf("published %+v", p[len(p)-1])
	}
	r.poked() // UseAgent's
	r.s.Tick(t.Context(), r.clock.now())
	if !r.poked() {
		t.Fatal("a tick didn't try again")
	}
	r.ended("", "", false)
	if !r.poked() {
		t.Fatal("a turn's end didn't try again")
	}
	sw.mu.Lock()
	sw.busy = nil
	sw.mu.Unlock()
	r.s.applyWant(t.Context())
	if a := r.s.State(); a.Agent != "codex" || a.AgentNext != "" || len(sw.calls()) != 1 {
		t.Fatalf("once free: %+v, %d switches", a, len(sw.calls()))
	}
	r.s.Tick(t.Context(), r.clock.now())
	if r.poked() {
		t.Fatal("a tick tried again with nothing waiting")
	}
}

// A switch held by an open side chat says so (AgentNextSideChat), from
// the file and from the app: only closing it frees the chat. Tried again
// once the side chat is gone and a turn holds it, it waits on no side
// chat; and the side chat is dropped with the switch.
func TestASwitchSaysItWaitsOnASideChat(t *testing.T) {
	r, sw := switching(t)
	keepIn(r)
	sw.mu.Lock()
	sw.busy = fmt.Errorf("chats: %w", model.ErrSwitchSideChat)
	sw.mu.Unlock()
	a, err := r.s.SetAgent(t.Context(), "codex")
	if err != nil || a.AgentNext != "codex" || !a.AgentNextSideChat {
		t.Fatalf("held by a side chat, from the app: %+v, %v", a, err)
	}
	if p := r.published(); !p[len(p)-1].AgentNextSideChat {
		t.Fatalf("published %+v", p[len(p)-1])
	}
	sw.mu.Lock()
	sw.busy = errors.New("the assistant is busy; switch its agent once it's done")
	sw.mu.Unlock()
	r.s.applyWant(t.Context())
	if a := r.s.State(); a.AgentNext != "codex" || a.AgentNextSideChat {
		t.Fatalf("held by a turn once the side chat closed: %+v", a)
	}
	sw.mu.Lock()
	sw.busy = model.ErrSwitchSideChat
	sw.mu.Unlock()
	r.s.applyWant(t.Context())
	if a := r.s.State(); a.AgentNext != "codex" || !a.AgentNextSideChat {
		t.Fatalf("held by a side chat, from the file: %+v", a)
	}
	if a, err := r.s.SetAgent(t.Context(), "claude"); err != nil || a.AgentNext != "" || a.AgentNextSideChat {
		t.Fatalf("back to its agent: %+v, %v", a, err)
	}
}

// Set and SetAgent write their change into the settings file first: a
// file that refuses it refuses them; with the file, a switch the chat
// can't take now waits instead of failing.
func TestSetAndSetAgentWriteTheFileFirst(t *testing.T) {
	r := newRig(t)
	sw := &fakeSwitcher{r: r}
	r.s.switcher = sw
	type saved struct {
		on    string
		agent string
	}
	var writes []saved
	refuse := false
	r.s.KeepSwitchIn(func(on *bool, agent string) error {
		if refuse {
			return errors.New("settings.json has an error on line 2, so it wasn't changed")
		}
		w := saved{agent: agent}
		if on != nil {
			w.on = map[bool]string{true: "on", false: "off"}[*on]
			r.s.UseOn(*on) // as the file's change does
		}
		if agent != "" {
			r.s.UseAgent(agent)
		}
		writes = append(writes, w)
		return nil
	})
	refuse = true
	if _, err := r.s.Set(t.Context(), true, "claude", ""); err == nil || r.s.State().On {
		t.Fatalf("a broken file let it turn on: %v", err)
	}
	refuse = false
	r.on(t, "")
	if len(writes) != 1 || writes[0] != (saved{"on", "claude"}) {
		t.Fatalf("Turn on wrote %+v", writes)
	}
	r.s.applyWant(t.Context()) // the file's change finds it done
	if got := r.started(); len(got) != 1 {
		t.Fatalf("started %q", got)
	}

	sw.mu.Lock()
	sw.busy = errors.New("a side chat of the assistant is open; close it, then switch its agent")
	sw.mu.Unlock()
	a, err := r.s.SetAgent(t.Context(), "codex")
	if err != nil || a.Agent != "claude" || a.AgentNext != "codex" {
		t.Fatalf("a switch that waits: %+v, %v", a, err)
	}
	if writes[len(writes)-1] != (saved{agent: "codex"}) {
		t.Fatalf("SetAgent wrote %+v", writes)
	}
	// Back to the agent it has: the waiting switch is dropped.
	if a, err = r.s.SetAgent(t.Context(), "claude"); err != nil || a.AgentNext != "" {
		t.Fatalf("back to its agent: %+v, %v", a, err)
	}

	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	if writes[len(writes)-1] != (saved{on: "off"}) {
		t.Fatalf("Turn off wrote %+v", writes)
	}
}

// keepIn gives the service a settings file of the test's: what it holds,
// as the file's change comes back (UseOn, UseAgent).
func keepIn(r *rig) *keptFile {
	f := &keptFile{}
	r.s.KeepSwitchIn(func(on *bool, agent string) error {
		f.mu.Lock()
		if on != nil {
			f.on = *on
		}
		if agent != "" {
			f.agent = agent
		}
		f.mu.Unlock()
		if on != nil {
			r.s.UseOn(*on)
		}
		if agent != "" {
			r.s.UseAgent(agent)
		}
		return nil
	})
	return f
}

type keptFile struct {
	mu    sync.Mutex
	on    bool
	agent string
}

func (f *keptFile) has() (bool, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.on, f.agent
}

// A Turn on that doesn't take puts the file back to off, so the next
// start doesn't turn it on with no sheet; a switch that fails puts the
// file back to the agent in force, which the next start leaves alone.
func TestAnActThatFailsPutsTheFileBack(t *testing.T) {
	r := newRig(t)
	sw := &fakeSwitcher{r: r}
	r.s.switcher = sw
	f := keepIn(r)
	r.chats.mu.Lock()
	r.chats.startErr = errors.New("claude isn't installed")
	r.chats.mu.Unlock()
	if _, err := r.s.Set(t.Context(), true, "claude", ""); err == nil {
		t.Fatal("a failed Turn on answered no error")
	}
	if on, _ := f.has(); on || r.s.State().On {
		t.Fatalf("after a failed Turn on the file says on: %v", on)
	}
	r.s.settled = want{} // as at the next start
	r.s.applyWant(t.Context())
	if r.s.State().On {
		t.Fatal("the next start turned it on")
	}

	r.chats.mu.Lock()
	r.chats.startErr = nil
	r.chats.mu.Unlock()
	r.on(t, "")
	sw.mu.Lock()
	sw.err = errors.New("the agent's session didn't open")
	sw.mu.Unlock()
	if _, err := r.s.SetAgent(t.Context(), "codex"); err == nil {
		t.Fatal("a failed switch answered no error")
	}
	if _, agent := f.has(); agent != "claude" {
		t.Fatalf("after a failed switch the file names %q", agent)
	}
	r.s.settled = want{}
	r.s.applyWant(t.Context())
	if a := r.s.State(); a.Agent != "claude" || len(sw.calls()) != 1 {
		t.Fatalf("the next start switched: %+v, %d switches", a, len(sw.calls()))
	}
}

// A switch from the file that fails for a reason other than waiting says
// why on the Agent row (AgentProblem) until the file names the agent in
// force or a switch happens.
func TestAFailedSwitchFromTheFileSaysWhy(t *testing.T) {
	r, sw := switching(t)
	sw.mu.Lock()
	sw.err = errors.New("the agent's session didn't open")
	sw.mu.Unlock()
	r.s.UseAgent("pi")
	r.s.applyWant(t.Context())
	a := r.s.State()
	if a.Agent != "claude" || a.AgentProblem != "the agent's session didn't open" || a.AgentNext != "" {
		t.Fatalf("after a failed switch: %+v", a)
	}
	if p := r.published(); p[len(p)-1].AgentProblem == "" {
		t.Fatalf("published %+v", p[len(p)-1])
	}
	r.s.UseAgent("claude")
	r.s.applyWant(t.Context())
	if a := r.s.State(); a.AgentProblem != "" {
		t.Fatalf("with the file back on the agent in force: %+v", a)
	}

	r.s.UseAgent("pi")
	r.s.applyWant(t.Context())
	sw.mu.Lock()
	sw.err = nil
	sw.mu.Unlock()
	r.s.UseAgent("codex")
	r.s.applyWant(t.Context())
	if a := r.s.State(); a.Agent != "codex" || a.AgentProblem != "" {
		t.Fatalf("after a switch: %+v", a)
	}
}
