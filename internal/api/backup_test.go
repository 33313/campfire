package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/33313/campfire/internal/backup"
	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/store"
)

func signedInAdmin(t *testing.T) (*client, *Server) {
	t.Helper()
	c, _, api := newTestServer(t)
	c.must("POST", "/api/instance/bootstrap", map[string]string{
		"username": "root", "password": "correct horse battery"})
	c.must("POST", "/api/auth/signin", map[string]string{
		"username": "root", "password": "correct horse battery"})
	return c, api
}

func TestSnapshotsRefuseCrossOriginWrites(t *testing.T) {
	c, api := signedInAdmin(t)
	taken := 0
	api.Snapshots.Take = func(context.Context) (backup.Snapshot, error) {
		taken++
		return backup.Snapshot{Path: "s.db"}, nil
	}

	req, _ := http.NewRequest("POST", c.base+"/api/snapshots", nil)
	req.Header.Set("Origin", "https://elsewhere.example")
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden || taken != 0 {
		t.Fatalf("a cross-origin snapshot returned %d and took %d", res.StatusCode, taken)
	}
	c.must("POST", "/api/snapshots", nil)
	if taken != 1 {
		t.Fatalf("a same-origin snapshot took %d", taken)
	}
}

func TestRestoreOnlyNamesASnapshotInTheDirectory(t *testing.T) {
	c, api := signedInAdmin(t)
	api.Snapshots.Dir = t.TempDir()
	elsewhere := filepath.Join(t.TempDir(), "s.db")
	db, err := store.Open(elsewhere)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	if code, _ := c.do("POST", "/api/restore", map[string]string{"path": elsewhere}); code != http.StatusBadRequest {
		t.Fatalf("a snapshot outside the directory returned %d", code)
	}
	raw, _ := os.ReadFile(elsewhere)
	os.WriteFile(filepath.Join(api.Snapshots.Dir, "s.db"), raw, 0o600)
	out := c.must("POST", "/api/restore", map[string]string{"path": elsewhere})
	if want := "campfire restore " + filepath.Join(api.Snapshots.Dir, "s.db"); out["command"] != want {
		t.Fatalf("command %q, want %q", out["command"], want)
	}
}

