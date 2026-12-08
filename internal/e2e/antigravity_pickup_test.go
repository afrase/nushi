package e2e

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// hooked is a new folder with hooks for agy (.agents/hooks.json), whose
// runs the fake shaped like agy writes to .agents/hooks.log.
func hooked(t *testing.T) string {
	t.Helper()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Write(t, filepath.Join(dir, ".agents", "hooks.json"), `{"SessionStart":[{"type":"command","command":"./mark.sh"}]}`)
	return dir
}

// hookRuns is the lines of dir's hook log: "<process> <session>", or
// "<process> resumed <session>" for a turn agy took over.
func hookRuns(dir string) []string {
	b, _ := os.ReadFile(filepath.Join(dir, ".agents", "hooks.log"))
	return strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(b)), " ", "/"))
}

// processes is the agy processes that ran hooks in runs.
func processes(runs []string) map[string]bool {
	out := map[string]bool{}
	for _, r := range runs {
		name, _, _ := strings.Cut(r, "/")
		out[name] = true
	}
	return out
}

// Two Antigravity chats in two folders with hooks, on the fake shaped
// like agy, which as it signs in takes over every unfinished turn of
// another process and runs a folder's hooks in every session of its
// process (agy issue 1872, as seen on 1.5.25 and 1.5.26). The first
// chat's turn runs as the second starts; it is then interrupted, by a
// stop or by the chat going to sleep. Through the gate the second chat's
// agy signs in only once that turn has ended and settled: no turn is
// taken over, and each folder's hooks run in its own chat's agy alone.
// Without it (agyraw) the second chat's agy takes the first's turn over
// and runs that folder's hooks.
func TestAntigravityChatsKeepToThemselves(t *testing.T) {
	for _, c := range []struct {
		agent     string
		interrupt string
	}{{"antigravity", "stop"}, {"antigravity", "sleep"}, {"agyraw", "stop"}} {
		t.Run(c.agent+"-"+c.interrupt, func(t *testing.T) {
			d := startDaemon(t, t.TempDir(), &acptest.History{})
			a := open(t, d)
			fa, fb := hooked(t), hooked(t)
			ida := a.start(&nushiv1.StartChatRequest{Agent: c.agent, Folder: fa})
			a.send(ida, "sleep")
			a.waitFor("the first chat's command", func(e *nushiv1.EventsResponse) bool {
				it := e.GetItem().GetItem()
				return e.ChatId == ida && it.GetKind() == nushiv1.ItemKind_ITEM_KIND_TOOL_CALL && it.GetStatus() == "in_progress"
			})

			started := make(chan string, 1)
			go func() { started <- a.start(&nushiv1.StartChatRequest{Agent: c.agent, Folder: fb}) }()
			var idb string
			if c.agent == "agyraw" { // it starts while the turn runs, however slowly
				until(t, "the second chat's start without the gate", func() bool {
					select {
					case idb = <-started:
						return true
					default:
						return false
					}
				})
			} else {
				select {
				case <-started:
					t.Fatal("the second chat started while the first's turn ran")
				case <-time.After(time.Second):
				}
			}
			switch c.interrupt {
			case "stop":
				must(a.c.CancelTurn(context.Background(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: ida})))
			case "sleep":
				must(a.c.SleepChat(context.Background(), connect.NewRequest(&nushiv1.SleepChatRequest{ChatId: ida})))
			}
			if idb == "" {
				idb = <-started
			}
			a.say(idb, "hello")
			if c.interrupt == "stop" {
				until(t, "the first chat to be idle", func() bool { return !a.get(ida).Status.Busy })
				a.say(ida, "again")
			}

			runsA, runsB := hookRuns(fa), hookRuns(fb)
			resumed := strings.Contains(strings.Join(append(runsA, runsB...), " "), "/resumed/")
			inA, inB := processes(runsA), processes(runsB)
			shared := false
			for p := range inA {
				shared = shared || inB[p]
			}
			if c.agent == "agyraw" {
				if !resumed || !shared {
					t.Errorf("without the gate nothing was taken over (the fake doesn't play agy):\n%v\n%v", runsA, runsB)
				}
				return
			}
			if resumed || shared || len(runsA) == 0 || len(runsB) == 0 {
				t.Errorf("a chat's agy ran the other's hooks or took its turn over:\nfirst's folder %v\nsecond's folder %v", runsA, runsB)
			}
		})
	}
}
