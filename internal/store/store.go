package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

//go:embed schema.sql
var schema string

type DB struct {
	W    *sql.DB
	R    *sql.DB
	Path string
}

func Now() int64 { return time.Now().UnixMicro() }

func dsn(path string, readonly bool) string {
	pragmas := []string{
		"busy_timeout(10000)",
		"foreign_keys(1)",
		"journal_mode(WAL)",
		"synchronous(NORMAL)",
	}
	if readonly {
		pragmas = []string{"busy_timeout(10000)", "foreign_keys(1)"}
	}
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	if readonly {
		q.Set("mode", "ro")
	}
	return FileURI(path, q.Encode())
}

func FileURI(path, query string) string {
	return "file:" + (&url.URL{Path: path}).EscapedPath() + "?" + query
}

func Open(path string) (*DB, error) { return OpenMigrating(path, nil) }

func OpenMigrating(path string, snapshot func(db *DB, from int) error) (*DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := keepPrivate(abs); err != nil {
		return nil, fmt.Errorf("open %s: %w", abs, err)
	}

	w, err := sql.Open("sqlite", dsn(abs, false))
	if err != nil {
		return nil, err
	}
	w.SetMaxOpenConns(1)
	w.SetMaxIdleConns(1)
	w.SetConnMaxLifetime(0)

	if err := w.Ping(); err != nil {
		w.Close()
		return nil, fmt.Errorf("open %s: %w", abs, err)
	}

	db := &DB{W: w, Path: abs}
	if err := db.CheckRecords(context.Background()); err != nil {
		w.Close()
		return nil, err
	}
	if err := db.create(); err != nil {
		w.Close()
		return nil, err
	}
	if err := db.migrate(snapshot); err != nil {
		w.Close()
		return nil, err
	}

	r, err := sql.Open("sqlite", dsn(abs, true))
	if err != nil {
		w.Close()
		return nil, err
	}
	r.SetMaxOpenConns(8)
	r.SetMaxIdleConns(8)
	if err := r.Ping(); err != nil {
		w.Close()
		r.Close()
		return nil, err
	}
	db.R = r
	return db, nil
}

func keepPrivate(path string) error {
	created, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		return created.Close()
	}
	if !errors.Is(err, os.ErrExist) {
		return err
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		info, err := os.Stat(path + suffix)
		if err != nil || info.Mode().Perm()&0o077 == 0 {
			continue
		}
		if err := os.Chmod(path+suffix, info.Mode().Perm()&^0o077); err != nil {
			log.Printf("other users of this machine may be able to read the database: %v", err)
		}
	}
	return nil
}

func (d *DB) Close() error {
	var errs []error
	if d.R != nil {
		errs = append(errs, d.R.Close())
	}
	if d.W != nil {
		errs = append(errs, d.W.Close())
	}
	return errors.Join(errs...)
}

func (d *DB) CheckIntegrity(ctx context.Context) error {
	return d.integrity(ctx, `SELECT integrity_check FROM pragma_integrity_check WHERE integrity_check != 'ok' LIMIT 1`)
}

func (d *DB) CheckRecords(ctx context.Context) error {
	return d.integrity(ctx, `SELECT c.integrity_check FROM sqlite_schema s, pragma_integrity_check(s.name) c
		WHERE s.type = 'table' AND s.name != 'media_chunks' AND c.integrity_check != 'ok' LIMIT 1`)
}

func (d *DB) integrity(ctx context.Context, problem string) error {
	reader := d.R
	if reader == nil {
		reader = d.W
	}
	var result string
	err := reader.QueryRowContext(ctx, problem).Scan(&result)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("integrity check: %w", err)
	}
	return fmt.Errorf("database integrity check failed: %s", result)
}

func (d *DB) create() error {
	var tables, manifest int
	if err := d.W.QueryRow(`SELECT count(*), count(*) FILTER (WHERE name='snapshot_media') FROM sqlite_master WHERE type = 'table'`).Scan(&tables, &manifest); err != nil {
		return err
	}
	if manifest != 0 {
		return errors.New("this file is a records snapshot; run campfire restore before starting the server")
	}
	if tables > 0 {
		return nil
	}
	tx, err := d.W.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(schema + fmt.Sprintf("\nPRAGMA user_version = %d;", Version())); err != nil {
		tx.Rollback()
		return fmt.Errorf("schema: %w", err)
	}
	return tx.Commit()
}

