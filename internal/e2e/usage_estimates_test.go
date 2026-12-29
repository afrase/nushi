//go:build unix

package e2e

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/deshi"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/usersettings"
)

// The Go Codex agent reports tokens even on a failed prompt. A plain
// model ID is enough, without any Deshi connection or ChatGPT login.
func TestCodexUsageEstimate(t *testing.T) {
	t.Run("API rates", func(t *testing.T) {
		checkCodexEstimate(t, `{"input":2,"output":4,"cache_read":0.5}`, (60*2+40*0.5+5*4)/1e6)
	})
	t.Run("free", func(t *testing.T) {
		checkCodexEstimate(t, `{"input":0,"output":0,"cache_read":0}`, 0)
	})
}

func checkCodexEstimate(t *testing.T, rates string, want float64) {
	t.Helper()
	t.Setenv("DESHI_HOME", t.TempDir())
	catalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"mill":{"models":{"fake-model-2":{"cost":`+rates+`}}}}`)
	}))
	t.Cleanup(catalog.Close)
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	d.models.UseNushi(d.tools, deshi.Wishes{Catalog: catalog.URL, ModelsDev: d.settings.DeshiModelsDev})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "codex", Folder: t.TempDir()})
	a.say(id, "preheat the oven") // starts a refresh; no tokens on this prompt
	until(t, "catalog ready", func() bool {
		_, ok := d.models.Estimate("fake-model-2", 1, 0, 0, 0)
		return ok
	})
	a.say(id, "burn the loaf")
	if u := a.get(id).Usage; u == nil || u.EstimatedUsd == nil || u.GetEstimatedUsd() != want || u.GetCurrency() != "" {
		t.Fatalf("chat usage: %v", u)
	}
	usage := func() *nushiv1.GetUsageResponse {
		return must(a.c.GetUsage(t.Context(), connect.NewRequest(&nushiv1.GetUsageRequest{})))
	}
	r := usage()
	if len(r.NoCost) != 0 || len(r.GetTotals().Cost) != 0 || r.Totals.EstimatedUsd == nil || r.GetTotals().GetEstimatedUsd() != want ||
		len(r.Models) != 1 || r.Models[0].Totals.GetEstimatedUsd() != want || r.Chats[0].Totals.GetEstimatedUsd() != want {
		t.Fatalf("expected only the estimate: %v", r)
	}
	_, err := d.settings.Edit([]usersettings.Change{{ID: usersettings.DeshisModelsDev, Value: []byte("false")}})
	testcheck.NoErr(t, err)
	priced := id
	id = a.start(&nushiv1.StartChatRequest{Agent: "codex", Folder: t.TempDir()})
	a.say(id, "burn the next loaf")
	if a.get(id).Usage.EstimatedUsd != nil || usage().Totals.GetEstimatedUsd() != want {
		t.Fatal("turning off lookup should stop new estimates but keep past ones")
	}
	a = d.reopen(t)
	if u := a.get(priced).Usage; u == nil || u.EstimatedUsd == nil || u.GetEstimatedUsd() != want {
		t.Fatalf("lost the chat estimate on restart: %v", u)
	}
}
