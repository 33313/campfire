package store

import (
	"context"
	"database/sql"
	"errors"
)

// AutomaticUpdates is what an instance administrator set, and whether one
// has: with no row, set is false.
func AutomaticUpdates(ctx context.Context, q Q) (on, set bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT automatic_updates FROM instance_settings`).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	return on, err == nil, err
}

func SetAutomaticUpdates(ctx context.Context, q Q, on bool) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO instance_settings (id, automatic_updates) VALUES (1, ?)
		ON CONFLICT (id) DO UPDATE SET automatic_updates = excluded.automatic_updates`, on)
	return err
}
