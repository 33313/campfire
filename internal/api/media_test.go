package api

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/33313/campfire/internal/store"
)

func TestUploadOutOfSpaceAndRetry(t *testing.T) {
	c, svc, server := newTestServer(t)
	server.MaxImage = 2 << 20
	credentials := map[string]string{"username": "root", "password": "correct horse battery"}
	c.must("POST", "/api/instance/bootstrap", credentials)
	c.must("POST", "/api/auth/signin", credentials)
	team := c.must("POST", "/api/teams", map[string]string{"name": "Solstice", "shortCode": "SOL"})
	saved := c.must("POST", "/api/items", map[string]any{
		"kind": "ticket", "teamId": team["id"], "title": "Recovery",
		"description": "Preserve ![test](/pending/1)",
		"media":       map[string]any{"uploads": []map[string]string{{"key": "/pending/1", "name": "test.png"}}},
	})
	item := saved["result"].(map[string]any)
	upload := saved["media"].(map[string]any)["uploads"].([]any)[0].(map[string]any)
	path := fmt.Sprintf("/api/uploads/%d", id(upload["id"]))
	data := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, store.MediaChunkSize*2)...)
	send := func(status int) string {
		t.Helper()
		req, err := http.NewRequest("PUT", c.base+path, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status {
			t.Fatalf("upload: %d %s %v", res.StatusCode, body, err)
		}
		return string(body)
	}
	if _, err := svc.DB.W.Exec(`PRAGMA max_page_count=1`); err != nil {
		t.Fatal(err)
	}
	failure := send(http.StatusInternalServerError)
	issues := c.must("GET", "/api/upload-errors", nil)["list"].([]any)
	if len(issues) != 1 || !strings.Contains(fmt.Sprint(issues), "disk space") ||
		!strings.Contains(failure, fmt.Sprintf("U-%d", id(issues[0].(map[string]any)["id"]))) {
		t.Fatal(failure, issues)
	}
	if code, _ := c.do("GET", upload["url"].(string), nil); code != http.StatusNotFound {
		t.Fatalf("failed upload served: %d", code)
	}
	if got := c.must("GET", fmt.Sprintf("/api/items/%d", id(item["id"])), nil); got["description"] != "Preserve ![test](/SOL-1/media/test.png)" {
		t.Fatal(got)
	}
	if _, err := svc.DB.W.Exec(`PRAGMA max_page_count=100000`); err != nil {
		t.Fatal(err)
	}
	send(http.StatusNoContent)
	req, _ := http.NewRequest("GET", c.base+upload["url"].(string), nil)
	req.Header.Set("Range", "bytes=262140-262150")
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusPartialContent || !bytes.Equal(got, data[262140:262151]) {
		t.Fatalf("range after retry: %d %v %v", res.StatusCode, got, err)
	}
}
