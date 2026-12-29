package backup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/33313/campfire/internal/store"
)

type medium struct {
	id     int64
	digest string
	size   int64
}

func mediaFiles(path string) ([]string, error) {
	dir := path + ".media"
	stat, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !stat.IsDir() {
		return nil, fmt.Errorf("expected a media directory at %s", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		name := entry.Name()
		if _, err := hex.DecodeString(name); err != nil || len(name) != 64 || !entry.Type().IsRegular() {
			return nil, fmt.Errorf("unexpected entry %s in %s", name, dir)
		}
		files = append(files, name)
	}
	return files, nil
}

func snapshotMedia(ctx context.Context, tx *sql.Tx, visit func(medium) error) error {
	var last int64
	for {
		var m medium
		err := tx.QueryRowContext(ctx, `SELECT id, digest, size FROM snapshot_media WHERE id > ? ORDER BY id LIMIT 1`, last).
			Scan(&m.id, &m.digest, &m.size)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := hex.DecodeString(m.digest); err != nil || len(m.digest) != 64 || m.size < 0 {
			return fmt.Errorf("invalid snapshot entry for media %d", m.id)
		}
		if err := visit(m); err != nil {
			return fmt.Errorf("media %d: %w", m.id, err)
		}
		last = m.id
	}
}

func snapshotSource(path string) string {
	if len(path) >= 3 && path[1:3] == ":/" {
		path = "/" + path
	}
	src := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	return src.String()
}

func snapshotRecords(ctx context.Context, db *store.DB, dest string, previous []Snapshot) error {
	out, err := sql.Open("sqlite", dest)
	if err != nil {
		return err
	}
	defer out.Close()
	conn, err := out.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	src := snapshotSource(filepath.ToSlash(db.Path))
	if _, err := tx.ExecContext(ctx, `ATTACH DATABASE ? AS live`, src); err != nil {
		return err
	}
	if err := copyRecords(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE snapshot_media AS SELECT id, digest, size FROM media WHERE status = 'ready';
		CREATE UNIQUE INDEX snapshot_media_id ON snapshot_media (id);
		UPDATE media SET status = 'missing' WHERE status IN ('ready', 'pending')`); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	files, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer files.Rollback()
	var failed error
	err = snapshotMedia(ctx, files, func(m medium) error {
		if err := exportMedium(ctx, files, m, dest+".media", previous); err != nil {
			os.Remove(filepath.Join(dest+".media", m.digest))
			if failed == nil {
				failed = fmt.Errorf("media %d: %w", m.id, err)
			}
		}
		return ctx.Err()
	})
	if err != nil {
		return err
	}
	if failed != nil {
		return fmt.Errorf("%w: %w", errMediaUnavailable, failed)
	}
	return nil
}

func copyRecords(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT type, name, sql FROM live.sqlite_schema
		WHERE sql IS NOT NULL AND name NOT LIKE 'sqlite_%' ORDER BY type DESC, rowid`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var statements []string
	for rows.Next() {
		var kind, name, ddl string
		if err := rows.Scan(&kind, &name, &ddl); err != nil {
			return err
		}
		statements = append(statements, ddl)
		if kind == "table" && name != "media_chunks" {
			table := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
			statements = append(statements, `INSERT INTO main.`+table+` SELECT * FROM live.`+table)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, stmt := range statements {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM main.sqlite_sequence;
		INSERT INTO main.sqlite_sequence SELECT * FROM live.sqlite_sequence;
		PRAGMA main.user_version = %d`, store.Version()))
	return err
}

func exportMedium(ctx context.Context, tx *sql.Tx, m medium, dir string, previous []Snapshot) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, m.digest)
	if regularFile(path, m.size) {
		return nil
	}
	for _, snap := range previous {
		src := filepath.Join(snap.Path+".media", m.digest)
		if !regularFile(src, m.size) || os.Link(src, path) != nil {
			continue
		}
		if validDigest(ctx, path, m.digest) {
			return nil
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		break
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	hash := sha256.New()
	rows, err := tx.QueryContext(ctx, `SELECT part, data FROM live.media_chunks WHERE media_id = ? ORDER BY part`, m.id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var size int64
	for rows.Next() {
		var part int64
		var data []byte
		if err := rows.Scan(&part, &data); err != nil {
			return err
		}
		if part*store.MediaChunkSize != size {
			return errors.New("incomplete media")
		}
		if _, err := f.Write(data); err != nil {
			return err
		}
		hash.Write(data)
		size += int64(len(data))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if size != m.size || hex.EncodeToString(hash.Sum(nil)) != m.digest {
		return errors.New("media checksum mismatch")
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

func regularFile(path string, size int64) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() == size
}

func validDigest(ctx context.Context, path, digest string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	hash := sha256.New()
	for ctx.Err() == nil {
		_, err := io.CopyN(hash, f, 1<<20)
		if err != nil {
			return err == io.EOF && hex.EncodeToString(hash.Sum(nil)) == digest
		}
	}
	return false
}

func recoverMedia(work, source string, partial bool) ([]int64, error) {
	db, err := sql.Open("sqlite", work)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var manifest int
	if err := tx.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name = 'snapshot_media'`).Scan(&manifest); err != nil || manifest == 0 {
		return nil, err
	}
	var missing []int64
	ctx := context.Background()
	err = snapshotMedia(ctx, tx, func(m medium) error {
		if _, err := tx.Exec(`SAVEPOINT restore_file`); err != nil {
			return err
		}
		if err := importMedium(tx, m, filepath.Join(source+".media", m.digest)); err != nil {
			if !partial || !errors.Is(err, errMediaUnavailable) {
				return err
			}
			if _, err := tx.Exec(`ROLLBACK TO restore_file`); err != nil {
				return err
			}
			missing = append(missing, m.id)
		}
		_, err := tx.Exec(`RELEASE restore_file`)
		return err
	})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`DROP TABLE snapshot_media`); err != nil {
		return nil, err
	}
	return missing, tx.Commit()
}

var errMediaUnavailable = errors.New("missing or damaged media")

func MissingMedia(ctx context.Context, path string, deep bool) ([]int64, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return checkMedia(ctx, db, path, deep)
}

func checkMedia(ctx context.Context, db *sql.DB, path string, deep bool) ([]int64, error) {
	var missing []int64
	err := visitMedia(ctx, db, func(m medium) error {
		file := filepath.Join(path+".media", m.digest)
		if !regularFile(file, m.size) || deep && !validDigest(ctx, file, m.digest) {
			missing = append(missing, m.id)
		}
		return ctx.Err()
	})
	return missing, err
}

func visitMedia(ctx context.Context, db *sql.DB, visit func(medium) error) error {
	var manifest int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE name='snapshot_media'`).Scan(&manifest); err != nil || manifest == 0 {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return snapshotMedia(ctx, tx, visit)
}

func importMedium(tx *sql.Tx, m medium, path string) error {
	if !regularFile(path, m.size) {
		return errMediaUnavailable
	}
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("%w: %w", errMediaUnavailable, err)
	}
	defer f.Close()
	hash := sha256.New()
	buf := make([]byte, store.MediaChunkSize)
	for off := int64(0); off < m.size; off += store.MediaChunkSize {
		data := buf[:min(int64(len(buf)), m.size-off)]
		if _, err := io.ReadFull(f, data); err != nil {
			return fmt.Errorf("%w: %v", errMediaUnavailable, err)
		}
		hash.Write(data)
		if err := store.PutChunk(context.Background(), tx, m.id, int(off/store.MediaChunkSize), data); err != nil {
			return err
		}
	}
	if hex.EncodeToString(hash.Sum(nil)) != m.digest {
		return errMediaUnavailable
	}
	var id int64
	return tx.QueryRow(`UPDATE media SET status = 'ready' WHERE id = ? AND size = ? AND digest = ? RETURNING id`,
		m.id, m.size, m.digest).Scan(&id)
}