var migrations = []string{`
ALTER TABLE users ADD COLUMN theme_settings TEXT NOT NULL DEFAULT '{}';
ALTER TABLE appearance ADD COLUMN theme_settings TEXT NOT NULL DEFAULT '{}';
`, `
CREATE TABLE manual_pull_requests (
    id         INTEGER PRIMARY KEY,
    item_id    INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    url        TEXT    NOT NULL,
    repo       TEXT    NOT NULL,
    number     INTEGER NOT NULL,
    title      TEXT    NOT NULL,
    state      TEXT    NOT NULL CHECK (state IN ('unknown', 'open', 'draft', 'merged', 'closed')),
    author     TEXT    NOT NULL,
    updated_at INTEGER NOT NULL,
    checked_at INTEGER NOT NULL,
    UNIQUE (item_id, url)
) STRICT;
CREATE INDEX manual_pull_requests_checked ON manual_pull_requests (checked_at);
`, `
CREATE TABLE instance_settings (
    id                INTEGER PRIMARY KEY CHECK (id = 1),
    automatic_updates INTEGER NOT NULL CHECK (automatic_updates IN (0, 1))
) STRICT;
`, `
ALTER TABLE appearance ADD COLUMN title TEXT NOT NULL DEFAULT '';
ALTER TABLE appearance ADD COLUMN icon_type TEXT NOT NULL DEFAULT '';
ALTER TABLE appearance ADD COLUMN icon BLOB;
ALTER TABLE appearance ADD COLUMN icon_at INTEGER NOT NULL DEFAULT 0;
`, `
ALTER TABLE users ADD COLUMN last_login_at INTEGER NOT NULL DEFAULT 0;
UPDATE users SET last_login_at = coalesce(
    (SELECT max(created_at) FROM sessions WHERE sessions.user_id = users.id), 0);
`, `
CREATE TABLE media (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id      INTEGER REFERENCES items (id) ON DELETE SET NULL,
    uploader_id  INTEGER NOT NULL REFERENCES users (id),
    filename     TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size         INTEGER NOT NULL CHECK (size >= 0),
    digest       TEXT,
    status       TEXT NOT NULL CHECK (status IN ('pending', 'ready', 'deleted', 'missing')),
    legacy       INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL,
    UNIQUE (item_id, filename),
    CHECK (status != 'ready' OR (digest IS NOT NULL AND length(digest) = 64))
) STRICT;
CREATE TABLE media_chunks (
    media_id INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    part     INTEGER NOT NULL CHECK (part >= 0),
    data     BLOB NOT NULL CHECK (length(data) BETWEEN 1 AND 262144),
    PRIMARY KEY (media_id, part)
) STRICT, WITHOUT ROWID;
CREATE TABLE legacy_media_items (
    item_id  INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    media_id INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    PRIMARY KEY (item_id, media_id)
) STRICT;
`, `
ALTER TABLE media ADD COLUMN attempt INTEGER NOT NULL DEFAULT 0;
ALTER TABLE media ADD COLUMN touched INTEGER NOT NULL DEFAULT 0;
ALTER TABLE media ADD COLUMN owner TEXT COLLATE NOCASE;
ALTER TABLE media ADD COLUMN request_key TEXT;
UPDATE media SET owner=(SELECT t.short_code || '-' || i.number FROM items i JOIN teams t
    ON t.id=i.origin_team_id WHERE i.id=media.item_id) WHERE item_id IS NOT NULL;
CREATE UNIQUE INDEX media_address ON media (owner, filename);
CREATE UNIQUE INDEX media_request ON media (item_id, uploader_id, request_key);
CREATE TABLE media_refs (
    item_id    INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    comment_id INTEGER NOT NULL,
    media_id   INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    PRIMARY KEY (item_id, comment_id, media_id)
) STRICT;
CREATE INDEX media_refs_file ON media_refs (media_id);
CREATE INDEX media_pending ON media (touched) WHERE status = 'pending';
`, `
ALTER TABLE work_states ADD COLUMN rank_epoch INTEGER NOT NULL DEFAULT 0;
`, `
ALTER TABLE users ADD COLUMN totp_step INTEGER NOT NULL DEFAULT 0;
`, `
CREATE TABLE recovery_codes (
    user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash TEXT    NOT NULL,
    PRIMARY KEY (user_id, code_hash)
) STRICT, WITHOUT ROWID;
`, `
DELETE FROM relations WHERE kind = 'relates_to' AND EXISTS (
    SELECT 1 FROM relations r WHERE r.kind = 'relates_to' AND r.id < relations.id
       AND r.from_item_id = relations.to_item_id AND r.to_item_id = relations.from_item_id);
`, `
CREATE TABLE forge_repos (
    forge_id    INTEGER NOT NULL REFERENCES forges (id) ON DELETE CASCADE,
    repo        TEXT    NOT NULL,
    read_to     INTEGER NOT NULL,
    etag        TEXT    NOT NULL,
    all_read_at INTEGER NOT NULL,
    denied_at   INTEGER NOT NULL,
    PRIMARY KEY (forge_id, repo)
) STRICT, WITHOUT ROWID;
`, `
ALTER TABLE users ADD COLUMN deactivated_at INTEGER;
`, `
DROP INDEX users_email_folded;
ALTER TABLE users DROP COLUMN email_folded;
ALTER TABLE users RENAME COLUMN email TO contact;
`, `
ALTER TABLE appearance RENAME COLUMN colour_mode TO color_mode;
ALTER TABLE appearance RENAME COLUMN hidden_colours TO hidden_colors;
`}

