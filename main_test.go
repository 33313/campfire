package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/33313/campfire/internal/backup"
	"github.com/33313/campfire/internal/config"
	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/store"
)

func TestSubcommandIsReadOnEitherSideOfTheFlags(t *testing.T) {
	for _, args := range [][]string{
		{"init", "-config", "%s"},
		{"-config", "%s", "init"},
	} {
		path := filepath.Join(t.TempDir(), "campfire.json")
		spelled := append([]string(nil), args...)
		for i, a := range spelled {
			spelled[i] = strings.ReplaceAll(a, "%s", path)
		}
		if err := run(spelled); err != nil {
			t.Fatalf("%v: %v", spelled, err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%v wrote no configuration file", spelled)
		}
	}
}

func TestVersionNeedsNoConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campfire.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"version", "-config", path},
		{"-config", path, "version"},
		{"-version", "-config", path},
	} {
		if err := run(args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

func TestAnArgumentNothingReadsIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campfire.json")
	err := run([]string{"init", "-config", path, "wat"})
	if err == nil || !strings.Contains(err.Error(), "takes no arguments") {
		t.Fatalf("got %v, want a complaint about the extra argument", err)
	}
}

func TestHelpSucceeds(t *testing.T) {
	for _, args := range [][]string{{"-h"}, {"--help"}, {"help"}, {"restore", "-h"}, {"restore", "x.db", "-help"}} {
		if err := run(args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	if err := run([]string{"-nonsense"}); err == nil || !strings.Contains(err.Error(), "-nonsense") {
		t.Errorf("an unknown flag gave %v", err)
	}
}

func TestAMissingConfigurationFileStopsTheCommand(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "campfire.josn")
	err := run([]string{"check", "-data", dir, "-config", path})
	if err == nil || !strings.Contains(err.Error(), path+" does not exist") {
		t.Fatalf("got %v, want the missing file named", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "campfire.db")); !os.IsNotExist(err) {
		t.Fatalf("a mistyped -config created a database: %v", err)
	}
}

func TestDataDirectoryWithURICharacters(t *testing.T) {
	name := "50%20 a#b"
	if runtime.GOOS != "windows" {
		name += "?c"
	}
	parent := t.TempDir()
	dir := filepath.Join(parent, name)
	if err := run([]string{"snapshot", "-data", dir}); err != nil {
		t.Fatal(err)
	}
	snaps, err := backup.List(filepath.Join(dir, "snapshots"))
	if err != nil || len(snaps) != 1 {
		t.Fatalf("snapshots: %v %v", snaps, err)
	}
	if err := run([]string{"restore", snaps[0].Path, "-data", dir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "campfire.db")); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 1 {
		t.Fatalf("files outside the data directory: %v %v", entries, err)
	}

	misplaced := filepath.Join(parent, "50%20 a")
	if err := os.Rename(filepath.Join(dir, "campfire.db"), misplaced); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"check", "-data", dir}); err == nil || !strings.Contains(err.Error(), "move "+misplaced) {
		t.Fatalf("a database left by an earlier version gave %v", err)
	}
}

