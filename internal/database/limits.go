package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// SetLimits keeps limits as all there are of agent's account limits, in
// place of those kept before.
func (d *DB) SetLimits(ctx context.Context, agent string, limits []model.Limit) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("keeping limits: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM account_limits WHERE agent = ?`, agent); err != nil {
		return fmt.Errorf("keeping limits: %w", err)
	}
	for _, l := range limits {
		var resets sql.NullInt64
		if !l.ResetsAt.IsZero() {
			resets = sql.NullInt64{Int64: l.ResetsAt.UnixMilli(), Valid: true}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO account_limits (agent, id, kind, name, minutes, status, utilization, resets_at, seen) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			agent, l.ID, l.Kind, l.Name, int64(l.Window/time.Minute), l.Status, l.Utilization, resets, l.Seen.UnixMilli()); err != nil {
			return fmt.Errorf("keeping limits: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("keeping limits: %w", err)
	}
	return nil
}

// Limits are the account limits kept, by agent, each agent's as the usage
// feature orders them.
func (d *DB) Limits(ctx context.Context) ([]model.Limit, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT agent, id, kind, name, minutes, status, utilization, resets_at, seen FROM account_limits ORDER BY agent, name, id, minutes, kind`)
	if err != nil {
		return nil, fmt.Errorf("reading limits: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []model.Limit
	for rows.Next() {
		var l model.Limit
		var used sql.NullFloat64
		var resets sql.NullInt64
		var minutes, seen int64
		if err := rows.Scan(&l.Agent, &l.ID, &l.Kind, &l.Name, &minutes, &l.Status, &used, &resets, &seen); err != nil {
			return nil, fmt.Errorf("reading limits: %w", err)
		}
		l.Window, l.Seen = time.Duration(minutes)*time.Minute, time.UnixMilli(seen)
		if used.Valid {
			l.Utilization = &used.Float64
		}
		if resets.Valid {
			l.ResetsAt = time.UnixMilli(resets.Int64)
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading limits: %w", err)
	}
	return out, nil
}
