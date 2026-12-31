package database

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// An agent's limits are kept across opens as they were last set, each
// window of each limit, and another agent's stay.
func TestLimits(t *testing.T) {
	d, path := open(t)
	ctx := t.Context()
	seen, resets := time.UnixMilli(1_798_700_000_123), time.UnixMilli(1_798_710_000_000)
	claude := []model.Limit{{Agent: "claude", Kind: "five_hour", Window: 5 * time.Hour, Status: "allowed_warning", Utilization: new(0.9), ResetsAt: resets, Seen: seen}}
	testcheck.NoErr(t, d.SetLimits(ctx, "claude", claude))
	testcheck.NoErr(t, d.SetLimits(ctx, "codex", []model.Limit{{ID: "old", Kind: "primary", Seen: seen}}))
	codex := []model.Limit{
		{Agent: "codex", ID: "codex", Kind: "primary", Window: 5 * time.Hour, Utilization: new(0.0), ResetsAt: resets, Seen: seen},
		{Agent: "codex", ID: "codex", Kind: "secondary", Window: 7 * 24 * time.Hour, Seen: seen},
		{Agent: "codex", ID: "sourdough", Name: "Sourdough", Kind: "primary", Seen: seen},
	}
	testcheck.NoErr(t, d.SetLimits(ctx, "codex", codex))
	testcheck.NoErr(t, d.Close())
	d, err := Open(path)
	testcheck.NoErr(t, err)
	t.Cleanup(func() { _ = d.Close() })
	got, err := d.Limits(ctx)
	testcheck.NoErr(t, err)
	if want := slices.Concat(claude, codex); !reflect.DeepEqual(got, want) {
		t.Errorf("limits %s", testcheck.JSON(t, got))
	}
	testcheck.NoErr(t, d.SetLimits(ctx, "codex", nil))
	if got, err := d.Limits(ctx); err != nil || !reflect.DeepEqual(got, claude) {
		t.Errorf("after a sign-out: %s, %v", testcheck.JSON(t, got), err)
	}
}

// The limits an older daemon kept start the new table, but for one of no
// window, and the older daemon's table stays for it.
func TestLimitsOfAnOlderDaemon(t *testing.T) {
	d, path := open(t)
	_, err := d.db.Exec(`DROP TABLE account_limits; DELETE FROM meta WHERE key = 'account_limits';
		INSERT INTO limits (agent, kind, status, seen) VALUES ('claude', '', 'allowed', 1000), ('claude', 'seven_day_opus', 'allowed', 2000);
		INSERT INTO limits (agent, kind, status, utilization, resets_at, seen) VALUES ('claude', 'five_hour', 'allowed_warning', 0.9, 5000, 1000)`)
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, d.Close())
	for range 2 { // the second open finds the step done
		d, err = Open(path)
		testcheck.NoErr(t, err)
		got, err := d.Limits(t.Context())
		testcheck.NoErr(t, err)
		want := []model.Limit{
			{Agent: "claude", Kind: "five_hour", Window: 5 * time.Hour, Status: "allowed_warning", Utilization: new(0.9), ResetsAt: time.UnixMilli(5000), Seen: time.UnixMilli(1000)},
			{Agent: "claude", Kind: "seven_day_opus", Window: 7 * 24 * time.Hour, Status: "allowed", Seen: time.UnixMilli(2000)},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("limits %s", testcheck.JSON(t, got))
		}
		var old int
		testcheck.NoErr(t, d.db.QueryRow(`SELECT COUNT(*) FROM limits`).Scan(&old))
		if old != 3 {
			t.Errorf("%d rows left to an older daemon", old)
		}
		testcheck.NoErr(t, d.Close())
	}
}
