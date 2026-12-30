package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func Testing(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "campfire.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestOpenCreatesTheSchemaOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campfire.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	seedTeam(t, db)
	db.Close()

	again, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer again.Close()
	var n int
	if err := again.R.QueryRow(`SELECT count(*) FROM teams`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("reopened with %d teams: %v", n, err)
	}
}

func TestOnlyTheOwnerCanReadTheDatabase(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no file modes")
	}
	path := filepath.Join(t.TempDir(), "campfire.db")
	check := func(when string) {
		t.Helper()
		db, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.W.Exec(`CREATE TABLE IF NOT EXISTS written (n INTEGER)`); err != nil {
			t.Fatal(err)
		}
		for _, suffix := range []string{"", "-wal", "-shm"} {
			info, err := os.Stat(path + suffix)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o600 {
				t.Errorf("%s, campfire.db%s is %v", when, suffix, info.Mode().Perm())
			}
		}
	}
	check("new")
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	check("opened again after an earlier version made it readable")
}

func TestCorruptionIsFoundInRecordsAndMedia(t *testing.T) {
	for _, table := range []string{"users", "media_chunks"} {
		t.Run(table, func(t *testing.T) {
			ctx := t.Context()
			path := filepath.Join(t.TempDir(), "campfire.db")
			db, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.W.Exec(`INSERT INTO users (id,username,username_folded,password_hash,created_at) VALUES (1,'marta','marta','x',1);
				INSERT INTO media (id,uploader_id,filename,content_type,size,status,created_at) VALUES (1,1,'a.png','image/png',1000,'pending',1);
				INSERT INTO media_chunks (media_id,part,data) VALUES (1,0,randomblob(1000))`); err != nil {
				t.Fatal(err)
			}
			if err := errors.Join(db.CheckRecords(ctx), db.CheckIntegrity(ctx), db.ScanMedia().Next(ctx)); err != nil {
				t.Fatalf("an intact database: %v", err)
			}
			var page, size int64
			if err := db.R.QueryRow(`SELECT rootpage, page_size FROM sqlite_schema, pragma_page_size WHERE name=?`, table).Scan(&page, &size); err != nil {
				t.Fatal(err)
			}
			db.Close()
			f, err := os.OpenFile(path, os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.WriteAt(make([]byte, size), (page-1)*size); err != nil {
				t.Fatal(err)
			}
			f.Close()

			db, err = Open(path)
			if table == "users" {
				if err == nil {
					db.Close()
					t.Fatal("opened a database with corrupt records")
				}
				return
			}
			if err != nil {
				t.Fatalf("corrupt media kept the records from opening: %v", err)
			}
			defer db.Close()
			scan := db.ScanMedia()
			if err := errors.Join(scan.Next(ctx), scan.Next(ctx)); err == nil {
				t.Error("reading the media found nothing wrong")
			}
			if err := db.CheckIntegrity(ctx); err == nil {
				t.Error("the full check found nothing wrong")
			}
		})
	}
}

func TestEveryPastVersionMigrates(t *testing.T) {
	want := shape(t, Testing(t))
	for v := 0; v < Version(); v++ {
		t.Run(fmt.Sprintf("v%d", v), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "campfire.db")
			old, err := sql.Open("sqlite", dsn(path, false))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := old.Exec(schemaAt(t, max(v, 1))); err != nil {
				t.Fatalf("version %d schema: %v", v, err)
			}
			if _, err := old.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, v)); err != nil {
				t.Fatal(err)
			}
			old.Close()

			snapshots := 0
			db, err := OpenMigrating(path, func(*DB, int) error { snapshots++; return nil })
			if err != nil {
				t.Fatalf("version %d: %v", v, err)
			}
			defer db.Close()
			got, err := userVersion(db.W)
			if err != nil {
				t.Fatal(err)
			}
			if snapshots != 1 || got != Version() {
				t.Fatalf("%d snapshots, now version %d, want one snapshot and version %d", snapshots, got, Version())
			}
			if have := shape(t, db); have != want {
				migrated, fresh := strings.Split(have, "\n"), strings.Split(want, "\n")
				for i := range min(len(migrated), len(fresh)) {
					if migrated[i] != fresh[i] {
						t.Fatalf("first schema difference after migration: got %q, want %q", migrated[i], fresh[i])
					}
				}
				t.Fatalf("schema length after migration: got %d lines, want %d", len(migrated), len(fresh))
			}
		})
	}
}