func TestDataDirectoryHoldsEverything(t *testing.T) {
	dir := t.TempDir()
	if err := run([]string{"init", "-data", dir}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(filepath.Join(dir, "campfire.json"), "elsewhere")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database != filepath.Join(dir, "campfire.db") || cfg.Snapshots.Dir != filepath.Join(dir, "snapshots") {
		t.Fatalf("init in %s wrote database %s, snapshots %s", dir, cfg.Database, cfg.Snapshots.Dir)
	}
}

func TestMovingTheDataDirectory(t *testing.T) {
	old, to := t.TempDir(), filepath.Join(t.TempDir(), "elsewhere")
	configPath := filepath.Join(old, "campfire.json")
	cfg := config.Default(old)
	db, err := store.Open(cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := core.New(db).Bootstrap(context.Background(), "root", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	png := "\x89PNG\r\n\x1a\n"
	image, err := core.New(db).UploadImage(t.Context(), core.Actor{UserID: 1, IsAdmin: true}, strings.NewReader(png), 1024)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := backup.Take(context.Background(), db, cfg.Snapshots.Dir)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	for dir, why := range map[string]string{"relative": "full path", old: "already there"} {
		if err := checkMoveTarget(cfg, configPath, dir); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("moving to %s: got %v, want %q", dir, err, why)
		}
	}
	if err := checkMoveTarget(cfg, configPath, to); err != nil {
		t.Fatal(err)
	}
	if err := moveData(cfg, configPath, to); err != nil {
		t.Fatal(err)
	}

	moved, err := config.Load(configPath, old)
	if err != nil {
		t.Fatal(err)
	}
	if moved.Database != filepath.Join(to, "campfire.db") || moved.Snapshots.Dir != filepath.Join(to, "snapshots") {
		t.Fatalf("the configuration points at %s and %s", moved.Database, moved.Snapshots.Dir)
	}
	db, err = store.Open(moved.Database)
	if err != nil {
		t.Fatal(err)
	}
	needs, err := core.New(db).NeedsBootstrap(context.Background())
	var data []byte
	if err := db.R.QueryRow(`SELECT data FROM media_chunks WHERE media_id=?`, image).Scan(&data); err != nil || string(data) != png {
		t.Fatalf("the moved database lost its upload: %v", err)
	}
	db.Close()
	if err != nil || needs {
		t.Fatalf("the moved database lost its account: %v", err)
	}
	copied, err := backup.List(moved.Snapshots.Dir)
	if err != nil || len(copied) != 1 || !copied[0].Taken.Equal(snap.Taken) {
		t.Fatalf("snapshots after the move: %v, %v; want one taken %v", copied, err, snap.Taken)
	}
	if _, err := os.Stat(cfg.Database); err != nil {
		t.Fatal("the old database is gone")
	}
	if err := checkMoveTarget(moved, configPath, filepath.Dir(cfg.Database)); err == nil {
		t.Fatal("moving back over the old campfire.db was allowed")
	}
}

func TestSnapshotRestoreAndCheckFromTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "campfire.db")
	snaps := filepath.Join(dir, "snapshots")
	cfg := filepath.Join(dir, "campfire.json")
	body := fmt.Sprintf(`{"database":%q,"snapshots":{"enabled":true,"dir":%q,"keep":3}}`, dbPath, snaps)
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	var admin core.Actor
	var teamID int64
	withService := func(fn func(*core.Service)) {
		t.Helper()
		db, err := store.Open(dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		fn(core.New(db))
	}
	create := func(title string) {
		t.Helper()
		withService(func(svc *core.Service) {
			if _, err := svc.CreateItem(ctx, admin, core.NewItem{Kind: store.KindTicket, TeamID: teamID, Title: title}); err != nil {
				t.Fatal(err)
			}
		})
	}
	withService(func(svc *core.Service) {
		u, err := svc.Bootstrap(ctx, "root", "correct horse battery")
		if err != nil {
			t.Fatal(err)
		}
		admin = core.Actor{UserID: u.ID, Username: u.Username, IsAdmin: true}
		team, err := svc.CreateTeam(ctx, admin, "Solstice", "SOL")
		if err != nil {
			t.Fatal(err)
		}
		teamID = team.ID
	})

	create("before the snapshot")
	if err := run([]string{"-config", cfg, "snapshot"}); err != nil {
		t.Fatal(err)
	}
	taken, err := backup.List(snaps)
	if err != nil || len(taken) != 1 {
		t.Fatalf("snapshots: %v, %v", taken, err)
	}
	create("after the snapshot")

	if err := run([]string{"-config", cfg, "restore", filepath.Base(taken[0].Path)}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-config", cfg, "check"}); err != nil {
		t.Fatal(err)
	}
	withService(func(svc *core.Service) {
		page, err := svc.ListItems(ctx, admin, core.Filter{}, "", 50)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Items) != 1 || page.Items[0].Title != "before the snapshot" {
			t.Fatalf("restored %+v, want only what the snapshot held", page.Items)
		}
	})
}

