package backup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/benbjohnson/litestream"
	"github.com/benbjohnson/litestream/file"
)

func Replicate(ctx context.Context, path, dir string, snapshotEvery, retention time.Duration) (stop func(context.Context) error, err error) {
	path, removeLink, err := pathForLitestream(path)
	if err != nil {
		return nil, fmt.Errorf("replication to %s: %w", dir, err)
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	db := litestream.NewDB(path)
	client := file.NewReplicaClient(dir)
	replica := litestream.NewReplicaWithClient(db, client)
	db.Replica, client.Replica = replica, replica

	store := litestream.NewStore([]*litestream.DB{db}, litestream.DefaultCompactionLevels)
	store.SnapshotInterval = snapshotEvery
	store.SnapshotRetention = retention
	store.Logger = logger
	db.SetLogger(logger)
	if err := store.Open(ctx); err != nil {
		removeLink()
		return nil, fmt.Errorf("replication to %s: %w", dir, err)
	}
	return func(ctx context.Context) error {
		defer removeLink()
		return store.Close(ctx)
	}, nil
}

func pathForLitestream(path string) (linked string, remove func(), err error) {
	const misreadByLitestream = "#?%"
	if !strings.ContainsAny(path, misreadByLitestream) {
		return path, func() {}, nil
	}
	work, err := os.MkdirTemp("", "campfire-replica-")
	if err != nil {
		return "", nil, err
	}
	link := filepath.Join(work, "data")
	err = os.Symlink(filepath.Dir(path), link)
	linked = filepath.Join(link, filepath.Base(path))
	if err == nil && strings.ContainsAny(linked, misreadByLitestream) {
		err = fmt.Errorf("the path %s contains #, ? or %%", linked)
	}
	if err != nil {
		os.RemoveAll(work)
		return "", nil, err
	}
	return linked, func() { os.RemoveAll(work) }, nil
}

func Window(ctx context.Context, dir string) (from, to time.Time, err error) {
	return litestream.NewReplicaWithClient(nil, file.NewReplicaClient(dir)).TimeBounds(ctx)
}

func RestoreAt(ctx context.Context, dir string, at time.Time, target string) error {
	from, to, err := Window(ctx, dir)
	if err != nil {
		return err
	}
	if to.IsZero() {
		return fmt.Errorf("the replica in %s holds nothing to restore", dir)
	}
	if !at.IsZero() && (at.Before(from) || at.After(to)) {
		return fmt.Errorf("the replica in %s goes back to %s and forward to %s; %s is outside that",
			dir, from.Local().Format(time.DateTime), to.Local().Format(time.DateTime), at.Local().Format(time.DateTime))
	}

	work, err := os.MkdirTemp(filepath.Dir(target), ".restoring-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	tmp := filepath.Join(work, "campfire.db")
	opt := litestream.NewRestoreOptions()
	opt.OutputPath, opt.Timestamp = tmp, at
	replica := litestream.NewReplicaWithClient(nil, file.NewReplicaClient(dir))
	if err := replica.Restore(ctx, opt); err != nil {
		return fmt.Errorf("restoring from %s: %w", dir, err)
	}
	if _, err := os.Stat(tmp); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("the replica in %s restored nothing", dir)
	}
	return Restore(tmp, target)
}
