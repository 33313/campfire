package require

import (
	"database/sql"
	"testing"
)

func NoError(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type executor interface {
	Exec(string, ...any) (sql.Result, error)
}

func Exec(t testing.TB, db executor, query string, args ...any) {
	t.Helper()
	_, err := db.Exec(query, args...)
	NoError(t, err)
}
