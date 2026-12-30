package backup

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/33313/campfire/internal/store"
)

func TestSnapshotsAreCheckedOnceUntilTheyChange(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	digest := testMedia(t, db, 1, 1)
	dir := t.TempDir()
	for range 2 {
		if _, err := Take(t.Context(), db, dir); err != nil {
			t.Fatal(err)
		}
	}

	ctx, stop := context.WithCancel(t.Context())
	checks, changed, stopped := NewChecks(), make(chan struct{}, 10), make(chan struct{})
	go func() {
		defer close(stopped)
		checks.Run(ctx, dir, func() { changed <- struct{}{} })
	}()
	defer func() { stop(); <-stopped }()
	list := func() []Snapshot {
		t.Helper()
		snaps, err := List(dir)
		if err != nil || len(snaps) != 2 {
			t.Fatalf("%v %v", snaps, err)
		}
		checks.Fill(snaps)
		return snaps
	}
	checked := func() []Snapshot {
		t.Helper()
		select {
		case <-changed:
		case <-time.After(5 * time.Second):
			t.Fatal("no check ran")
		}
		return list()
	}

	if snaps := list(); !snaps[0].Checking || !snaps[1].Checking {
		t.Fatalf("first list: %+v", snaps)
	}
	snaps := checked()
	if snaps[0].Checking || !snaps[0].Verified || snaps[0].Version != store.Version() || !snaps[1].Verified {
		t.Fatalf("after the check: %+v", snaps)
	}

	if err := os.Remove(filepath.Join(snaps[0].Path+".media", digest)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(snaps[1].Path, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if snaps := list(); !snaps[0].Checking || !snaps[1].Checking {
		t.Fatalf("changed files were not checked again: %+v", snaps)
	}
	snaps = checked()
	if snaps[0].Verified || !slices.Equal(snaps[0].Missing, []int64{1}) {
		t.Fatalf("with a missing file: %+v", snaps[0])
	}
	if snaps[1].Checking || snaps[1].Verified || snaps[1].Version != 0 {
		t.Fatalf("with damaged records: %+v", snaps[1])
	}
}
