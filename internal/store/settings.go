package store

import (
	"context"
	"database/sql"
	"errors"
)

func AutomaticUpdates(ctx context.Context, q Q) (on, set bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT automatic_updates FROM instance_settings`).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	return on, err == nil, err
}

type InstanceCounts struct {
	Accounts    int64 `json:"accounts"`
	Teams       int64 `json:"teams"`
	AgentTokens int64 `json:"agentTokens"`
	Forges      int64 `json:"forges"`
}

func CountInstance(ctx context.Context, q Q) (n InstanceCounts, err error) {
	err = q.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM users), (SELECT count(*) FROM teams),
		       (SELECT count(*) FROM agent_tokens WHERE revoked_at IS NULL), (SELECT count(*) FROM forges)`).
		Scan(&n.Accounts, &n.Teams, &n.AgentTokens, &n.Forges)
	return n, err
}

func SetAutomaticUpdates(ctx context.Context, q Q, on bool) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO instance_settings (id, automatic_updates) VALUES (1, ?)
		ON CONFLICT (id) DO UPDATE SET automatic_updates = excluded.automatic_updates`, on)
	return err
}
