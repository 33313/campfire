package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/33313/campfire/internal/updates"
)

func TestCheckingForUpdatesOnRequest(t *testing.T) {
	c, _, s := newTestServer(t)
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v9.0.0","html_url":"https://example.com/v9.0.0"}`))
	}))
	t.Cleanup(gh.Close)
	s.Updates = updates.New("v1.0.0")
	s.Updates.URL = gh.URL

	c.must("POST", "/api/instance/bootstrap", map[string]string{"username": "root", "password": "correct horse battery"})
	c.must("POST", "/api/auth/signin", map[string]string{"username": "root", "password": "correct horse battery"})

	before := c.must("GET", "/api/instance/updates", nil)
	if before["latest"] != nil || before["check"] != false {
		t.Fatalf("before a check: %v", before)
	}
	frames := c.listen()
	after := c.must("POST", "/api/instance/updates/check", nil)
	latest, _ := after["latest"].(map[string]any)
	if latest["version"] != "v9.0.0" || after["newer"] != true || after["check"] != false {
		t.Fatalf("after a check with the periodic check off: %v", after)
	}
	if n := next(t, frames); n.Kind != "instance.status" || n.Field != "updates" {
		t.Fatalf("a check pushed %+v", n)
	}

	c.must("POST", "/api/users", map[string]any{"username": "marta", "password": "correct horse battery"})
	c.must("POST", "/api/auth/signin", map[string]string{"username": "marta", "password": "correct horse battery"})
	if code, _ := c.do("POST", "/api/instance/updates/check", nil); code != http.StatusForbidden {
		t.Fatalf("a member checking for updates got %d", code)
	}
}
