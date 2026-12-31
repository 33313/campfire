package core

import (
	"strings"
	"testing"

	"github.com/33313/campfire/internal/require"
)

func TestEveryUniqueIndexHasAConflictMessage(t *testing.T) {
	f := newFixture(t)
	rows, err := f.DB.R.Query(`
		SELECT t.name, (SELECT group_concat(t.name || '.' || c.name, ', ') FROM pragma_index_info(i.name) c)
		FROM sqlite_schema t, pragma_index_list(t.name) i
		WHERE t.type = 'table' AND i."unique" AND i.origin IN ('c', 'u')`)
	require.NoError(t, err)
	defer rows.Close()
	indexes := 0
	for rows.Next() {
		var table, columns string
		require.NoError(t, rows.Scan(&table, &columns))
		indexes++
		message, ok := takenMessages[columns]
		if !ok {
			t.Errorf("a conflict on %s has no message; add one to takenMessages", columns)
		}
		if strings.Contains(message, "_") || strings.Contains(message, table+".") {
			t.Errorf("the message for %s names a column: %q", columns, message)
		}
	}
	if err := rows.Err(); err != nil || indexes != len(takenMessages) {
		t.Fatalf("%d unique indexes and %d messages: %v", indexes, len(takenMessages), err)
	}
}
