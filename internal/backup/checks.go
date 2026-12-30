package backup

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"
)

type Checks struct {
	mu   sync.Mutex
	done map[string]checked
	wake chan struct{}
}

type checked struct {
	files string
	Snapshot
}

func NewChecks() *Checks {
	return &Checks{done: map[string]checked{}, wake: make(chan struct{}, 1)}
}

func (c *Checks) Fill(snaps []Snapshot) {
	c.mu.Lock()
	defer c.mu.Unlock()
	listed := make(map[string]checked, len(snaps))
	for i, snap := range snaps {
		known, ok := c.done[snap.Path]
		if !ok || known.files != filesOf(snap.Path) {
			snaps[i].Checking = true
			continue
		}
		listed[snap.Path] = known
		snaps[i].Verified, snaps[i].Version, snaps[i].Missing = known.Verified, known.Version, known.Missing
	}
	c.done = listed
	if len(listed) < len(snaps) {
		select {
		case c.wake <- struct{}{}:
		default:
		}
	}
}

func (c *Checks) Remember(snap Snapshot) {
	c.remember(snap, filesOf(snap.Path))
}

func (c *Checks) remember(snap Snapshot, files string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.done[snap.Path] = checked{files, snap}
}

func (c *Checks) Run(ctx context.Context, dir string, changed func()) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.wake:
		}
		snaps, err := List(dir)
		if err != nil {
			continue
		}
		announced := time.Now()
		for _, snap := range snaps {
			files := filesOf(snap.Path)
			if c.knows(snap.Path, files) {
				continue
			}
			snap = quickCheck(ctx, snap)
			if ctx.Err() != nil {
				return
			}
			c.remember(snap, files)
			if time.Since(announced) > time.Second {
				changed()
				announced = time.Now()
			}
		}
		changed()
	}
}

func (c *Checks) knows(path, files string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	known, ok := c.done[path]
	return ok && known.files == files
}

func quickCheck(ctx context.Context, snap Snapshot) Snapshot {
	version, err := Inspect(ctx, snap.Path)
	snap.Version, snap.Verified = version, err == nil
	if err != nil && version != 0 {
		snap.Missing, _ = MissingMedia(ctx, snap.Path, false)
	}
	return snap
}

func filesOf(path string) string {
	var state string
	for _, p := range []string{path, path + ".media"} {
		if info, err := os.Stat(p); err == nil {
			state += fmt.Sprintf("%d %d;", info.Size(), info.ModTime().UnixNano())
		}
	}
	return state
}
