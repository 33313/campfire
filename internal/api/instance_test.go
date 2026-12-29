package api

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/33313/campfire/internal/backup"
	"github.com/33313/campfire/internal/store"
	"github.com/33313/campfire/internal/stream"
)

func (c *client) listen() <-chan stream.Notification {
	c.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	c.t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", c.base+"/api/stream", nil)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { res.Body.Close() })
	frames := make(chan stream.Notification, 16)
	go func() {
		lines := bufio.NewScanner(res.Body)
		for lines.Scan() {
			var n stream.Notification
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok && json.Unmarshal([]byte(data), &n) == nil {
				frames <- n
			}
		}
	}()
	if n := next(c.t, frames); n.Kind != "hello" {
		c.t.Fatalf("first frame is %+v", n)
	}
	return frames
}

func next(t *testing.T, frames <-chan stream.Notification) stream.Notification {
	t.Helper()
	select {
	case n := <-frames:
		return n
	case <-time.After(3 * time.Second):
		t.Fatal("nothing was pushed")
		return stream.Notification{}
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