func Version() int { return 1 + len(migrations) }

var ErrTooNew = errors.New("written by a newer binary")

func TooNew(path string, v int) error {
	return fmt.Errorf("%s has schema version %d, newer than this binary's %d: %w", path, v, Version(), ErrTooNew)
}

func FileVersion(path string) (int, error) {
	db, err := sql.Open("sqlite", dsn(path, true))
	if err != nil {
		return 0, err
	}
	defer db.Close()
	return userVersion(db)
}

func userVersion(db *sql.DB) (int, error) {
	var v int
	err := db.QueryRow(`PRAGMA user_version`).Scan(&v)
	return v, err
}

func (d *DB) migrate(snapshot func(*DB, int) error) error {
	from, err := userVersion(d.W)
	if err != nil {
		return err
	}
	switch {
	case from == Version():
		return nil
	case from > Version():
		return TooNew(d.Path, from)
	case snapshot == nil:
		return fmt.Errorf("%s has schema version %d and needs migrating to %d", d.Path, from, Version())
	}
	if err := snapshot(d, from); err != nil {
		return fmt.Errorf("not migrating %s: snapshot failed: %w", d.Path, err)
	}

	if _, err := d.W.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	defer d.W.Exec(`PRAGMA foreign_keys = ON`)

	tx, err := d.W.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for v := max(from, 1); v < Version(); v++ {
		step := migrations[v-1]
		if v == 4 {
			var tab int
			if err := tx.QueryRow(`SELECT count(*) FROM pragma_table_info('appearance') WHERE name = 'title'`).
				Scan(&tab); err != nil {
				return err
			}
			if tab > 0 {
				step = migrations[2]
			}
		}
		if _, err := tx.Exec(step); err != nil {
			return fmt.Errorf("migrating %s from version %d: %w", d.Path, v, err)
		}
		if v == 6 {
			if err := migrateImages(tx); err != nil {
				return fmt.Errorf("migrating images: %w", err)
			}
		}
		if v == 7 {
			if err := indexMedia(tx); err != nil {
				return fmt.Errorf("indexing media: %w", err)
			}
		}
		if v == 8 {
			if err := respaceEveryState(context.Background(), tx); err != nil {
				return fmt.Errorf("shortening ranks: %w", err)
			}
		}
	}
	rows, err := tx.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	broken := rows.Next()
	rows.Close()
	if broken {
		return fmt.Errorf("migrating %s left rows pointing at nothing", d.Path)
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, Version())); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *DB) Write(ctx context.Context, fn func(*sql.Tx) error) error {
	const attempts = 5
	var err error
	for attempt := 0; attempt < attempts; attempt++ {
		err = d.writeOnce(ctx, fn)
		if !IsBusy(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 10 * time.Millisecond):
		}
	}
	return err
}

func (d *DB) writeOnce(ctx context.Context, fn func(*sql.Tx) error) (err error) {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
		if err != nil {
			tx.Rollback()
		}
	}()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func sqliteCode(err error) int {
	var se *sqlite.Error
	if errors.As(err, &se) {
		return se.Code()
	}
	return 0
}

func IsBusy(err error) bool {
	switch sqliteCode(err) & 0xff {
	case sqlite3.SQLITE_BUSY, sqlite3.SQLITE_LOCKED:
		return true
	}
	return false
}

func IsInterrupted(err error) bool { return sqliteCode(err)&0xff == sqlite3.SQLITE_INTERRUPT }

func IsUniqueViolation(err error) bool {
	return sqliteCode(err) == sqlite3.SQLITE_CONSTRAINT_UNIQUE ||
		sqliteCode(err) == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
}

func ConstraintIndex(err error) string {
	if !IsUniqueViolation(err) {
		return ""
	}
	const marker = "UNIQUE constraint failed: "
	msg := err.Error()
	i := strings.Index(msg, marker)
	if i < 0 {
		return ""
	}
	names := msg[i+len(marker):]
	if j := strings.LastIndex(names, " ("); j >= 0 {
		names = names[:j]
	}
	return strings.TrimSpace(names)
}
