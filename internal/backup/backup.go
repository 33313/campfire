package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/33313/campfire/internal/store"
)

const (
	namePrefix = "campfire-"
	nameLayout = "20060102-150405"
	nameSuffix = ".db"
)

type Snapshot struct {
	Path     string    `json:"path"`
	Taken    time.Time `json:"taken"`
	Size     int64     `json:"size"`
	Verified bool      `json:"verified"`
	Version  int       `json:"version,omitempty"`
}

func Take(ctx context.Context, db *store.DB, dir string) (Snapshot, error) {
	return take(ctx, db, dir, namePrefix)
}

const beforeMigration = "before-migration-"

func TakeBeforeMigration(ctx context.Context, db *store.DB, dir string) (Snapshot, error) {
	return take(ctx, db, dir, beforeMigration)
}

func BeforeMigration(dir string, version int) string {
	paths, _ := filepath.Glob(filepath.Join(dir, beforeMigration+"*"+nameSuffix))
	sort.Sort(sort.Reverse(sort.StringSlice(paths)))
	for _, p := range paths {
		if v, err := store.FileVersion(p); err == nil && v <= version {
			return p
		}
	}
	return ""
}

func take(ctx context.Context, db *store.DB, dir, prefix string) (Snapshot, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Snapshot{}, err
	}
	stamp := prefix + time.Now().UTC().Format(nameLayout)
	path := filepath.Join(dir, stamp+nameSuffix)
	for n := 1; n < 100; n++ {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			break
		}
		path = filepath.Join(dir, fmt.Sprintf("%s-%02d%s", stamp, n, nameSuffix))
	}

	if _, err := db.W.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return Snapshot{}, fmt.Errorf("snapshot: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{Path: path, Taken: info.ModTime(), Size: info.Size()}
	if err := Verify(path); err != nil {
		return snap, fmt.Errorf("snapshot %s did not verify: %w", path, err)
	}
	snap.Verified = true
	return snap, nil
}

func Verify(path string) error {
	_, err := Inspect(path)
	return err
}

func Inspect(path string) (version int, err error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&result); err != nil {
		return 0, err
	}
	if result != "ok" {
		return 0, errors.New(result)
	}
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return 0, err
	}
	return max(version, 1), nil
}

func List(dir string) ([]Snapshot, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Snapshot
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), namePrefix) || !strings.HasSuffix(e.Name(), nameSuffix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, Snapshot{
			Path:  filepath.Join(dir, e.Name()),
			Taken: info.ModTime(),
			Size:  info.Size(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path > out[j].Path })
	return out, nil
}

func Prune(dir string, keep int) error {
	snaps, err := List(dir)
	if err != nil || keep < 1 {
		return err
	}
	var errs []error
	for _, s := range snaps[min(keep, len(snaps)):] {
		if err := os.Remove(s.Path); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func CopyAll(from, to string) error {
	snaps, err := List(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	for _, s := range snaps {
		path := filepath.Join(to, filepath.Base(s.Path))
		if err := copyFile(s.Path, path); err != nil {
			return err
		}
		if err := os.Chtimes(path, s.Taken, s.Taken); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp := to + ".partial"
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		os.Remove(tmp)
		return err
	}
	if err := dst.Sync(); err != nil {
		dst.Close()
		os.Remove(tmp)
		return err
	}
	if err := dst.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, to)
}

func Restore(snapshotPath, target string) error {
	if err := Verify(snapshotPath); err != nil {
		return fmt.Errorf("%s is not a usable snapshot: %w", snapshotPath, err)
	}
	if _, err := os.Stat(target); err == nil {
		aside := target + ".replaced-" + time.Now().UTC().Format(nameLayout)
		if err := os.Rename(target, aside); err != nil {
			return err
		}
		for _, suffix := range []string{"-wal", "-shm"} {
			os.Remove(target + suffix)
		}
	}
	if err := copyFile(snapshotPath, target); err != nil {
		return err
	}
	return Verify(target)
}
