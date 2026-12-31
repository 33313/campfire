package backup

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/33313/campfire/internal/require"
	"github.com/33313/campfire/internal/store"
)

func TestReplicaRestoresToAMoment(t *testing.T) {
	if testing.Short() {
		t.Skip("waits on replication")
	}
	if runtime.GOOS == "windows" {
		t.Skip("litestream syncs the restored file's directory, which Windows refuses")
	}
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "100%20 #1?")
	require.NoError(t, os.Mkdir(dir, 0o700))
	path, replica := filepath.Join(dir, "campfire.db"), filepath.Join(dir, "replica")
	db, err := store.Open(path)
	require.NoError(t, err)
	defer db.Close()
	require.Exec(t, db.W, `CREATE TABLE t (n INTEGER, pad BLOB)`)
	stop, err := Replicate(ctx, path, replica, time.Hour, 24*time.Hour)
	require.NoError(t, err)

	batch := func(from int) {
		for n := from; n < from+3000; n++ {
			require.Exec(t, db.W, `INSERT INTO t VALUES (?, randomblob(4000))`, n)
		}
		require.Exec(t, db.W, `PRAGMA wal_checkpoint(PASSIVE)`)
	}
	replicated := func() time.Time {
		t.Helper()
		wrote := time.Now()
		for deadline := wrote.Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			if _, to, err := Window(ctx, replica); err == nil && to.After(wrote) {
				return to
			}
		}
		t.Fatal("the replica did not catch up")
		return time.Time{}
	}

	batch(0)
	replicated()
	time.Sleep(time.Second)
	between := time.Now()
	time.Sleep(time.Second)
	batch(3000)
	replicated()
	require.NoError(t, stop(ctx))

	for _, tc := range []struct {
		at   time.Time
		want int
	}{{between, 3000}, {time.Time{}, 6000}} {
		target := filepath.Join(dir, fmt.Sprintf("restored-%d.db", tc.want))
		require.NoError(t, RestoreAt(ctx, replica, tc.at, target))
		got, err := sql.Open("sqlite", store.FileURI(target, "mode=ro"))
		require.NoError(t, err)
		var rows, last int
		require.NoError(t, got.QueryRow(`SELECT count(*), max(n) FROM t`).Scan(&rows, &last))
		got.Close()
		if rows != tc.want || last != tc.want-1 {
			t.Errorf("restored to %v: %d rows up to %d, want %d", tc.at, rows, last, tc.want)
		}
	}

	if err := RestoreAt(ctx, replica, between.Add(-time.Hour), filepath.Join(t.TempDir(), "x.db")); err == nil {
		t.Error("a moment before the replica began was restored to")
	}
}
