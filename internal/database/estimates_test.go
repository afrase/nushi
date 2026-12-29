package database

import (
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// Neither rows from before estimates nor a later insert from an older
// daemon can appear as a known price. The upgrade keeps version 1 usable.
func TestUsageAddsEstimatesToOldDatabase(t *testing.T) {
	d, path := open(t)
	_, err := d.db.Exec(`ALTER TABLE turns DROP COLUMN estimated_usd;
		DELETE FROM meta WHERE key = 'turn_estimate_usd'`)
	testcheck.NoErr(t, err)
	old := `INSERT INTO turns(at, chat, agent, ending) VALUES (1, 'chat', 'old', 'turn')`
	_, err = d.db.Exec(old)
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, d.Close())
	d, err = Open(path)
	testcheck.NoErr(t, err)
	t.Cleanup(func() { _ = d.Close() })
	_, err = d.db.Exec(old)
	testcheck.NoErr(t, err)
	r, err := d.Usage(t.Context(), time.Time{}, time.Time{}, time.UTC, 1)
	testcheck.NoErr(t, err)
	if r.Totals.Estimate != nil || r.Totals.Turns != 2 || !slices.Equal(r.NoCost, []string{"old"}) {
		t.Fatalf("legacy rows: %s", testcheck.JSON(t, r))
	}
}

// Estimates count towards ranking, not towards reported spend. A single
// turn can have both when only some requests had a reported price.
func TestUsageEstimates(t *testing.T) {
	d, _ := open(t)
	ctx := t.Context()
	at := time.Now()
	mixed := row(at, "mixed", "baker", 0.25, 1)
	mixed.Estimate = new(0.50)
	only := row(at, "only", "miller", 0, 1)
	only.Estimate, only.Currency = new(0.625), ""
	zero := row(at, "zero", "grower", 0, 1)
	zero.Estimate = new(0.0)
	testcheck.NoErr(t, d.AddUsage(ctx, []model.UsageRow{mixed, only, zero, row(at, "paid", "shop", 0.5, 1)}))
	r, err := d.Usage(ctx, time.Time{}, time.Time{}, time.UTC, 2)
	testcheck.NoErr(t, err)
	if len(r.NoCost) != 0 || len(r.Chats) != 2 || r.Chats[0].ID != "mixed" || r.Chats[1].ID != "only" {
		t.Fatalf("missing and ranked: %s", testcheck.JSON(t, r))
	}
	for _, total := range []model.UsageTotals{r.Totals, r.Days[0].UsageTotals} {
		if total.Estimate == nil || *total.Estimate != 1.125 || total.Cost["USD"] != 0.75 {
			t.Errorf("totals: %s", testcheck.JSON(t, total))
		}
	}
	for _, groups := range [][]model.UsageGroup{r.Agents, r.Models, r.Folders} {
		for i, want := range []float64{0.5, 0, 0.625} {
			if v := groups[i].Estimate; v == nil || *v != want {
				t.Errorf("estimate %s, want %v", testcheck.JSON(t, groups[i]), want)
			}
		}
		if groups[2].Cost != nil || groups[3].Estimate != nil {
			t.Errorf("incorrect sources: %s", testcheck.JSON(t, groups))
		}
	}
}

func TestCostliestDoesNotAddDifferentCurrencies(t *testing.T) {
	d, _ := open(t)
	ctx := t.Context()
	at := time.Now()
	other := row(at, "mixed", "mill", 4, 1)
	other.Currency = "EUR"
	also := row(at, "mixed", "mill", 0, 1)
	also.Estimate = new(3.0)
	usd := row(at, "usd", "oven", 5, 1)
	testcheck.NoErr(t, d.AddUsage(ctx, []model.UsageRow{other, also, usd}))
	check := func(first string) {
		t.Helper()
		for _, top := range []int{1, 2} {
			r, err := d.Usage(ctx, time.Time{}, time.Time{}, time.UTC, top)
			testcheck.NoErr(t, err)
			if len(r.Chats) != top || r.Chats[0].ID != first {
				t.Errorf("top %d: %s, want %s first", top, testcheck.JSON(t, r.Chats), first)
			}
		}
	}
	check("usd") // 5 USD outranks 3 USD, not 3 USD plus 4 EUR
	testcheck.NoErr(t, d.AddUsage(ctx, []model.UsageRow{other}))
	check("mixed") // both totals are 8, EUR sorts first
}
