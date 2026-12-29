//go:build unix

package deshi

import (
	"context"

	harness "github.com/afrase/deshi"
)

// RefreshPrices runs in the background as agents that don't price
// individual requests start turns. They need no Deshi connection or key.
// Use a cached list even while the library refreshes an old one. It owns
// the daily check, retries and download, shared with Deshi itself.
func (h *Host) RefreshPrices(ctx context.Context) {
	if h.wished().Catalog == "" || !h.modelsDev() {
		return
	}
	h.mu.Lock()
	if h.loadingPrices {
		h.mu.Unlock()
		return
	}
	h.loadingPrices = true
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		h.loadingPrices = false
		h.mu.Unlock()
	}()
	lib, err := h.harness()
	if err != nil {
		return
	}
	h.keepPrices(lib)
	if lib.RefreshCatalog(ctx) == nil {
		h.keepPrices(lib)
	}
}

func (h *Host) keepPrices(lib *harness.Harness) {
	prices := lib.CatalogEstimator()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lib == lib {
		h.prices = prices
	}
}

// Estimate looks up the model locally. Turning the setting off takes
// effect even for a turn that began while a list was available.
func (h *Host) Estimate(model string, input, output, read, write int64) (float64, bool) {
	h.mu.Lock()
	prices, enabled := h.prices, h.wishes.ModelsDev
	h.mu.Unlock()
	if prices == nil || enabled == nil || !enabled() {
		return 0, false
	}
	return prices(model, input, output, read, write)
}
