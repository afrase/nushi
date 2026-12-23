package e2e

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// A Freehand chat shows how full its context is, which the bridge reads
// from Freehand's session files (its ACP says nothing of it), by the time
// each turn has ended.
func TestAFreehandChatsContext(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "fhbridge", Folder: t.TempDir()})
	for i, said := range []string{"rye", "spelt"} {
		a.say(id, said)
		if u := a.get(id).GetUsage(); u.GetContextUsed() != int64(100*(i+1)) || u.GetContextSize() != 8000 {
			t.Errorf("context after %q = %d of %d, want %d of 8000", said, u.GetContextUsed(), u.GetContextSize(), 100*(i+1))
		}
	}
}

// A Freehand chat shows what its session has cost, and the Usage page counts
// each turn's own: not what the session had already cost, as one a terminal
// ran has.
func TestAFreehandChatsCost(t *testing.T) {
	data := t.TempDir()
	d := startDaemon(t, data, &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "fhbridge", Folder: t.TempDir()})
	sessions, err := filepath.Glob(filepath.Join(data, "freehand", "sessions", "*", ".state"))
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions %q, %v", sessions, err)
	}
	spent := []byte(`{"input_tokens": 9000, "cost_usd": 5, "cost_known": true}`)
	testcheck.NoErr(t, os.WriteFile(filepath.Join(sessions[0], "meta.json"), spent, 0o600))
	for i, said := range []string{"rye", "spelt"} {
		a.say(id, said)
		want := 5 + 0.25*float64(i+1)
		if u := a.get(id).GetUsage(); u.GetCost() != want || u.GetCurrency() != "USD" {
			t.Errorf("cost after %q = %v %s, want %v USD", said, u.GetCost(), u.GetCurrency(), want)
		}
	}
	u := must(a.c.GetUsage(context.Background(), connect.NewRequest(&nushiv1.GetUsageRequest{})))
	if c := u.GetTotals().GetCost(); len(c) != 1 || c[0].GetAmount() != 0.5 {
		t.Errorf("usage counts %s, want the two turns' 0.5", testcheck.JSON(t, c))
	}
}
