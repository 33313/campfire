package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"bufio"
	"github.com/33313/campfire/internal/auth"
	"github.com/33313/campfire/internal/backup"
	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/forge"
	"github.com/33313/campfire/internal/stream"
	"github.com/33313/campfire/internal/updates"
	"strings"
)

type fields = map[string]any

func TestOperationFields(t *testing.T) {
	w := newWatcher(t)
	c, _, s := testServer(t, w.wrap)
	const password = "correct horse battery"
	c.http.Timeout = 15 * time.Second
	credentials := fields{"username": "root", "password": password}
	c.must("POST", "/api/instance/bootstrap", credentials)
	c.must("POST", "/api/auth/signin", credentials)
	get := func(path string) fields { t.Helper(); return c.must("GET", "/api/"+path, nil) }
	post := func(path string, body fields) fields { t.Helper(); return c.must("POST", "/api/"+path, body) }
	patch := func(path string, body fields) fields { t.Helper(); return c.must("PATCH", "/api/"+path, body) }
	put := func(path string, body fields) { t.Helper(); c.must("PUT", "/api/"+path, body) }
	remove := func(path string) { t.Helper(); c.must("DELETE", "/api/"+path, nil) }
	path := func(prefix string, v fields) string { return fmt.Sprintf("%s/%d", prefix, id(v["id"])) }

	if status, _ := c.do("GET", "/api/items/12345", nil); status != 404 {
		t.Fatal(status)
	}
	res, err := c.http.Get(c.base + "/api/stream")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		res.Body.Close()
		t.Fatalf("stream: %s %s", res.Status, res.Header.Get("Content-Type"))
	}
	lines := bufio.NewScanner(res.Body)
	for lines.Scan() {
		if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
			op := w.operations["GET /api/stream"]
			w.mu.Lock()
			w.called[op.ID] = true
			w.mu.Unlock()
			w.compare("stream event", op.Responses["200"].Content["text/event-stream"].Event, stream.Notification{}, []byte(data), false)
			break
		}
	}
	res.Body.Close()
	for _, url := range []string{"teams", "forges", "items", "agent-tokens", "labels", "items/suggestions", "buckets?scope=instance", "buckets/states?scope=instance"} {
		get(url)
	}
	get("instance")
	get("instance?restore=last")
	get("instance/status")
	get("auth/session")
	get("themes")
	put("themes/personal", fields{"selected": "", "themes": []any{}})
	put("instance/appearance", fields{"title": "Test"})
	icons := post("icon-sets", fields{"name": "Custom", "prefix": "custom", "files": []fields{{"name": "test.svg", "svg": `<svg viewBox="0 0 24 24"><path d="M1 1L12 12"/></svg>`}}})
	iconPath := path("icon-sets", icons["set"].(fields))
	patch(iconPath, fields{"hidden": true})
	remove(iconPath)
	s.Data.Move = func(context.Context, core.Actor, string) error { return nil }
	get("instance/data")
	post("instance/data", fields{"directory": t.TempDir()})
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"tag_name":"v9.0.0","html_url":"https://example.com/v9"}`)
	}))
	defer gh.Close()
	s.Updates = updates.New("v1.0.0")
	s.Updates.URL = gh.URL
	s.InstallUpdate = func(context.Context, core.Actor) error { return nil }
	get("instance/updates")
	put("instance/updates", fields{"automatic": false})
	post("instance/updates/check", nil)
	post("instance/updates", nil)

	setup := post("auth/totp/setup", nil)
	code, err := auth.TOTPCode(setup["secret"].(string), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	post("auth/totp/enable", fields{"secret": setup["secret"], "code": code})
	get("auth/totp/recovery-codes")
	post("auth/totp/recovery-codes", fields{"password": password})
	post("auth/totp/disable", fields{"password": password})
	post("invitations", nil)
	token := post("agent-tokens", fields{"name": "test"})
	get("agent-tokens")
	remove(path("agent-tokens", token["meta"].(fields)))
	patch("profile", fields{"bio": "Test"})
	get("users/root/profile")
	user := post("users", fields{"username": "marta", "password": password})
	get("users")
	u := path("users", user)
	patch(u, fields{"isAdmin": true})

	team := post("teams", fields{"name": "Solstice", "shortCode": "SOL"})
	other := post("teams", fields{"name": "Moon", "shortCode": "MON"})
	base := path("teams", team)
	get("teams")
	get(base)
	patch(base, fields{"name": "Sun"})
	member := path(base+"/members", user)
	put(member, fields{"role": "member"})
	get(base + "/members")
	remove(member)
	state := post(base+"/states", fields{"name": "Testing"})
	st := path("states", state)
	patch(st, fields{"name": "Review", "position": 2})
	remove(st)
	accepted := get(base + "/states")["list"].([]any)[1].(fields)["id"]
	get(base + "/views")
	view := fields{"name": "Mine", "teamId": team["id"], "query": "priority = 1"}
	v := path("views", post("views", view))
	get(base + "/views")
	patch(v, view)
	remove(v)

	ticket := post("items", fields{"teamId": team["id"], "kind": "ticket", "title": "One"})
	item := path("items", ticket)
	bucket := post("items", fields{"teamId": team["id"], "kind": "bucket", "title": "Bucket", "media": fields{}})
	b := path("items", bucket["result"].(fields))
	get(item)
	get(item + "/impact")
	get("lookup/SOL-1")
	get("items")
	get("items/suggestions?q=One")
	get(base + "/board")
	get(fmt.Sprintf("%s/board/%d", base, id(accepted)))
	get(base + "/backlog")
	get("buckets?scope=instance")
	get("buckets/states?scope=instance")
	get(b + "/contents")
	post(b+"/reassign", fields{"teamId": other["id"]})
	patch(item, fields{"title": "Two"})
	patch(item, fields{"title": "Three", "media": fields{}})
	post("items/bulk", fields{"itemIds": []any{ticket["id"]}, "field": "priority", "value": 2})
	post(item+"/labels", fields{"name": "urgent"})
	get("labels")
	remove(item + "/labels/urgent")
	clone := post(item+"/clone", nil)
	post(item+"/relations", fields{"kind": "relates_to", "toId": clone["id"]})
	rel := get(item)["relations"].([]any)[0].(fields)
	remove(path("relations", rel))
	post(item+"/rank", fields{"stateId": ticket["stateId"], "afterId": clone["id"]})
	post(item+"/move", fields{"stateId": accepted})
	post(item+"/split", fields{"titles": []string{"Part"}})
	post(item+"/pull-requests", fields{"url": "https://example.org/repo/pulls/4"})
	pr := get(item)["pullRequests"].([]any)[0].(fields)
	remove(path(item+"/pull-requests", pr))
	comment := post(item+"/comments", fields{"body": "First"})
	post(item+"/comments", fields{"body": "Second", "media": fields{}})
	get(item + "/comments")
	cp := path("comments", comment)
	patch(cp, fields{"body": "Edited"})
	patch(cp, fields{"body": "Updated", "media": fields{}})
	remove(cp + "?media=true")
	get(item + "/history")
	get("log")

	binary := func(method, url, kind string, data []byte) []byte {
		t.Helper()
		req, err := http.NewRequest(method, c.base+url, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", kind)
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode >= 300 {
			t.Fatalf("%s %s: %d %s %v", method, url, res.StatusCode, raw, err)
		}
		return raw
	}
	s.MaxImage = 1024
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")
	binary("PUT", "/api/instance/icon", "image/png", png)
	binary("GET", "/api/instance/icon", "", nil)
	remove("instance/icon")
	var image fields
	if err := json.Unmarshal(binary("POST", "/api/images", "image/png", png), &image); err != nil {
		t.Fatal(err)
	}
	binary("GET", image["url"].(string), "", nil)
	upload := post(item+"/media", fields{"name": "img.png", "key": "/pending/1"})
	binary("PUT", "/api/"+path("uploads", upload), "image/png", png)
	binary("GET", upload["url"].(string), "", nil)
	get(item + "/media")
	get("unassigned-media")
	get("upload-errors")
	remove("upload-errors/1")
	post("media/delete", fields{"ids": []any{upload["id"]}, "force": true})
	remove(item)
	post(base+"/archive", fields{"archived": true})

	fj := fakeForgejo(t)
	s.Forges.HTTP = fj.Client()
	delivery := w.operations["POST /api/forges/{id}/webhook"].Request.json()
	w.compare("forgeWebhook request", delivery, forge.PullDelivery{}, nil, true)
	w.compare("forgeWebhook request", delivery, forge.MergeDelivery{}, []byte(`{"object_kind":"merge_request","project":{"id":1},"object_attributes":{"iid":1}}`), true)
	addedForge := post("forges", fields{"kind": "forgejo", "mode": "webhook", "url": fj.URL, "token": "tok"})
	f := path("forges", addedForge)
	get("forges")
	patch(f, fields{"token": "tok2"})
	post(f+"/sync", nil)
	secret := post(f+"/secret", nil)["webhookSecret"].(string)
	if status := c.deliver("/api/"+f+"/webhook", secret, `{"action":"opened","repository":{"full_name":"acme/web"},"pull_request":{"id":500,"number":1,"title":"SOL-2","state":"open","html_url":"https://forge.test/acme/web/pulls/1","updated_at":"2026-10-06T00:00:00Z","user":{"login":"marta"}}}`); status >= 300 {
		t.Fatal(status)
	}
	remove(f)

	s.Snapshots.Dir = t.TempDir()
	s.Snapshots.Take = func(ctx context.Context) (backup.Snapshot, error) { return backup.Take(ctx, s.svc.DB, s.Snapshots.Dir) }
	s.Snapshots.Restore = func(context.Context, core.Actor, string, []int64, string) error { return nil }
	snap := post("snapshots", nil)
	get("snapshots")
	file := snap["path"].(string)
	snapshot := "snapshots/" + filepath.Base(file)
	post("restore", fields{"path": file})
	post(snapshot+"/restore", fields{"confirm": "RESTORE"})
	raw := binary("GET", "/api/"+snapshot+"/export", "", nil)
	get(fmt.Sprintf("snapshots/import?size=%d", len(raw)))
	binary("POST", "/api/snapshots/import", "application/octet-stream", raw)
	remove(snapshot)
	link := post(u+"/reset", nil)["token"]
	post("auth/link", fields{"token": link})
	post("auth/redeem", fields{"token": link, "password": "a second passphrase"})
	setup = post("auth/totp/setup", nil)
	code, err = auth.TOTPCode(setup["secret"].(string), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	post("auth/totp/enable", fields{"secret": setup["secret"], "code": code})
	post("auth/signin", fields{"username": "root", "password": password})
	remove(u + "/totp")
	post("auth/signin", fields{"username": "marta", "password": "a second passphrase"})
	post("auth/password", fields{"current": "a second passphrase", "next": password})
	post("auth/signout", nil)
	if missing := w.unseen(); len(missing) > 0 {
		t.Errorf("untested: %v", missing)
	}
}
