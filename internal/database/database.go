// Package database is the daemon's SQLite database: one file in the data
// folder, through modernc.org/sqlite (pure Go, so Linux's and Windows's
// builds stay without cgo; ADR 0136). Settings and chats' records stay
// JSON files (internal/store); what is better asked than read whole, such
// as each turn's usage, is kept here.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"time"

	_ "modernc.org/sqlite" // the "sqlite" driver
)

// DB is the open database.
type DB struct {
	db    *sql.DB
	began time.Time // when it was made (began)
}

// busyTimeout is how long a write waits for another's lock before failing.
const busyTimeout = 5 * time.Second

// Open opens the database at path, making it (only the user may read it)
// and bringing its tables up to date as needed.
func Open(path string) (*DB, error) {
	// The file first, so it is the user's alone: SQLite gives its WAL
	// files the same permissions.
	if err := registerDay(); err != nil {
		return nil, fmt.Errorf("opening the database: %w", err)
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // the data folder's, main's choice

	if err != nil {
		return nil, fmt.Errorf("making the database: %w", err)
	}
	_ = f.Close()
	q := url.Values{}
	for _, p := range []string{"journal_mode(WAL)", "synchronous(NORMAL)", "busy_timeout(" + strconv.Itoa(int(busyTimeout.Milliseconds())) + ")", "foreign_keys(ON)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")                      // a write takes the lock as it begins, so two never deadlock upgrading
	db, err := sql.Open("sqlite", path+"?"+q.Encode()) // a plain path, Windows's too; the driver reads the query

	if err != nil {
		return nil, fmt.Errorf("opening the database: %w", err)
	}
	d := &DB{db: db}
	if err := d.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := d.repair(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	var began int64
	if err := db.QueryRowContext(context.Background(), `SELECT value FROM meta WHERE key = 'began'`).Scan(&began); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("reading the database: %w", err)
	}
	d.began = time.UnixMilli(began)
	return d, nil
}

// Close closes the database.
func (d *DB) Close() error { return d.db.Close() }

// Began is when the database was made: usage before it wasn't kept.
func (d *DB) Began() time.Time { return d.began }

// migrations make the tables, one step per version (PRAGMA user_version):
// a later feature adds its own at the end, and never changes one that
// shipped.
var migrations = []string{
	// 1: what each turn used, account limits, and when the database began.
	`CREATE TABLE meta (key TEXT PRIMARY KEY, value ANY NOT NULL) STRICT;
	INSERT INTO meta (key, value) VALUES ('began', CAST(unixepoch('subsec') * 1000 AS INTEGER));
	CREATE TABLE turns (
		id          INTEGER PRIMARY KEY,
		at          INTEGER NOT NULL,           -- when the turn ended, ms since the epoch
		chat        TEXT NOT NULL,              -- the stored chat's id (a side chat's chat's)
		side        INTEGER NOT NULL DEFAULT 0, -- a side chat's turn
		agent       TEXT NOT NULL,
		model       TEXT NOT NULL DEFAULT '',
		folder      TEXT NOT NULL DEFAULT '',   -- the project's folder: a worktree's repository's
		ending      TEXT NOT NULL,              -- model.UsageEnd
		input       INTEGER NOT NULL DEFAULT 0,
		output      INTEGER NOT NULL DEFAULT 0,
		cache_read  INTEGER NOT NULL DEFAULT 0,
		cache_write INTEGER NOT NULL DEFAULT 0,
		cost        REAL NOT NULL DEFAULT 0,    -- the turn's own
		currency    TEXT NOT NULL DEFAULT '',
		costed      INTEGER NOT NULL DEFAULT 0, -- the agent reports a cost
		total       REAL NOT NULL DEFAULT 0     -- the session's total cost was measured against
	) STRICT;
	CREATE INDEX turns_at ON turns (at);
	CREATE INDEX turns_chat ON turns (chat, side, id);
	CREATE TABLE limits (
		agent       TEXT NOT NULL,
		kind        TEXT NOT NULL,
		status      TEXT NOT NULL,
		utilization REAL,
		resets_at   INTEGER,                    -- ms since the epoch
		seen        INTEGER NOT NULL,
		PRIMARY KEY (agent, kind)
	) STRICT;`,
}

// compatible changes run once, marked in meta. Only repairs and additions
// that keep old queries and inserts working belong here. A version step
// would shut earlier daemons out of usage altogether (ADR 0136). Append
// only; never change a step that shipped.
var compatible = []struct{ key, sql string }{
	// Ante's input was kept as Ante reports it, the whole prompt with the
	// cache's tokens in it (docs/facts/ante.md), so the Usage page counted
	// its cache twice. The daemon takes them out of a turn's input now
	// (HarnessInfo.CacheInInput), and the rows kept before have them
	// taken out here: where the input could hold the cache, the rule the
	// daemon keeps. Every row before this ran is as Ante reported it, an
	// older daemon's too, whichever build its bridge was.
	{"ante_cache_out", `UPDATE turns SET input = input - cache_read - cache_write
		WHERE agent = 'ante' AND cache_read + cache_write > 0 AND input >= cache_read + cache_write`},
	// Older daemons name every column they insert. Their turns and those
	// already stored have no estimate, not a zero price.
	{"turn_estimate_usd", `ALTER TABLE turns ADD COLUMN estimated_usd REAL`},
	// An account can have several limits, each with windows of the same
	// kinds, which the key of the limits table can't tell apart (ADR
	// 0183). Older daemons go on with that table; its rows start this one,
	// but for those of no window, which had nothing to show.
	{"account_limits", `CREATE TABLE account_limits (
		agent       TEXT NOT NULL,
		id          TEXT NOT NULL,              -- the limit, as the agent names it
		kind        TEXT NOT NULL,              -- its window, as the agent names it
		name        TEXT NOT NULL,
		minutes     INTEGER NOT NULL,           -- the window's length, 0 when not known
		status      TEXT NOT NULL,
		utilization REAL,
		resets_at   INTEGER,                    -- ms since the epoch
		seen        INTEGER NOT NULL,           -- when the agent reported it
		PRIMARY KEY (agent, id, kind)
	) STRICT;
	INSERT INTO account_limits (agent, id, kind, name, minutes, status, utilization, resets_at, seen)
		SELECT agent, '', kind, '', CASE WHEN kind = 'five_hour' THEN 300 WHEN kind LIKE 'seven_day%' THEN 10080 ELSE 0 END, status, utilization, resets_at, seen
		FROM limits WHERE kind != ''`},
}

// repair runs each compatible change missing from this file in one
// transaction with the marks that say they have.
func (d *DB) repair(ctx context.Context) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("opening the database: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, r := range compatible {
		var done int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM meta WHERE key = ?`, r.key).Scan(&done); err != nil {
			return fmt.Errorf("reading the database's repairs: %w", err)
		}
		if done > 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, r.sql); err != nil {
			return fmt.Errorf("repairing the database (%s): %w", r.key, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES (?, CAST(unixepoch('subsec') * 1000 AS INTEGER))`, r.key); err != nil {
			return fmt.Errorf("repairing the database (%s): %w", r.key, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("repairing the database: %w", err)
	}
	return nil
}

// migrate brings the tables to the latest version, in one transaction.
func (d *DB) migrate(ctx context.Context) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("opening the database: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var v int
	if err := tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v); err != nil {
		return fmt.Errorf("reading the database's version: %w", err)
	}
	if v > len(migrations) {
		return fmt.Errorf("the database is version %d, newer than this daemon's %d", v, len(migrations))
	}
	if v == len(migrations) {
		return nil
	}
	for i := v; i < len(migrations); i++ {
		if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
			return fmt.Errorf("updating the database to version %d: %w", i+1, err)
		}
	}
	// PRAGMA takes no parameter; the number is ours.
	if _, err := tx.ExecContext(ctx, `PRAGMA user_version = `+strconv.Itoa(len(migrations))); err != nil {
		return fmt.Errorf("updating the database's version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("updating the database: %w", err)
	}
	return nil
}
