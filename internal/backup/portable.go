package backup

import (
	"archive/zip"
	"bufio"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/33313/campfire/internal/store"
)

const (
	records      = "records.db"
	sqliteHeader = "SQLite format 3\x00"
)

func Export(ctx context.Context, snap Snapshot, dst io.Writer) error {
	z := zip.NewWriter(dst)
	if err := writeEntry(z, snap.Path, records, snap.Taken); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", store.FileURI(snap.Path, "mode=ro"))
	if err != nil {
		return err
	}
	defer db.Close()
	seen := map[string]bool{}
	err = visitMedia(ctx, db, func(m medium) error {
		if seen[m.digest] {
			return nil
		}
		seen[m.digest] = true
		path := filepath.Join(snap.Path+".media", m.digest)
		if !regularFile(path, m.size) {
			return errMediaUnavailable
		}
		return writeEntry(z, path, records+".media/"+m.digest, snap.Taken)
	})
	if err != nil {
		return err
	}
	return z.Close()
}

func writeEntry(z *zip.Writer, path, name string, taken time.Time) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	entry, err := z.CreateHeader(&zip.FileHeader{Name: name, Modified: taken.UTC(), Method: zip.Store})
	if err != nil {
		return err
	}
	_, err = io.Copy(entry, f)
	return err
}

func Import(ctx context.Context, dir string, src io.Reader, size int64) (Snapshot, error) {
	upload := bufio.NewReader(src)
	header, err := upload.Peek(len(sqliteHeader))
	if err == io.EOF {
		return Snapshot{}, errors.New("this file is not a Campfire snapshot")
	}
	if err != nil {
		return Snapshot{}, err
	}
	zipped := string(header) != sqliteHeader
	if err := CheckRoom(dir, size, zipped); err != nil {
		return Snapshot{}, err
	}
	work, err := os.MkdirTemp(dir, ".import-")
	if err != nil {
		return Snapshot{}, err
	}
	defer os.RemoveAll(work)
	tmp := filepath.Join(work, records)
	if zipped {
		err = receiveZip(ctx, work, tmp, upload)
	} else {
		_, err = saveFile(tmp, upload)
	}
	if err != nil {
		return Snapshot{}, err
	}
	version, err := Inspect(ctx, tmp)
	if err != nil && !errors.Is(err, errMediaUnavailable) {
		return Snapshot{}, err
	}
	if version > store.Version() {
		return Snapshot{}, store.TooNew(records, version)
	}
	if err := validateRecords(ctx, tmp, version); err != nil {
		return Snapshot{}, err
	}
	missing, err := MissingMedia(ctx, tmp, true)
	if err != nil {
		return Snapshot{}, err
	}
	info, err := os.Stat(tmp)
	if err != nil {
		return Snapshot{}, err
	}
	stamp := namePrefix + time.Now().UTC().Format(nameLayout+".000000000") + "-import-" + strings.TrimPrefix(filepath.Base(work), ".import-")
	if len(missing) > 0 {
		stamp += "-partial"
	}
	snap := Snapshot{Path: filepath.Join(dir, stamp+nameSuffix), Taken: info.ModTime(), Size: info.Size(), Version: version, Missing: missing, Verified: len(missing) == 0}
	return snap, publish(tmp, snap.Path)
}

func validateRecords(ctx context.Context, path string, version int) error {
	db, err := sql.Open("sqlite", store.FileURI(path, "mode=ro"))
	if err != nil {
		return err
	}
	defer db.Close()
	var manifest, unexpected int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE name='snapshot_media' AND type='table'),
		count(*) FILTER (WHERE type IN ('trigger','view')) FROM sqlite_schema`).Scan(&manifest, &unexpected); err != nil {
		return err
	}
	if unexpected != 0 {
		return errors.New("unexpected views or triggers in snapshot")
	}
	checks := []string{
		`SELECT users.is_admin,teams.short_code,items.title,comments.body FROM users,teams,items,comments LIMIT 0`,
	}
	if version == store.Version() {
		checks = append(checks, `SELECT media.digest,media_chunks.part,media_refs.comment_id FROM media,media_chunks,media_refs LIMIT 0`)
	}
	for _, query := range checks {
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			return fmt.Errorf("incompatible Campfire snapshot: %w", err)
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	var valid int
	if manifest != 0 {
		if err := db.QueryRowContext(ctx, `SELECT EXISTS(
			SELECT 1 FROM snapshot_media s LEFT JOIN media m ON m.id=s.id
			WHERE s.id IS NULL OR s.id<=0 OR m.id IS NULL OR s.digest IS NOT m.digest OR s.size IS NOT m.size OR m.status!='missing'
		) OR EXISTS(SELECT 1 FROM snapshot_media GROUP BY id HAVING count(*)>1)`).Scan(&valid); err != nil {
			return err
		}
		if valid != 0 {
			return errors.New("invalid snapshot media references")
		}
	}
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_foreign_key_check)`).Scan(&valid); err != nil {
		return err
	}
	if valid != 0 {
		return errors.New("broken references in snapshot")
	}
	return nil
}

func saveFile(path string, src io.Reader) (int64, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	size, err := io.Copy(roomyWriter{f, filepath.Dir(path)}, src)
	return size, errors.Join(err, f.Close())
}

func receiveZip(ctx context.Context, work, tmp string, src io.Reader) error {
	path := filepath.Join(work, "upload")
	size, err := saveFile(path, src)
	if err != nil {
		return err
	}
	if err := CheckRoom(work, size, false); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := zip.NewReader(f, size)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var total uint64
	for _, entry := range z.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := entry.Name
		if seen[name] || !entry.Mode().IsRegular() || entry.Method != zip.Store || entry.UncompressedSize64 > uint64(size)-total {
			return errors.New("invalid Campfire ZIP entry")
		}
		total += entry.UncompressedSize64
		seen[name] = true
		target := tmp
		if name != records {
			digest, ok := strings.CutPrefix(name, records+".media/")
			if _, err := hex.DecodeString(digest); !ok || len(digest) != 64 || err != nil {
				return fmt.Errorf("unexpected ZIP entry %q", name)
			}
			if err := os.MkdirAll(tmp+".media", 0o700); err != nil {
				return err
			}
			target = filepath.Join(tmp+".media", digest)
		}
		if err := extract(entry, target); err != nil {
			if name != records && errors.Is(err, zip.ErrChecksum) {
				if err := os.Remove(target); err != nil {
					return err
				}
				continue
			}
			return err
		}
		if name == records && !entry.Modified.IsZero() {
			if err := os.Chtimes(tmp, entry.Modified, entry.Modified); err != nil {
				return err
			}
		}
	}
	if !seen[records] {
		return errors.New("missing records.db")
	}
	return nil
}

func extract(entry *zip.File, target string) error {
	r, err := entry.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	_, err = saveFile(target, r)
	return err
}