func TestResetAccountWhileTheDatabaseIsOpen(t *testing.T) {
	dir := t.TempDir()
	if err := run([]string{"reset-account", "-data", dir, "root"}); err == nil || !strings.Contains(err.Error(), "-data") {
		t.Fatalf("with no database: %v, want advice about -data", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "campfire.db")); !os.IsNotExist(err) {
		t.Fatalf("a reset in the wrong directory created a database: %v", err)
	}

	db, err := store.Open(filepath.Join(dir, "campfire.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc, ctx := core.New(db), context.Background()
	if _, err := svc.Bootstrap(ctx, "root", "correct horse battery"); err != nil {
		t.Fatal(err)
	}

	if err := run([]string{"reset-account", "-data", dir}); err == nil || !strings.Contains(err.Error(), "username") {
		t.Fatalf("with no username: %v", err)
	}
	if err := run([]string{"reset-account", "-data", dir, "nobody"}); err == nil || !strings.Contains(err.Error(), "nobody") {
		t.Fatalf("with an unknown username: %v", err)
	}
	stdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	err = run([]string{"reset-account", "-data", dir, "root"})
	os.Stdout = stdout
	w.Close()
	if err != nil {
		t.Fatal(err)
	}
	printed, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	password, ended := strings.CutSuffix(string(printed), "\n")
	if res, err := svc.SignIn(ctx, "root", password, ""); err != nil || res.Token == "" || !ended {
		t.Fatalf("signing in with what was printed, %q: %+v, %v", printed, res, err)
	}

	if _, err := db.W.Exec(fmt.Sprintf("PRAGMA user_version = %d", store.Version()-1)); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"reset-account", "-data", dir, "root"}); err == nil || !strings.Contains(err.Error(), "older version") {
		t.Fatalf("with a database that needs migrating: %v", err)
	}
}

func TestSnapshotBeforeMigrationIsTheWayBack(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "campfire.db")
	snaps := filepath.Join(dir, "snapshots")
	cfg := filepath.Join(dir, "campfire.json")
	body := fmt.Sprintf(`{"database":%q,"snapshots":{"enabled":true,"dir":%q,"keep":3}}`, dbPath, snaps)
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	setVersion := func(v int) {
		t.Helper()
		db, err := store.OpenMigrating(dbPath, func(*store.DB, int) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.W.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, v)); err != nil {
			t.Fatal(err)
		}
	}
	taken := func() []string {
		t.Helper()
		paths, _ := filepath.Glob(filepath.Join(snaps, "before-migration-*.db"))
		return paths
	}

	v1, err := os.ReadFile("internal/store/testdata/v1.sql")
	if err != nil {
		t.Fatal(err)
	}
	oldDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oldDB.Exec(string(v1)); err != nil {
		oldDB.Close()
		t.Fatal(err)
	}
	oldDB.Close()
	if err := run([]string{"-config", cfg, "check"}); err != nil {
		t.Fatal(err)
	}
	if v, _ := store.FileVersion(dbPath); v != store.Version() || len(taken()) != 1 {
		t.Fatalf("after opening: version %d, snapshots %v", v, taken())
	}
	snap := taken()[0]
	older := filepath.Join(dir, "older.db")
	if err := backup.Restore(snap, older); err != nil {
		t.Fatal(err)
	}
	if v, _ := store.FileVersion(older); v != 0 {
		t.Fatalf("the snapshot restored at version %d, want the older 0", v)
	}

	setVersion(store.Version() + 1)
	if err := run([]string{"-config", cfg, "check"}); err == nil || !strings.Contains(err.Error(), "campfire restore "+snap) {
		t.Fatalf("a newer file was not refused with the way back: %v", err)
	}

	if err := run([]string{"-config", cfg, "restore", snap}); err != nil {
		t.Fatal(err)
	}
	if v, _ := store.FileVersion(dbPath); v != store.Version() || len(taken()) != 2 {
		t.Fatalf("after restoring: version %d, snapshots %v", v, taken())
	}
}

