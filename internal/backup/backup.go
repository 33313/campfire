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
	namePrefix    = "campfire-"
	nameLayout    = "20060102-150405"
	nameSuffix    = ".db"
	partialSuffix = "-partial" + nameSuffix
)

type Snapshot struct {
	Path     string    `json:"path"`
	Taken    time.Time `json:"taken"`
	Size     int64     `json:"size"`
	Checking bool      `json:"checking,omitempty"`
	Verified bool      `json:"verified"`
	Version  int       `json:"version,omitempty"`
	Missing  []int64   `json:"missing,omitempty"`
}

func Take(ctx context.Context, db *store.DB, dir string) (Snapshot, error) {
	return take(ctx, db, dir, namePrefix)
}

const beforeMigration = "before-migration-"

func TakeBeforeMigration(ctx context.Context, db *store.DB, dir string) (Snapshot, error) {
	return take(ctx, db, dir, beforeMigration)
}

func CopyDatabase(ctx context.Context, db *store.DB, target string) error {
	work, err := os.MkdirTemp(filepath.Dir(target), ".move-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	tmp := filepath.Join(work, "campfire.db")
	if _, err := db.W.ExecContext(ctx, `VACUUM INTO ?`, tmp); err != nil {
		return err
	}
	if err := Verify(tmp); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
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
	work, err := os.MkdirTemp(dir, ".snapshot-")
	if err != nil {
		return Snapshot{}, err
	}
	defer os.RemoveAll(work)
	tmp := filepath.Join(work, "records.db")
	stamp := prefix + time.Now().UTC().Format(nameLayout+".000000000") + "-" + strings.TrimPrefix(filepath.Base(work), ".snapshot-")
	path := filepath.Join(dir, stamp+nameSuffix)
	if prefix == beforeMigration {
		_, err = db.W.ExecContext(ctx, `VACUUM INTO ?`, tmp)
	} else {
		previous, listErr := List(dir)
		if listErr != nil {
			return Snapshot{}, listErr
		}
		err = snapshotRecords(ctx, db, tmp, previous)
	}
	exportErr := err
	if err != nil && !errors.Is(err, errMediaUnavailable) {
		return Snapshot{}, fmt.Errorf("snapshot: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return Snapshot{}, err
	}
	info, err := os.Stat(tmp)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{Path: path, Taken: info.ModTime(), Size: info.Size()}
	snap.Version, err = Inspect(ctx, tmp)
	if err != nil && !errors.Is(err, errMediaUnavailable) {
		return snap, fmt.Errorf("snapshot %s did not verify: %w", path, err)
	} else if err != nil {
		snap.Missing, err = MissingMedia(ctx, tmp, false)
		if err != nil {
			return Snapshot{}, err
		}
	}
	if len(snap.Missing) > 0 {
		path = filepath.Join(dir, stamp+partialSuffix)
		snap.Path = path
	}
	if err := publish(tmp, path); err != nil {
		return Snapshot{}, err
	}
	if len(snap.Missing) > 0 {
		return snap, fmt.Errorf("records saved at %s; missing media IDs %v: %w", path, snap.Missing, errors.Join(errMediaUnavailable, exportErr))
	}
	snap.Verified = true
	return snap, nil
}

func Verify(path string) error {
	_, err := Inspect(context.Background(), path)
	return err
}

func Inspect(ctx context.Context, path string) (version int, err error) {
	db, err := sql.Open("sqlite", store.FileURI(path, "mode=ro&_pragma=busy_timeout(5000)"))
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var result string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&result); err != nil {
		return 0, err
	}
	if result != "ok" {
		return 0, errors.New(result)
	}
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return 0, err
	}
	missing, err := checkMedia(ctx, db, path, false)
	if err != nil {
		return version, err
	}
	if len(missing) != 0 {
		return version, fmt.Errorf("%w: %v", errMediaUnavailable, missing)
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
		if err != nil || !info.Mode().IsRegular() {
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
	for i, s := range snaps {
		if strings.HasSuffix(s.Path, partialSuffix) {
			if i == 0 {
				continue
			}
		} else if keep > 0 {
			keep--
			continue
		}
		if err := Remove(s.Path); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func Remove(path string) error {
	files, err := mediaFiles(path)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	for _, file := range files {
		if err := os.Remove(filepath.Join(path+".media", file)); err != nil {
			return err
		}
	}
	if len(files) > 0 {
		return os.Remove(path + ".media")
	}
	return nil
}

func CopyAll(from, to string) error {
	snaps, err := List(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	copied := make(map[string]string)
	for _, s := range snaps {
		path := filepath.Join(to, filepath.Base(s.Path))
		entries, err := mediaFiles(s.Path)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := os.MkdirAll(path+".media", 0o700); err != nil {
				return err
			}
			dst := filepath.Join(path+".media", entry)
			if prior := copied[entry]; prior != "" && os.Link(prior, dst) == nil {
				continue
			}
			if err := copyFile(filepath.Join(s.Path+".media", entry), dst); err != nil {
				return err
			}
			if validDigest(context.Background(), dst, entry) {
				copied[entry] = dst
			}
		}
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
	_, err := RestoreWithMedia(snapshotPath, target, false)
	return err
}

func RestoreWithMedia(snapshotPath, target string, partial bool) ([]int64, error) {
	if err := Verify(snapshotPath); err != nil && !(partial && errors.Is(err, errMediaUnavailable)) {
		return nil, fmt.Errorf("%s is not a usable snapshot: %w", snapshotPath, err)
	}
	work, err := os.MkdirTemp(filepath.Dir(target), ".restore-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	tmp := filepath.Join(work, "restored.db")
	if err := copyFile(snapshotPath, tmp); err != nil {
		return nil, err
	}
	missing, err := recoverMedia(tmp, snapshotPath, partial)
	if err != nil {
		return nil, err
	}
	if err := Verify(tmp); err != nil {
		return nil, err
	}
	aside := target + ".replaced-" + time.Now().UTC().Format(nameLayout+".000000000")
	var moved []string
	rollback := func(cause error) error {
		for _, suffix := range moved {
			cause = errors.Join(cause, os.Rename(aside+suffix, target+suffix))
		}
		return cause
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Rename(target+suffix, aside+suffix); err == nil {
			moved = append(moved, suffix)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, rollback(err)
		}
	}
	if err := os.Rename(tmp, target); err != nil {
		return nil, rollback(err)
	}
	return missing, nil
}

func ReplaceClosedDatabase(staged, target string) error {
	for _, path := range []string{staged, target} {
		for _, suffix := range []string{"-wal", "-shm", "-journal"} {
			if _, err := os.Lstat(path + suffix); !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("cannot replace database while %s%s may still be in use", path, suffix)
			}
		}
	}
	aside := target + ".replaced-" + time.Now().UTC().Format(nameLayout+".000000000")
	if err := os.Link(target, aside); err != nil {
		if err := copyFile(target, aside); err != nil {
			return err
		}
	}
	if err := os.Rename(staged, target); err != nil {
		os.Remove(aside)
		return err
	}
	return nil
}

func publish(tmp, path string) error {
	if err := os.Rename(tmp+".media", path+".media"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.RemoveAll(path + ".media")
		return err
	}
	return nil
}