func TestTheEarlyTabBuildsFileMigrates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campfire.db")
	old, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{schemaAt(t, 3), migrations[3], `PRAGMA user_version = 4`,
		`INSERT INTO appearance (id, colour_mode, hidden_groups, hidden_colours, title) VALUES (1, 'hex', 'work', 'rose slate', 'Worldchan')`} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	db, err := OpenMigrating(path, func(*DB, int) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if shape(t, db) != shape(t, Testing(t)) {
		t.Fatal("the migrated file's schema is not a new file's")
	}
	ap, err := GetAppearance(t.Context(), db.R)
	if err != nil || ap.Title != "Worldchan" || ap.ColorMode != "hex" || !slices.Equal(ap.HiddenColors, []string{"rose", "slate"}) {
		t.Fatalf("the appearance is %+v after migrating: %v", ap, err)
	}
}

func TestMigrationKeepsEmailAddressesAsContacts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campfire.db")
	old, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{schemaAt(t, 12), `PRAGMA user_version = 12`,
		`INSERT INTO users (id, username, username_folded, password_hash, email, email_folded, created_at)
		 VALUES (1, 'marta', 'marta', 'x', 'Marta@example.invalid', 'marta@example.invalid', 1), (2, 'sam', 'sam', 'x', NULL, NULL, 1)`} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	db, err := OpenMigrating(path, func(*DB, int) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for id, want := range map[int64]string{1: "Marta@example.invalid", 2: ""} {
		u, err := UserByID(t.Context(), db.R, id)
		if err != nil || u.Contact != want {
			t.Fatalf("user %d has the contact %q, want %q: %v", id, u.Contact, want, err)
		}
	}
}

func TestMigrationTakesTheLastLoginFromTheNewestSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campfire.db")
	old, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{schemaAt(t, 5), `PRAGMA user_version = 5`,
		`INSERT INTO users (id, username, username_folded, password_hash, created_at) VALUES (1, 'marta', 'marta', 'x', 1), (2, 'sam', 'sam', 'x', 1)`,
		`INSERT INTO sessions (token_hash, user_id, created_at, last_used_at, expires_at) VALUES ('a', 1, 100, 900, 9999), ('b', 1, 200, 300, 9999)`} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	db, err := OpenMigrating(path, func(*DB, int) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for id, want := range map[int64]int64{1: 200, 2: 0} {
		u, err := UserByID(t.Context(), db.R, id)
		if err != nil {
			t.Fatal(err)
		}
		if u.LastLoginAt != want {
			t.Fatalf("user %d: last login %d, want %d", id, u.LastLoginAt, want)
		}
	}
}

func TestMigrationShortensRanksInTheSameOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campfire.db")
	old, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		t.Fatal(err)
	}
	old.SetMaxOpenConns(1)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := old.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(schemaAt(t, 8))
	exec(`PRAGMA user_version = 8`)
	exec(`INSERT INTO users (id, username, username_folded, password_hash, created_at) VALUES (1,'ann','ann','h',1)`)
	exec(`INSERT INTO teams (id, name, name_folded, short_code, short_code_folded, created_at)
		VALUES (1,'Solstice','solstice','SOL','sol',1), (2,'Terra','terra','TER','ter',1)`)
	exec(`INSERT INTO work_states (id, team_id, name, name_folded, role, position, created_at)
		VALUES (1,1,'Backlog','backlog','default',1,1), (2,1,'To Do','to do','accepted',2,1),
		       (3,2,'Backlog','backlog','default',1,1), (4,2,'To Do','to do','accepted',2,1)`)

	appended := make([]string, 1500)
	squeezed := make([]string, 200)
	last, below := "V", "z"
	for i := range appended {
		appended[i] = last
		if last, err = RankBetween(last, strings.Repeat("z", 500)); err != nil {
			t.Fatal(err)
		}
	}
	for i := range squeezed {
		if below, err = RankBetween("V", below); err != nil {
			t.Fatal(err)
		}
		squeezed[i] = below
	}
	exec(`BEGIN`)
	number := 0
	for state, ranks := range map[int][]string{1: appended, 2: squeezed, 3: appended} {
		for i := range ranks {
			number++
			exec(`INSERT INTO items (kind, origin_team_id, number, team_id, title, reporter_id, state_id, rank, created_at, updated_at)
				VALUES ('ticket', 1, ?, ?, 't', 1, ?, ?, 1, 1)`, number, (state+1)/2, state, ranks[(i*7+3)%len(ranks)])
		}
	}
	exec(`COMMIT`)

	order := func(db *sql.DB, state int64) []int64 {
		t.Helper()
		ids, err := idsOf(t.Context(), db, `SELECT id FROM items WHERE state_id = ? ORDER BY rank, id`, state)
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}
	before := map[int64][]int64{1: order(old, 1), 2: order(old, 2), 3: order(old, 3)}
	old.Close()

	db, err := OpenMigrating(path, func(*DB, int) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for state, want := range before {
		filter := ItemFilter{StateIDs: []int64{state}}
		var got []int64
		for cursor := ""; ; {
			items, next, err := ListItems(t.Context(), db.R, filter, cursor, 200)
			if err != nil {
				t.Fatal(err)
			}
			for _, it := range items {
				if len(it.Rank) > rankWidth || it.Version != 1 || it.UpdatedAt != 1 {
					t.Fatalf("state %d: %+v", state, it)
				}
				got = append(got, it.ID)
			}
			if cursor = next; cursor == "" {
				break
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("state %d changed order", state)
		}
		if _, _, err := ListItems(t.Context(), db.R, filter, appended[100], 200); !errors.Is(err, ErrStaleCursor) {
			t.Fatalf("a cursor from before the migration: %v", err)
		}
	}
}

func TestMigrationShowsADoubledRelationOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campfire.db")
	old, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{schemaAt(t, 11), `PRAGMA user_version = 11`,
		`INSERT INTO users (id, username, username_folded, password_hash, created_at) VALUES (1, 'marta', 'marta', 'x', 1)`,
		`INSERT INTO teams (id, name, name_folded, short_code, short_code_folded, created_at) VALUES (1, 'Solstice', 'solstice', 'SOL', 'sol', 1)`,
		`INSERT INTO work_states (id, team_id, name, name_folded, role, position, created_at) VALUES (1, 1, 'Backlog', 'backlog', 'default', 1, 1)`,
		`INSERT INTO items (id, kind, origin_team_id, number, team_id, title, reporter_id, state_id, rank, created_at, updated_at)
			VALUES (1, 'ticket', 1, 1, 1, 'a', 1, 1, 'A', 1, 1), (2, 'ticket', 1, 2, 1, 'b', 1, 1, 'B', 1, 1)`,
		`INSERT INTO relations (id, from_item_id, to_item_id, kind, created_by, created_at)
			VALUES (1, 2, 1, 'relates_to', 1, 1), (2, 1, 2, 'relates_to', 1, 2), (3, 1, 2, 'blocks', 1, 3), (4, 2, 1, 'blocks', 1, 4)`} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	db, err := OpenMigrating(path, func(*DB, int) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	left, err := idsOf(t.Context(), db.R, `SELECT id FROM relations ORDER BY id`)
	if err != nil || !slices.Equal(left, []int64{1, 3, 4}) {
		t.Fatalf("relations %v are left, want 1, 3 and 4: %v", left, err)
	}
}

func schemaAt(t *testing.T, v int) string {
	t.Helper()
	if v == Version() {
		return schema
	}
	b, err := os.ReadFile(fmt.Sprintf("testdata/v%d.sql", v))
	if err != nil {
		t.Fatalf("no schema for version %d: copy schema.sql to testdata/v%d.sql before adding a migration from it", v, v)
	}
	return string(b)
}

func shape(t *testing.T, db *DB) string {
	t.Helper()
	rows, err := db.W.Query(`
		SELECT m.type || ' ' || m.name || coalesce(' ' || p.name || ' ' || p.type || ' ' || p."notnull" || ' ' || coalesce(p.dflt_value, '') || ' ' || p.pk, '')
		FROM sqlite_master m LEFT JOIN pragma_table_info(m.name) p ON m.type = 'table'
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		b.WriteString(line + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestMigrationNeedsItsSnapshotAndRunsAtomically(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campfire.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	before := Version()
	defer func(m []string) { migrations = m }(migrations)
	migrations = append(migrations, `ALTER TABLE labels ADD COLUMN colour TEXT`)
	colour := func() (n int) {
		db, _ := sql.Open("sqlite", dsn(path, true))
		defer db.Close()
		db.QueryRow(`SELECT count(*) FROM pragma_table_info('labels') WHERE name = 'colour'`).Scan(&n)
		return n
	}

	if _, err := Open(path); err == nil {
		t.Fatal("migrated without a snapshot")
	}
	if _, err := OpenMigrating(path, func(*DB, int) error { return errors.New("disk full") }); err == nil || colour() != 0 {
		t.Fatalf("migrated after the snapshot failed: %v", err)
	}

	migrations = append(migrations, `ALTER TABLE nowhere ADD COLUMN x TEXT`)
	if _, err := OpenMigrating(path, func(*DB, int) error { return nil }); err == nil || colour() != 0 {
		t.Fatalf("a failed migration left half its changes: %v", err)
	}
	migrations = migrations[:len(migrations)-1]

	from := 0
	db, err = OpenMigrating(path, func(_ *DB, v int) error { from = v; return nil })
	if err != nil || from != before || colour() != 1 {
		t.Fatalf("migrate: %v, snapshot saw version %d, colour columns %d", err, from, colour())
	}
	db.Close()

	migrations = migrations[:len(migrations)-1]
	if _, err := Open(path); !errors.Is(err, ErrTooNew) {
		t.Fatalf("opened a file newer than the binary: %v", err)
	}
}

func TestWriteRollsBackOnError(t *testing.T) {
	db := Testing(t)
	want := context.Canceled
	err := db.Write(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO labels (name, name_folded, created_at) VALUES ('x','x',1)`); err != nil {
			return err
		}
		return want
	})
	if err != want {
		t.Fatalf("Write returned %v, want %v", err, want)
	}
	var n int
	if err := db.R.QueryRow(`SELECT count(*) FROM labels`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("rolled-back insert left %d rows", n)
	}
}