func TestRestoreAtReadsAMoment(t *testing.T) {
	for _, s := range []string{"2026-10-03T14:05:00+02:00", "2026-10-03 14:05", "2026-10-03 14:05:09"} {
		if _, err := parseMoment(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	if _, err := parseMoment("yesterday"); err == nil {
		t.Error("yesterday was read as a moment")
	}
	dir := t.TempDir()
	if err := run([]string{"-data", dir, "-at", "latest", "check"}); err == nil || !strings.Contains(err.Error(), "-at is for restore") {
		t.Errorf("-at on check: %v", err)
	}
	if err := run([]string{"-data", dir, "restore", "-at", "latest"}); err == nil || !strings.Contains(err.Error(), "replica") {
		t.Errorf("restore -at with no replica: %v", err)
	}
}

func TestPartialSnapshotsKeepLastCompleteBackup(t *testing.T) {
	cfg := config.Default(t.TempDir())
	cfg.Snapshots.Keep = 1
	db, err := store.Open(cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := core.New(db)
	user, err := svc.Bootstrap(t.Context(), "root", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	complete, err := takeSnapshot(t.Context(), cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	data := "\x89PNG\r\n\x1a\n"
	id, err := svc.UploadImage(t.Context(), core.Actor{UserID: user.ID}, strings.NewReader(data), 1024)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.W.Exec("UPDATE media_chunks SET data=zeroblob(length(data)) WHERE media_id=?", id); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		partial, err := takeSnapshot(t.Context(), cfg, db)
		if err == nil || len(partial.Missing) != 1 || partial.Missing[0] != id {
			t.Fatalf("expected partial snapshot: %+v %v", partial, err)
		}
		snaps, err := backup.List(cfg.Snapshots.Dir)
		if err != nil || len(snaps) != 2 || snaps[0].Path != partial.Path || snaps[1].Path != complete.Path {
			t.Fatalf("retention during failure: %+v %v", snaps, err)
		}
	}
	if _, err := db.W.Exec("UPDATE media_chunks SET data=? WHERE media_id=?", []byte(data), id); err != nil {
		t.Fatal(err)
	}
	next, err := takeSnapshot(t.Context(), cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	snaps, err := backup.List(cfg.Snapshots.Dir)
	if err != nil || len(snaps) != 1 || snaps[0].Path != next.Path {
		t.Fatalf("retention after repair: %+v %v", snaps, err)
	}
}

func TestBrowserRestorePreservesCurrentDatabaseAndExpiresAccess(t *testing.T) {
	ctx := t.Context()
	cfg := config.Default(t.TempDir())
	db, err := store.Open(cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := core.New(db)
	user, err := svc.Bootstrap(ctx, "root", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	login, err := svc.SignIn(ctx, user.Username, "correct horse battery", "")
	if err != nil {
		t.Fatal(err)
	}
	actor := core.Actor{UserID: user.ID, Username: user.Username, IsAdmin: true}
	token, err := svc.IssueAgentToken(ctx, actor, "test")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := takeSnapshot(ctx, cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateTeam(ctx, actor, "After", "AF"); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareRestore(ctx, cfg, actor, snap.Path, []int64{999}); err == nil {
		t.Fatal("accepted a different set of missing files")
	}
	install, err := prepareRestore(ctx, cfg, actor, snap.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := install(); err != nil {
		t.Fatal(err)
	}
	old, err := filepath.Glob(cfg.Database + ".replaced-*")
	if err != nil || len(old) != 1 {
		t.Fatalf("saved database: %v %v", old, err)
	}
	for path, want := range map[string]int{cfg.Database: 0, old[0]: 1} {
		restored, err := store.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer restored.Close()
		var teams int
		if err := restored.R.QueryRow("SELECT count(*) FROM teams").Scan(&teams); err != nil || teams != want {
			t.Fatalf("%s: %d teams, want %d: %v", path, teams, want, err)
		}
		s := core.New(restored)
		session, err := s.ResolveSession(ctx, login.Token)
		if err != nil || (session.UserID != 0) != (want == 1) {
			t.Fatalf("session for %s: %v %v", path, session, err)
		}
		agent, err := s.ResolveAgentToken(ctx, token.Token)
		if err != nil || (agent.UserID != 0) != (want == 1) {
			t.Fatalf("agent for %s: %v %v", path, agent, err)
		}
		page, err := s.Log(ctx, actor, store.EventFilter{Field: "snapshot_restored"}, 0, 10)
		if err != nil || len(page.Events) != 1-want {
			t.Fatalf("restores recorded in %s: %v %v", path, page, err)
		}
		for _, e := range page.Events {
			if e.ActorName != "root" || e.NewValue != filepath.Base(snap.Path) {
				t.Fatalf("restore recorded as %+v", e)
			}
		}
	}
}
