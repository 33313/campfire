package backup

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/33313/campfire/internal/store"
)

func TestPortableSnapshots(t *testing.T) {
	ctx := t.Context()
	db, err := store.Open(filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	seed(t, db, "preserve")
	source := t.TempDir()
	dest := t.TempDir()
	for _, media := range []bool{false, true} {
		if media {
			testMedia(t, db, 1, 4)
			testMedia(t, db, 2, 1)
		}
		snap, err := Take(ctx, db, source)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := Export(ctx, snap, &buf); err != nil {
			t.Fatal(err)
		}
		if err := Remove(snap.Path); err != nil {
			t.Fatal(err)
		}
		imported, err := Import(ctx, dest, bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil || !imported.Verified || imported.Taken.Unix() != snap.Taken.Unix() {
			t.Fatalf("%+v %v", imported, err)
		}
		target := filepath.Join(t.TempDir(), "dest.db")
		if _, err := RestoreWithMedia(imported.Path, target, false); err != nil {
			t.Fatal(err)
		}
		if !media {
			continue
		}
		checkRecovery(t, target, 2)
		z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			t.Fatal(err)
		}
		off, err := z.File[2].DataOffset()
		if err != nil {
			t.Fatal(err)
		}
		buf.Bytes()[off] ^= 1
		partial, err := Import(ctx, dest, &buf, -1)
		if err != nil || partial.Verified || !slices.Equal(partial.Missing, []int64{2}) {
			t.Fatalf("%+v %v", partial, err)
		}
		if _, err := RestoreWithMedia(partial.Path, target, false); err == nil {
			t.Fatal("unconfirmed partial restore")
		}
		if _, err := RestoreWithMedia(partial.Path, target, true); err != nil {
			t.Fatal(err)
		}
		checkRecovery(t, target, 1)
	}
}

func TestImportSingleFileAndRejectInvalidSnapshots(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Import(t.Context(), t.TempDir(), bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatal(err)
	}
	db, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.W.Exec(fmt.Sprintf("PRAGMA user_version=%d", store.Version()+1)); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	newer, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	invalid := [][]byte{newer, data[:100], []byte("not a snapshot")}
	for _, extra := range []string{"../outside", records, "records.db.media/../../outside"} {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		for _, name := range []string{records, extra} {
			f, err := w.CreateHeader(&zip.FileHeader{Name: name})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Write(data); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		invalid = append(invalid, buf.Bytes())
	}
	dir := t.TempDir()
	for i, raw := range invalid {
		if _, err := Import(t.Context(), dir, bytes.NewReader(raw), int64(len(raw))); err == nil {
			t.Fatalf("accepted invalid import %d", i)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestImportThatDoesNotFitIsRefused(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	snap, err := Take(t.Context(), db, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var zipped bytes.Buffer
	if err := Export(t.Context(), snap, &zipped); err != nil {
		t.Fatal(err)
	}
	size := int64(zipped.Len())

	dir := t.TempDir()
	var room, used int64
	measure := func(string) (uint64, error) {
		used = 0
		err := filepath.WalkDir(dir, func(_ string, e os.DirEntry, err error) error {
			if err == nil && e.Type().IsRegular() {
				info, statErr := e.Info()
				used, err = used+info.Size(), statErr
			}
			return err
		})
		return uint64(keptFree + max(room-used, 0)), err
	}
	freeSpace = measure
	defer func() { freeSpace = availableBytes }()

	for _, tc := range []struct {
		what           string
		room, declared int64
		mayRead        int64
	}{
		{"declared size", size * 3 / 2, size, 4096},
		{"no declared size, too large to extract", size * 3 / 2, -1, size},
		{"no declared size, too large to store", size / 2, -1, size/2 + 64<<10},
	} {
		room = tc.room
		src := bytes.NewReader(zipped.Bytes())
		_, err := Import(t.Context(), dir, src, tc.declared)
		if !errors.Is(err, ErrNoRoom) {
			t.Errorf("%s: %v", tc.what, err)
		}
		if read := size - int64(src.Len()); read > tc.mayRead {
			t.Errorf("%s: read %d of %d bytes", tc.what, read, size)
		}
		if used > room {
			t.Errorf("%s: used %d bytes of %d", tc.what, used, room)
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Errorf("%s: left %v %v", tc.what, entries, err)
		}
	}
	room = size * 2
	if _, err := Import(t.Context(), dir, &zipped, size); err != nil {
		t.Errorf("with room for the ZIP and its contents: %v", err)
	}
}
