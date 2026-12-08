package antigravity

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
)

// gateAt is a Gate with the defaults, as main has it.
func gateAt() *Gate { return &Gate{} }

// signedIn is a member that has signed in.
func signedIn(t *testing.T, g *Gate) *Member {
	t.Helper()
	m := g.Join()
	done, err := m.SignIn(t.Context(), "")
	testcheck.NoErr(t, err)
	done(true)
	return m
}

// A sign-in waits while another process's turn runs, and Settle after
// its answer: agy would take the turn over.
func TestASignInWaitsForOtherTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := gateAt()
		a := signedIn(t, g)
		time.Sleep(g.hold())
		end, err := a.Prompt(t.Context(), "s-a")
		testcheck.NoErr(t, err)

		b := g.Join()
		signed := make(chan time.Time)
		go func() {
			done, err := b.SignIn(context.Background(), "")
			if err != nil {
				t.Error(err)
			}
			signed <- time.Now()
			done(true)
		}()
		time.Sleep(30 * time.Second)
		synctest.Wait()
		select {
		case <-signed:
			t.Fatal("signed in while another turn ran")
		default:
		}
		ended := time.Now()
		end(false)
		if at := <-signed; at.Sub(ended) != settle {
			t.Errorf("signed in %v after the turn's end, want %v", at.Sub(ended), settle)
		}
	})
}

// A prompt waits while another process signs in, and Hold after its
// answer: the turn would be running as agy looks for unfinished ones.
func TestAPromptWaitsForASignIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := gateAt()
		a := signedIn(t, g)
		time.Sleep(time.Minute)
		b := g.Join()
		done, err := b.SignIn(t.Context(), "")
		testcheck.NoErr(t, err)
		sent := make(chan time.Time)
		go func() {
			end, err := a.Prompt(context.Background(), "s-a")
			if err != nil {
				t.Error(err)
			}
			sent <- time.Now()
			end(false)
		}()
		time.Sleep(5 * time.Second)
		synctest.Wait()
		select {
		case <-sent:
			t.Fatal("a prompt went while another agy signed in")
		default:
		}
		answered := time.Now()
		done(true)
		if at := <-sent; at.Sub(answered) != hold {
			t.Errorf("the prompt went %v after the sign-in's answer, want %v", at.Sub(answered), hold)
		}
		// b's own prompts don't wait for its own sign-in.
		end, err := b.Prompt(t.Context(), "s-b")
		testcheck.NoErr(t, err)
		end(false)
	})
}

// A sign-in waits at most Wait for other turns, then says why.
func TestASignInGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := gateAt()
		a := signedIn(t, g)
		time.Sleep(g.hold())
		end, _ := a.Prompt(t.Context(), "s-a")
		defer end(false)
		start := time.Now()
		_, err := g.Join().SignIn(t.Context(), "")
		if !errors.Is(err, ErrOtherTurn) || time.Since(start) < wait {
			t.Errorf("after %v: %v", time.Since(start), err)
		}
	})
}

// A turn whose process ended under it is left unclean: another sign-in
// is refused, the session's own reopen isn't, and clears it once signed in.
func TestATurnLeftRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := gateAt()
		a := signedIn(t, g)
		time.Sleep(g.hold())
		end, _ := a.Prompt(t.Context(), "s-a")
		end(true) // the process died under it
		a.Leave()
		time.Sleep(time.Minute)

		_, err := g.Join().SignIn(t.Context(), "")
		var unclean *UncleanError
		if !errors.As(err, &unclean) || len(unclean.Sessions) != 1 || unclean.Sessions[0] != "s-a" {
			t.Fatalf("another sign-in: %v", err)
		}
		own := g.Join()
		done, err := own.SignIn(t.Context(), "s-a")
		testcheck.NoErr(t, err)
		done(true)
		done, err = g.Join().SignIn(t.Context(), "")
		testcheck.NoErr(t, err)
		done(true)

		// A process killed mid-turn (Leave with a turn counted) too.
		time.Sleep(g.hold())
		_, err = own.Prompt(t.Context(), "s-c")
		testcheck.NoErr(t, err)
		own.Leave()
		if _, err := g.Join().SignIn(t.Context(), ""); !errors.As(err, &unclean) || unclean.Sessions[0] != "s-c" {
			t.Errorf("after a kill mid-turn: %v", err)
		}
	})
}

// A process's sessions share its folder (a chat's side chats run in its
// agy): a reopen of any of them resumes every turn the process left
// unclean, so it clears them all. One for a deleted chat is forgotten.
func TestUncleanTurnsGoByProcess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := gateAt()
		p := signedIn(t, g)
		p.Opened("s-p")
		time.Sleep(g.hold())
		end, _ := p.Prompt(t.Context(), "s-side") // a side chat's turn
		end(true)
		p.Leave()
		var unclean *UncleanError
		if _, err := g.Join().SignIn(t.Context(), "s-other"); !errors.As(err, &unclean) || unclean.Sessions[0] != "s-side" {
			t.Fatalf("another chat's reopen: %v", err)
		}
		reopen := g.Join()
		done, err := reopen.SignIn(t.Context(), "s-p")
		testcheck.NoErr(t, err)
		done(true)
		reopen.Opened("s-p")
		done, err = g.Join().SignIn(t.Context(), "")
		testcheck.NoErr(t, err)
		done(true)

		time.Sleep(g.hold())
		end, _ = reopen.Prompt(t.Context(), "s-p")
		end(true)
		g.Forget("s-side") // not the chat its process was started for
		if _, err := g.Join().SignIn(t.Context(), ""); !errors.As(err, &unclean) {
			t.Fatalf("after another session's delete: %v", err)
		}
		g.Forget("s-p")
		done, err = g.Join().SignIn(t.Context(), "")
		testcheck.NoErr(t, err)
		done(true)
	})
}

// A gentle stop waits for the process's turn to end, then Settle.
func TestSettleBeforeAStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := gateAt()
		a := signedIn(t, g)
		time.Sleep(g.hold())
		end, _ := a.Prompt(t.Context(), "s-a")
		go func() {
			time.Sleep(3 * time.Second)
			end(false)
		}()
		start := time.Now()
		a.Settle()
		if got := time.Since(start); got != 3*time.Second+settle {
			t.Errorf("settled after %v", got)
		}
		start = time.Now()
		a.Settle()
		if got := time.Since(start); got != 0 {
			t.Errorf("settled again after %v", got)
		}
		if got := a.Running(); len(got) != 0 {
			t.Errorf("running %v", got)
		}
	})
}
