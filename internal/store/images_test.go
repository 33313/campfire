package store

import (
	"bytes"
	"database/sql"
	"io"
	"path/filepath"
	"testing"

	"github.com/33313/campfire/internal/require"
)

func TestMigrateSharedAndUnreferencedImages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite", dsn(path, false))
	require.NoError(t, err)
	defer old.Close()
	require.Exec(t, old, schemaAt(t, 6))
	seedTeam(t, &DB{W: old})
	require.Exec(t, old, `PRAGMA user_version=6;
		INSERT INTO items (id,kind,origin_team_id,number,team_id,title,description,reporter_id,state_id,rank,created_at,updated_at)
		VALUES (1,'ticket',1,1,1,'first','![first](/api/images/9)',1,1,'a',1,1),
		       (2,'bucket',1,2,1,'second','',1,1,'b',1,1);
		INSERT INTO comments (item_id,author_id,body,created_at,updated_at)
		VALUES (2,1,'![a](/api/images/9) ![b](/api/images/9)',1,1)`)
	data := append(bytes.Repeat([]byte{1}, MediaChunkSize), 2, 3, 4)
	for _, id := range []int{9, 17} {
		require.Exec(t, old, `INSERT INTO images VALUES (?,1,'image/png',?,123)`, id, data)
	}
	old.Close()
	db, err := OpenMigrating(path, func(*DB, int) error { return nil })
	require.NoError(t, err)
	defer db.Close()
	var links int
	if err := db.R.QueryRow(`SELECT count(*) FROM legacy_media_items WHERE media_id=9`).Scan(&links); err != nil || links != 2 {
		t.Fatalf("shared references: %d, %v", links, err)
	}
	shared, err := MediaByID(t.Context(), db.R, 9)
	if err != nil || shared.UploaderID != 1 || len(shared.References) != 2 || shared.URL != "/api/images/9" {
		t.Fatal(shared, err)
	}
	for _, ref := range shared.References {
		if got, err := MediaID(t.Context(), db.R, ref.Identifier, shared.Name); err != nil || got != shared.ID {
			t.Fatal(ref, got, err)
		}
	}
	orphan, err := MediaByID(t.Context(), db.R, 17)
	if err != nil || orphan.UploaderID != 1 || len(orphan.References) != 0 || orphan.URL != "/api/images/17" {
		t.Fatal(orphan, err)
	}
	for _, id := range []int64{9, 17} {
		img, err := ImageByID(t.Context(), db.R, id)
		if err != nil || img.ContentType != "image/png" {
			t.Fatalf("image %d did not survive migration: %v", id, err)
		}
		got, err := io.ReadAll(img.Reader)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("image %d data changed: %v", id, err)
		}
		r := MediaReader(t.Context(), db.R, id, int64(len(data)))
		buf := make([]byte, 5)
		n, err := r.ReadAt(buf, MediaChunkSize-1)
		if n != 4 || err != io.EOF || !bytes.Equal(buf[:n], []byte{1, 2, 3, 4}) {
			t.Fatalf("range spanning chunks: %v, %v", buf, err)
		}
	}
}