func TestSnapshotListCarriesSchemaVersions(t *testing.T) {
	c, api := signedInAdmin(t)
	api.Snapshots.Dir = t.TempDir()
	for name, recorded := range map[string]int{"campfire-20260102-000000.db": -1, "campfire-20260101-000000.db": 0} {
		db, err := store.Open(filepath.Join(api.Snapshots.Dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if recorded >= 0 {
			if _, err := db.W.Exec(fmt.Sprintf("PRAGMA user_version = %d", recorded)); err != nil {
				t.Fatal(err)
			}
		}
		db.Close()
	}

	changes, _, cancel := api.bus.Subscribe()
	defer cancel()
	list := func() (map[string]any, []any) {
		t.Helper()
		out := c.must("GET", "/api/snapshots", nil)
		snaps, _ := out["snapshots"].([]any)
		if len(snaps) != 2 {
			t.Fatalf("snapshots %v", out["snapshots"])
		}
		return out, snaps
	}
	if _, snaps := list(); snaps[0].(map[string]any)["checking"] != true || snaps[0].(map[string]any)["verified"] != false {
		t.Fatalf("before the check ran: %v", snaps[0])
	}
	go api.CheckSnapshots(t.Context())
	select {
	case n := <-changes:
		if n.Field != "snapshots" {
			t.Fatalf("announced %+v", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the snapshots were never checked")
	}
	out, snaps := list()
	if first := snaps[0].(map[string]any); first["checking"] != nil || first["verified"] != true {
		t.Fatalf("after the check ran: %v", first)
	}
	newest, oldest := id(snaps[0].(map[string]any)["version"]), id(snaps[1].(map[string]any)["version"])
	if newest != int64(store.Version()) || id(out["version"]) != int64(store.Version()) || oldest != 1 {
		t.Fatalf("snapshot versions %d and %d, binary %v; want %d, 1 and %d",
			newest, oldest, out["version"], store.Version(), store.Version())
	}
}

func TestDeleteSnapshotOnlyRemovesAListedSnapshot(t *testing.T) {
	c, api := signedInAdmin(t)
	api.Snapshots.Dir = t.TempDir()
	snap := filepath.Join(api.Snapshots.Dir, "campfire-20260101-000000.db")
	kept := filepath.Join(api.Snapshots.Dir, "before-migration-1.db")
	for _, path := range []string{snap, kept} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{"before-migration-1.db", "..%2Fcampfire.db", "nothing.db"} {
		if code, _ := c.do("DELETE", "/api/snapshots/"+name, nil); code != http.StatusNotFound {
			t.Errorf("deleting %s returned %d, want 404", name, code)
		}
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("a file the list does not show was removed: %v", err)
	}

	c.must("DELETE", "/api/snapshots/"+filepath.Base(snap), nil)
	if _, err := os.Stat(snap); !os.IsNotExist(err) {
		t.Fatalf("the snapshot is still there: %v", err)
	}
	events, _ := c.must("GET", "/api/log?field=snapshot", nil)["events"].([]any)
	if len(events) != 1 || events[0].(map[string]any)["oldValue"] != filepath.Base(snap) {
		t.Fatalf("the deletion was recorded as %v", events)
	}
}

func TestSnapshotActionsNeedAnInstanceAdmin(t *testing.T) {
	c, api := signedInAdmin(t)
	api.Snapshots.Dir = t.TempDir()
	snap := filepath.Join(api.Snapshots.Dir, "campfire-20260101-000000.db")
	if err := os.WriteFile(snap, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.must("POST", "/api/users", map[string]any{"username": "marta", "password": "correct horse battery"})
	c.must("POST", "/api/auth/signout", nil)
	c.must("POST", "/api/auth/signin", map[string]string{"username": "marta", "password": "correct horse battery"})

	if code, _ := c.do("POST", "/api/snapshots/import", nil); code != http.StatusForbidden {
		t.Fatalf("member import: %d", code)
	}
	if code, _ := c.do("GET", "/api/snapshots/import?size=1", nil); code != http.StatusForbidden {
		t.Fatalf("member import check: %d", code)
	}
	if code, _ := c.do("GET", "/api/snapshots/"+filepath.Base(snap)+"/export", nil); code != http.StatusForbidden {
		t.Fatalf("member export: %d", code)
	}
	if code, _ := c.do("DELETE", "/api/snapshots/"+filepath.Base(snap), nil); code != http.StatusForbidden {
		t.Fatalf("a member's delete returned %d, want 403", code)
	}
	if code, _ := c.do("POST", "/api/snapshots/"+filepath.Base(snap)+"/restore", map[string]string{"confirm": "RESTORE"}); code != http.StatusForbidden {
		t.Fatalf("member restore: %d", code)
	}
	if _, err := os.Stat(snap); err != nil {
		t.Fatalf("a member removed a snapshot: %v", err)
	}
}

func TestSessionCookieIsSecureOverHTTPS(t *testing.T) {
	c, _, _ := newTestServer(t)
	c.must("POST", "/api/instance/bootstrap", map[string]string{
		"username": "root", "password": "correct horse battery"})
	for proto, want := range map[string]bool{"": false, "https": true} {
		req, _ := http.NewRequest("POST", c.base+"/api/auth/signin",
			strings.NewReader(`{"username":"root","password":"correct horse battery"}`))
		if proto != "" {
			req.Header.Set("X-Forwarded-Proto", proto)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		cookies := res.Cookies()
		if len(cookies) != 1 || cookies[0].Secure != want {
			t.Fatalf("X-Forwarded-Proto %q: cookies %v, want secure %v", proto, cookies, want)
		}
	}
}

func TestRestoreAtNeedsAReplica(t *testing.T) {
	c, _ := signedInAdmin(t)
	code, out := c.do("POST", "/api/restore", map[string]string{"at": "2026-10-03T12:00:00Z"})
	if code != http.StatusBadRequest || !strings.Contains(fmt.Sprint(out), "replica") {
		t.Fatalf("restore to a moment with no replica: %d %v", code, out)
	}
}

func TestSnapshotCheckDetectsSameSizeDamage(t *testing.T) {
	c, api := signedInAdmin(t)
	api.Snapshots.Dir = t.TempDir()
	data := "\x89PNG\r\n\x1a\n"
	image, err := api.svc.UploadImage(t.Context(), core.Actor{UserID: 1}, strings.NewReader(data), 1024)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := backup.Take(t.Context(), api.svc.DB, api.Snapshots.Dir)
	if err != nil {
		t.Fatal(err)
	}
	request := map[string]string{"path": snap.Path}
	if out := c.must("POST", "/api/restore", request); out["missing"] != nil {
		t.Fatal(out)
	}
	dir := snap.Path + ".media"
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("snapshot files: %v %v", files, err)
	}
	if err := os.WriteFile(filepath.Join(dir, files[0].Name()), make([]byte, len(data)), 0600); err != nil {
		t.Fatal(err)
	}
	out := c.must("POST", "/api/restore", request)
	missing, _ := out["missing"].([]any)
	if len(missing) != 1 || id(missing[0]) != image || !strings.Contains(out["command"].(string), "-allow-missing-media") {
		t.Fatalf("check missed damaged media: %v", out)
	}
}

func TestApplySnapshotRequiresConfirmationAndListedName(t *testing.T) {
	c, api := signedInAdmin(t)
	api.Snapshots.Dir = t.TempDir()
	snap, err := backup.Take(t.Context(), api.svc.DB, api.Snapshots.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var called int
	api.Snapshots.Restore = func(_ context.Context, a core.Actor, path string, missing []int64, job string) error {
		called++
		if a.Username != "root" || path != snap.Path || len(missing) != 1 || missing[0] != 3 || job == "" {
			t.Errorf("restore arguments %s %v %q", path, missing, job)
		}
		return nil
	}
	url := "/api/snapshots/" + filepath.Base(snap.Path) + "/restore"
	if code, _ := c.do("POST", url, map[string]string{}); code != http.StatusBadRequest {
		t.Fatalf("unconfirmed restore: %d", code)
	}
	body := map[string]any{"confirm": "RESTORE", "missing": []int64{3}}
	if code, _ := c.do("POST", "/api/snapshots/other.db/restore", body); code != http.StatusNotFound {
		t.Fatalf("unlisted restore: %d", code)
	}
	c.must("POST", url, body)
	if called != 1 {
		t.Fatalf("restore called %d times", called)
	}
}
