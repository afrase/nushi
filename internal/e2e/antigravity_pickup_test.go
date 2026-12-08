package e2e

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
// process (agy issue 1872, as seen on 1.5.25 and 1.5.26): the second
// chat, started while the first's turn runs, takes that turn over and
// runs the first folder's hooks.
func TestAntigravityChatsTakeOverEachOther(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	fa, fb := hooked(t), hooked(t)
	ida := a.start(&nushiv1.StartChatRequest{Agent: "agyraw", Folder: fa})
	a.send(ida, "sleep")
	a.waitFor("the first chat's command", func(e *nushiv1.EventsResponse) bool {
		it := e.GetItem().GetItem()
		return e.ChatId == ida && it.GetKind() == nushiv1.ItemKind_ITEM_KIND_TOOL_CALL && it.GetStatus() == "in_progress"
	})
	idb := a.start(&nushiv1.StartChatRequest{Agent: "agyraw", Folder: fb})
	must(a.c.CancelTurn(context.Background(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: ida})))
	a.say(idb, "hello")

	runsA, runsB := hookRuns(fa), hookRuns(fb)
	inB := processes(runsB)
	shared := false
	for p := range processes(runsA) {
		shared = shared || inB[p]
	}
	if !strings.Contains(strings.Join(runsA, " "), "/resumed/") || !shared {
		t.Errorf("the second chat's agy didn't take the first's turn over:\n%v\n%v", runsA, runsB)
	}
}
