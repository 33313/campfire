package store

import (
	"context"
	"database/sql"
)

type Q interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func null[T comparable](v T) any {
	var zero T
	if v == zero {
		return nil
	}
	return v
}

func text(n sql.NullString) string { return n.String }

func num(n sql.NullInt64) int64 { return n.Int64 }
