package backup

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/33313/campfire/internal/require"
	"github.com/33313/campfire/internal/store"
)

func testMedia(t testing.TB, db *store.DB, id, chunks int) string {
	t.Helper()
	tx, err := db.W.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	require.Exec(t, tx, `INSERT OR IGNORE INTO users (id,username,username_folded,password_hash,created_at)
		VALUES (1,'marta','marta','x',1)`)
	require.Exec(t, tx, `INSERT INTO media (id,uploader_id,filename,content_type,size,status,created_at)
		VALUES (?,1,'recording.webm','video/webm',?,'pending',1)`, id, chunks*store.MediaChunkSize)
	hash := sha256.New()
	data := bytes.Repeat([]byte{byte(id)}, store.MediaChunkSize)
	for part := range chunks {
		data[0] = byte(part)
		hash.Write(data)
		require.NoError(t, store.PutChunk(t.Context(), tx, int64(id), part, data))
	}
	digest := fmt.Sprintf("%x", hash.Sum(nil))
	require.Exec(t, tx, `UPDATE media SET digest=?,status='ready' WHERE id=?`, digest, id)
	require.NoError(t, tx.Commit())
	return digest
}

func TestDamagedUploadDoesNotPreventRecordBackup(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "source.db"))
	require.NoError(t, err)
	defer db.Close()
	seed(t, db, "preserve")
	testMedia(t, db, 1, 4)
	testMedia(t, db, 2, 1)
	require.Exec(t, db.W, `UPDATE media_chunks SET data=zeroblob(length(data)) WHERE media_id=2`)
	snap, err := Take(t.Context(), db, t.TempDir())
	if !errors.Is(err, errMediaUnavailable) || snap.Verified || len(snap.Missing) != 1 || snap.Missing[0] != 2 {
		t.Fatalf("snapshot: %+v %v", snap, err)
	}
	target := filepath.Join(t.TempDir(), "recovered.db")
	if _, err := RestoreWithMedia(snap.Path, target, true); err != nil {
		t.Fatal(err)
	}
	checkRecovery(t, target, 1)
}

func TestMediaSnapshots(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "source.db"))
	require.NoError(t, err)
	defer db.Close()
	seed(t, db, "preserve")
	digest := testMedia(t, db, 1, 4)
	dir := t.TempDir()
	first, err := Take(t.Context(), db, dir)
	require.NoError(t, err)
	other := testMedia(t, db, 2, 1)
	second, err := Take(t.Context(), db, dir)
	require.NoError(t, err)
	a, err := os.Stat(filepath.Join(first.Path+".media", digest))
	require.NoError(t, err)
	b, err := os.Stat(filepath.Join(second.Path+".media", digest))
	if err != nil || !os.SameFile(a, b) {
		t.Fatalf("unchanged media was copied: %v", err)
	}
	require.NoError(t, Prune(dir, 1))
	copyDir := t.TempDir()
	require.NoError(t, CopyAll(dir, copyDir))
	target := filepath.Join(t.TempDir(), "restored.db")
	require.NoError(t, Restore(filepath.Join(copyDir, filepath.Base(second.Path)), target))
	checkRecovery(t, target, 2)
	require.NoError(t, os.WriteFile(filepath.Join(second.Path+".media", other), make([]byte, store.MediaChunkSize), 0o600))
	if err := Restore(second.Path, target); !errors.Is(err, errMediaUnavailable) {
		t.Fatalf("accepted corrupted content: %v", err)
	}
	checkRecovery(t, target, 2)
	missing, err := RestoreWithMedia(second.Path, target, true)
	if err != nil || len(missing) != 1 || missing[0] != 2 {
		t.Fatalf("partial restore: %v %v", missing, err)
	}
	checkRecovery(t, target, 1)
	require.NoError(t, os.Remove(filepath.Join(second.Path+".media", digest)))
	if err := Restore(second.Path, target); !errors.Is(err, errMediaUnavailable) {
		t.Fatalf("accepted missing content: %v", err)
	}
	missing, err = RestoreWithMedia(second.Path, target, true)
	if err != nil || len(missing) != 2 {
		t.Fatalf("records-only restore: %v %v", missing, err)
	}
	checkRecovery(t, target, 0)
	repaired, err := Take(t.Context(), db, dir)
	require.NoError(t, err)
	require.NoError(t, Restore(repaired.Path, target))
	checkRecovery(t, target, 2)
}

func checkRecovery(t *testing.T, path string, expected int) {
	t.Helper()
	db, err := store.Open(path)
	require.NoError(t, err)
	defer db.Close()
	if got := labels(t, db); len(got) != 1 || got[0] != "preserve" {
		t.Fatal(got)
	}
	var ready, chunks int
	if err := db.R.QueryRow(`SELECT count(*),(SELECT count(*) FROM media_chunks) FROM media WHERE status='ready'`).
		Scan(&ready, &chunks); err != nil || ready != expected || chunks != []int{0, 4, 5}[expected] {
		t.Fatalf("restored %d media and %d parts: %v", ready, chunks, err)
	}
}

func BenchmarkMediaRecovery(b *testing.B) {
	for range b.N {
		dir := b.TempDir()
		db, err := store.Open(filepath.Join(dir, "source.db"))
		require.NoError(b, err)
		defer db.Close()
		const size = 500 << 20
		var digests []string
		for i := 1; i <= 2; i++ {
			digests = append(digests, testMedia(b, db, i, size/store.MediaChunkSize))
		}
		snaps := filepath.Join(dir, "snapshots")
		start := time.Now()
		snap, err := Take(b.Context(), db, snaps)
		require.NoError(b, err)
		b.Logf("first snapshot %s, records %d bytes", time.Since(start), snap.Size)
		start = time.Now()
		for range 13 {
			snap, err = Take(b.Context(), db, snaps)
			require.NoError(b, err)
		}
		b.Logf("13 more snapshots %s", time.Since(start))
		list, err := List(snaps)
		if err != nil || len(list) != 14 {
			b.Fatalf("snapshot count %d: %v", len(list), err)
		}
		var records int64
		for _, snap := range list {
			records += snap.Size
			for _, digest := range digests {
				a, err := os.Stat(filepath.Join(list[0].Path+".media", digest))
				require.NoError(b, err)
				z, err := os.Stat(filepath.Join(snap.Path+".media", digest))
				if err != nil || !os.SameFile(a, z) {
					b.Fatalf("media not shared: %v", err)
				}
			}
		}
		b.Logf("14 snapshots: %d bytes of records and %d shared bytes", records, 2*size)
		start = time.Now()
		done := make(chan error, 2)
		for i := int64(1); i <= 2; i++ {
			go func() {
				n, err := io.Copy(io.Discard, store.MediaReader(b.Context(), db.R, i, size))
				if n != size && err == nil {
					err = io.ErrUnexpectedEOF
				}
				done <- err
			}()
		}
		require.NoError(b, db.Write(b.Context(), func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT INTO labels(name,name_folded,created_at) VALUES('new','new',1)`)
			return err
		}))
		b.Logf("write during reads %s", time.Since(start))
		for range 2 {
			require.NoError(b, <-done)
		}
		b.Logf("concurrent reads %s", time.Since(start))
		start = time.Now()
		require.NoError(b, Restore(snap.Path, filepath.Join(dir, "restore.db")))
		b.Logf("restore %s", time.Since(start))
	}
}
