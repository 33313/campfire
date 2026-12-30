package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/33313/campfire/internal/backup"
	"github.com/33313/campfire/internal/config"
	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/store"
)

func startSnapshots(cfg config.Config, db *store.DB, taken func()) func() {
	if !cfg.Snapshots.Enabled {
		log.Print("scheduled snapshots are off; turn them on in the configuration file")
		return func() {}
	}
	interval, err := cfg.SnapshotInterval()
	if err != nil {
		log.Printf("snapshots: %v", err)
		return func() {}
	}
	log.Printf("snapshots every %s into %s, keeping %d", interval, cfg.Snapshots.Dir, cfg.Snapshots.Keep)
	return startPeriodic(interval, func(ctx context.Context) {
		if _, err := takeSnapshot(ctx, cfg, db); err != nil {
			log.Printf("snapshot failed: %v", err)
		}
		taken()
	})
}

func startReplica(cfg config.Config, db *store.DB) (func(), error) {
	if cfg.Snapshots.Replica == "" {
		return func() {}, nil
	}
	every, _ := cfg.SnapshotInterval()
	keep, _ := cfg.Retention()
	stop, err := backup.Replicate(context.Background(), db.Path, cfg.Snapshots.Replica, every, keep)
	if err != nil {
		return nil, err
	}
	log.Printf("write-ahead log copied continuously into %s, restorable to any moment in the last %s", cfg.Snapshots.Replica, keep)
	return func() {
		ctx, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		if err := stop(ctx); err != nil {
			log.Printf("replication: %v", err)
		}
	}, nil
}

func startIntegrityChecks(cfg config.Config, db *store.DB) func() {
	media := db.ScanMedia()
	return startPeriodic(time.Hour, func(ctx context.Context) {
		err := errors.Join(db.CheckRecords(ctx), media.Next(ctx))
		if err != nil && ctx.Err() == nil {
			log.Printf("INTEGRITY: %v", withRecoveryAdvice(cfg, err))
		}
	})
}

func startPeriodic(interval time.Duration, run func(context.Context)) func() {
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if ctx.Err() != nil {
					return
				}
				run(ctx)
			}
		}
	}()
	return func() {
		cancel()
		<-stopped
	}
}

func takeSnapshot(ctx context.Context, cfg config.Config, db *store.DB) (backup.Snapshot, error) {
	snap, err := backup.Take(ctx, db, cfg.Snapshots.Dir)
	if err != nil && len(snap.Missing) == 0 {
		return snap, err
	}
	if pruneErr := backup.Prune(cfg.Snapshots.Dir, cfg.Snapshots.Keep); err != nil || pruneErr != nil {
		return snap, errors.Join(err, pruneErr)
	}
	log.Printf("snapshot %s (%d bytes, verified)", snap.Path, snap.Size)
	return snap, nil
}

func snapshotOnce(cfg config.Config) error {
	db, err := open(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	snap, err := takeSnapshot(context.Background(), cfg, db)
	if err != nil {
		return err
	}
	fmt.Println(snap.Path)
	return nil
}

func restoreAt(cfg config.Config, at string) error {
	if cfg.Snapshots.Replica == "" {
		return errors.New("restoring to a moment needs snapshots.replica set")
	}
	var moment time.Time
	if at != "latest" {
		var err error
		if moment, err = parseMoment(at); err != nil {
			return err
		}
	}
	if err := backup.RestoreAt(context.Background(), cfg.Snapshots.Replica, moment, cfg.Database); err != nil {
		return err
	}
	if err := migrateRestored(cfg); err != nil {
		return err
	}
	fmt.Printf("restored %s as it was at %s\n", cfg.Database, at)
	return nil
}

func parseMoment(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q is not a moment; write 2026-10-03 14:05, or with a zone, 2026-10-03T14:05:00+02:00", s)
}

func restore(cfg config.Config, snapshot string, partial bool) error {
	if _, err := os.Stat(snapshot); err != nil {
		alt := filepath.Join(cfg.Snapshots.Dir, snapshot)
		if _, err2 := os.Stat(alt); err2 == nil {
			snapshot = alt
		} else {
			return err
		}
	}
	if v, err := store.FileVersion(snapshot); err == nil && v > store.Version() {
		return store.TooNew(snapshot, v)
	}
	missing, err := backup.RestoreWithMedia(snapshot, cfg.Database, partial)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "missing or damaged media IDs: %v\n", missing)
	}
	if err := migrateRestored(cfg); err != nil {
		return err
	}
	fmt.Printf("restored %s into %s\n", snapshot, cfg.Database)
	return nil
}

func migrateRestored(cfg config.Config) error {
	db, err := open(cfg)
	if err != nil {
		return err
	}
	return db.Close()
}

func withRecoveryAdvice(cfg config.Config, err error) error {
	snaps, listErr := backup.List(cfg.Snapshots.Dir)
	if listErr != nil || len(snaps) == 0 {
		return fmt.Errorf("%w\n\nno snapshots were found in %s", err, cfg.Snapshots.Dir)
	}
	return fmt.Errorf("%w\n\nthe most recent snapshot is %s (%s)\nrestore it with:  campfire restore %s",
		err, snaps[0].Path, snaps[0].Taken.Format(time.RFC3339), snaps[0].Path)
}

func prepareRestore(ctx context.Context, cfg config.Config, a core.Actor, path string, expected []int64) (func() error, error) {
	work, err := os.MkdirTemp(filepath.Dir(cfg.Database), ".snapshot-restore-")
	if err != nil {
		return nil, err
	}
	staged := cfg
	staged.Database = filepath.Join(work, "campfire.db")
	if err := stageSnapshot(ctx, staged, a, path, expected); err != nil {
		os.RemoveAll(work)
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		os.RemoveAll(work)
		return nil, err
	}
	return func() error {
		defer os.RemoveAll(work)
		return backup.ReplaceClosedDatabase(staged.Database, cfg.Database)
	}, nil
}

func stageSnapshot(ctx context.Context, cfg config.Config, a core.Actor, path string, expected []int64) error {
	missing, err := backup.RestoreWithMedia(path, cfg.Database, len(expected) > 0)
	if err != nil {
		return err
	}
	if !slices.Equal(missing, expected) {
		return errors.New("the missing files changed. Verify the snapshot again")
	}
	db, err := open(cfg)
	if err != nil {
		return err
	}
	var admins int
	err = db.R.QueryRow("SELECT count(*) FROM users WHERE is_admin = 1").Scan(&admins)
	if err == nil && admins == 0 {
		err = errors.New("the snapshot has no administrator account")
	}
	if err == nil {
		_, err = db.W.Exec("DELETE FROM sessions; DELETE FROM one_time_links; UPDATE agent_tokens SET revoked_at=? WHERE revoked_at IS NULL", store.Now())
	}
	if err == nil {
		err = core.New(db).RecordRestore(ctx, a, filepath.Base(path))
	}
	if err == nil {
		err = db.CheckIntegrity(context.Background())
	}
	return errors.Join(err, db.Close())
}
