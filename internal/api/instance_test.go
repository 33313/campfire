package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/33313/campfire/internal/auth"
	"github.com/33313/campfire/internal/backup"
	"github.com/33313/campfire/internal/store"
	"github.com/33313/campfire/internal/stream"
)

func (c *client) listen() <-chan stream.Notification {
	c.t.Helper()
	frames := c.listenFrom(0)
	if n := next(c.t, frames); n.Kind != "hello" {
		c.t.Fatalf("first frame is %+v", n)
	}
	return frames
}

func (c *client) listenFrom(cursor int64) <-chan stream.Notification {
	c.t.Helper()
	ctx, cancel := context.WithCancel(c.t.Context())
	c.t.Cleanup(cancel)
	path := c.base + "/api/stream"
	if cursor != 0 {
		path += fmt.Sprintf("?cursor=%d", cursor)
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", path, nil)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { res.Body.Close() })
	if res.Header.Get("Content-Type") != "text/event-stream" || res.Header.Get("X-Accel-Buffering") != "no" {
		c.t.Fatalf("unexpected stream headers: %v", res.Header)
	}
	frames := make(chan stream.Notification, 16)
	go func() {
		defer close(frames)
		lines := bufio.NewScanner(res.Body)
		for lines.Scan() {
			var n stream.Notification
			data, ok := strings.CutPrefix(lines.Text(), "data: ")
			if !ok {
				continue
			}
			if err := json.Unmarshal([]byte(data), &n); err != nil {
				return
			}
			select {
			case frames <- n:
			case <-ctx.Done():
				return
			}
		}
	}()
	return frames
}

func next(t *testing.T, frames <-chan stream.Notification) stream.Notification {
	t.Helper()
	select {
	case n, ok := <-frames:
		if !ok {
			t.Fatal("stream ended before the next notification")
		}
		return n
	case <-time.After(3 * time.Second):
		t.Fatal("nothing was pushed")
		return stream.Notification{}
	}
}

func TestItemNotificationsNameTheFieldAndTheBucket(t *testing.T) {
	c, _ := signedInAdmin(t)
	team := id(c.must("POST", "/api/teams", map[string]string{"name": "Solstice", "shortCode": "SOL"})["id"])
	frames := c.listen()
	bucket := c.must("POST", "/api/items", map[string]any{"kind": "bucket", "teamId": team, "title": "Release"})
	ticket := c.must("POST", "/api/items", map[string]any{"kind": "ticket", "teamId": team, "title": "Lamp",
		"bucketId": id(bucket["id"])})
	c.must("PATCH", fmt.Sprintf("/api/items/%d", id(ticket["id"])), map[string]any{
		"bucketId": 0, "version": ticket["version"]})

	want := []stream.Notification{
		{Kind: store.EvItemCreated, Identifier: "SOL-1", Bucket: "SOL-1", TeamID: team},
		{Kind: store.EvItemCreated, Identifier: "SOL-2", Bucket: "SOL-1", TeamID: team},
		{Kind: store.EvItemUpdated, Field: "bucket", Identifier: "SOL-2", TeamID: team},
	}
	var first int64
	for i, w := range want {
		n := next(t, frames)
		if i == 0 {
			first = n.Seq
		}
		w.Seq = first + int64(i)
		if n != w {
			t.Fatalf("frame %d is %+v, want %+v", i, n, w)
		}
	}

	want[0].Seq = first
	if n := next(t, c.listenFrom(first-1)); n != want[0] {
		t.Fatalf("replayed %+v, want %+v", n, want[0])
	}
}

func TestInstanceNotificationsNameWhatChanged(t *testing.T) {
	c, api := signedInAdmin(t)
	api.Snapshots.Take = func(context.Context) (backup.Snapshot, error) { return backup.Snapshot{Path: "s.db"}, nil }
	c.must("POST", "/api/users", map[string]any{"username": "marta", "password": "correct horse battery"})
	admin := c.listen()

	c.must("POST", "/api/auth/signin", map[string]string{"username": "marta", "password": "correct horse battery"})
	member := c.listen()
	c.must("POST", "/api/auth/signin", map[string]string{"username": "root", "password": "correct horse battery"})

	c.must("POST", "/api/agent-tokens", map[string]string{"name": "laptop"})
	if n := next(t, admin); n.Kind != store.EvInstance || n.Field != "agent_token_issued" {
		t.Fatalf("issuing a token pushed %+v", n)
	}
	c.must("POST", "/api/snapshots", nil)
	if n := next(t, admin); n.Kind != "instance.status" || n.Field != "snapshots" || n.Seq != 0 {
		t.Fatalf("a snapshot pushed %+v", n)
	}
	c.must("POST", "/api/teams", map[string]string{"name": "Solstice", "shortCode": "SOL"})
	if n := next(t, member); n.Kind != store.EvTeamCreated || n.Field != "" {
		t.Fatalf("a member was pushed %+v", n)
	}
}

func TestTheStreamEndsWithItsSession(t *testing.T) {
	c, api := signedInAdmin(t)
	root := map[string]string{"username": "root", "password": "correct horse battery"}
	signIn := func() string {
		c.must("POST", "/api/auth/signin", root)
		return auth.HashToken(c.http.Jar.Cookies(mustURL(t, c.base))[0].Value)
	}
	team := c.must("POST", "/api/teams", map[string]string{"name": "Solstice", "shortCode": "SOL"})

	streams := map[string]<-chan stream.Notification{"signed out": c.listen()}
	c.must("POST", "/api/auth/signout", nil)
	expiring := signIn()
	streams["expired"] = c.listen()
	signIn()
	streams["revoked"] = c.listen()
	signIn()
	kept := c.listen()
	if _, err := api.svc.DB.W.Exec(`UPDATE sessions SET expires_at = 1 WHERE token_hash = ?`, expiring); err != nil {
		t.Fatal(err)
	}
	c.must("POST", "/api/auth/password", map[string]string{
		"current": root["password"], "next": "a whole new passphrase"})
	time.Sleep(1100 * time.Millisecond)
	c.must("POST", "/api/items", map[string]any{"kind": "ticket", "teamId": id(team["id"]), "title": "secret"})

	for n := next(t, kept); n.Kind != store.EvItemCreated; n = next(t, kept) {
	}
	for how, frames := range streams {
		timeout := time.After(3 * time.Second)
		for frames != nil {
			select {
			case n, ok := <-frames:
				if !ok {
					frames = nil
				} else if n.Kind == store.EvItemCreated {
					t.Fatalf("a %s session was still sent %+v", how, n)
				}
			case <-timeout:
				t.Fatalf("stream for %s session stayed open", how)
			}
		}
	}
}

func TestInstanceStatus(t *testing.T) {
	c, api := signedInAdmin(t)
	api.Snapshots.Dir = t.TempDir()
	api.Snapshots.Interval = "6h"
	c.must("POST", "/api/agent-tokens", map[string]string{"name": "laptop"})
	before := c.must("GET", "/api/instance/status", nil)
	if before["lastSnapshot"] != nil || id(before["accounts"]) != 1 || id(before["agentTokens"]) != 1 || id(before["teams"]) != 0 {
		t.Fatalf("status %v", before)
	}
	if err := os.WriteFile(filepath.Join(api.Snapshots.Dir, "campfire-20260101-000000.db"), []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if after := c.must("GET", "/api/instance/status", nil); after["lastSnapshot"] == nil || after["snapshotInterval"] != "6h" {
		t.Fatalf("status %v", after)
	}

	c.must("POST", "/api/users", map[string]any{"username": "marta", "password": "correct horse battery"})
	c.must("POST", "/api/auth/signin", map[string]string{"username": "marta", "password": "correct horse battery"})
	if code, _ := c.do("GET", "/api/instance/status", nil); code != http.StatusForbidden {
		t.Fatalf("a member reading the status got %d", code)
	}
}
