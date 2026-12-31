package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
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

func changed(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func text(n sql.NullString) string { return n.String }

func requireExisting(res sql.Result, err error) error {
	ok, err := changed(res, err)
	if err == nil && !ok {
		return ErrNotFound
	}
	return err
}

func requireCurrentVersion(res sql.Result, err error) error {
	ok, err := changed(res, err)
	if err == nil && !ok {
		return ErrConflict
	}
	return err
}

type scanner interface{ Scan(...any) error }

func queryList[T any](ctx context.Context, q Q, scan func(scanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func insertedID(res sql.Result, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func rowError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

type jsonArray[T any] []T

func (a *jsonArray[T]) Scan(src any) error {
	if src == nil {
		*a = nil
		return nil
	}
	text, ok := src.(string)
	if !ok {
		return errors.New("expected a JSON array from SQLite")
	}
	return json.Unmarshal([]byte(text), a)
}

func exec(ctx context.Context, q Q, query string, args ...any) error {
	_, err := q.ExecContext(ctx, query, args...)
	return err
}