func TestUniqueViolationIsRecognised(t *testing.T) {
	db := Testing(t)
	ins := `INSERT INTO labels (name, name_folded, created_at) VALUES ('API','api',1)`
	if _, err := db.W.Exec(ins); err != nil {
		t.Fatal(err)
	}
	_, err := db.W.Exec(ins)
	if !IsUniqueViolation(err) {
		t.Fatalf("second insert: IsUniqueViolation(%v) = false", err)
	}
	if got := ConstraintIndex(err); got != "labels.name_folded" {
		t.Fatalf("ConstraintIndex = %q", got)
	}
}

func TestItemKindConstraints(t *testing.T) {
	db := Testing(t)
	seedTeam(t, db)
	_, err := db.W.Exec(`
		INSERT INTO items (kind, origin_team_id, number, team_id, title, reporter_id,
		                   state_id, rank, icon, created_at, updated_at)
		VALUES ('ticket', 1, 1, 1, 't', 1, 1, 'V', 'bug', 1, 1)`)
	if err == nil {
		t.Fatal("a ticket was allowed an icon")
	}
	if _, err := db.W.Exec(`
		INSERT INTO items (id, kind, origin_team_id, number, team_id, title, reporter_id,
		                   state_id, rank, created_at, updated_at)
		VALUES (10, 'bucket', 1, 2, 1, 'b', 1, 1, 'W', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	_, err = db.W.Exec(`
		INSERT INTO items (kind, origin_team_id, number, team_id, title, reporter_id,
		                   state_id, rank, bucket_id, created_at, updated_at)
		VALUES ('bucket', 1, 3, 1, 'b2', 1, 1, 'X', 10, 1, 1)`)
	if err == nil {
		t.Fatal("a bucket was allowed to sit inside another bucket")
	}
}

func seedTeam(t *testing.T, db *DB) {
	t.Helper()
	stmts := []string{
		`INSERT INTO users (id, username, username_folded, password_hash, created_at) VALUES (1,'ann','ann','h',1)`,
		`INSERT INTO teams (id, name, name_folded, short_code, short_code_folded, created_at) VALUES (1,'Solstice','solstice','SOL','sol',1)`,
		`INSERT INTO work_states (id, team_id, name, name_folded, role, position, created_at) VALUES (1,1,'Backlog','backlog','default',1,1)`,
	}
	for _, s := range stmts {
		if _, err := db.W.Exec(s); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
}
