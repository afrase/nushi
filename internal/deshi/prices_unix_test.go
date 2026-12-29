//go:build unix

package deshi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// No configured provider or Deshi chat. The download doesn't name the
// model or carry a login. Switching it off rules out even the cached rates.
func TestSharedPrices(t *testing.T) {
	t.Setenv("DESHI_HOME", t.TempDir())
	var requests atomic.Int32
	catalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.RequestURI != "/api.json" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected catalog request")
		}
		_, _ = io.WriteString(w, `{"mill":{"models":{"oat-2":{"cost":{"input":2,"output":5,"cache_read":0.5}}}},
			"shed":{"models":{"mill/oat-2":{"canonical_model_id":"mill/oat-2"}}}}`)
	}))
	t.Cleanup(catalog.Close)
	var enabled atomic.Bool
	wishes := Wishes{Catalog: catalog.URL + "/api.json", ModelsDev: enabled.Load}
	var host Host
	host.UseNushi(nil, wishes)
	host.RefreshPrices(t.Context())
	if requests.Load() != 0 {
		t.Fatal("catalog requested while disabled")
	}
	enabled.Store(true)
	host.RefreshPrices(t.Context())
	price := func(h *Host) (float64, bool) { return h.Estimate("oat-2", 100_000, 50_000, 100_000, 0) }
	if got, ok := price(&host); !ok || got != 0.5 {
		t.Fatalf("model without provider: %v, %v", got, ok)
	}
	if _, ok := host.Estimate("mill/oat-2", 1, 0, 0, 1); ok {
		t.Error("estimated despite missing cache write rate")
	}
	enabled.Store(false)
	if _, ok := price(&host); ok {
		t.Error("used the cached list after opt-out")
	}
	host.Close()
	enabled.Store(true)
	var next Host
	next.UseNushi(nil, wishes)
	t.Cleanup(next.Close)
	next.RefreshPrices(t.Context())
	if got, ok := price(&next); !ok || got != 0.5 || requests.Load() != 1 {
		t.Errorf("after restart: %v, %v, %d requests", got, ok, requests.Load())
	}
}
