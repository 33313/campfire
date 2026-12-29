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

func TestReplaceIncompleteVideoAtReservedURL(t *testing.T) {
	c, svc, server := newTestServer(t)
	server.MaxVideo = 1 << 20
	credentials := map[string]string{"username": "root", "password": "correct horse battery"}
	c.must("POST", "/api/instance/bootstrap", credentials)
	c.must("POST", "/api/auth/signin", credentials)
	team := c.must("POST", "/api/teams", map[string]string{"name": "Solstice", "shortCode": "SOL"})
	saved := c.must("POST", "/api/items", map[string]any{
		"kind": "ticket", "teamId": team["id"], "title": "Replacement",
		"description": "![video](/pending/1)",
		"media":       map[string]any{"uploads": []map[string]string{{"key": "/pending/1", "name": "clip.webm"}}},
	})
	item := saved["result"].(map[string]any)
	upload := saved["media"].(map[string]any)["uploads"].([]any)[0].(map[string]any)
	path := fmt.Sprintf("/api/uploads/%d", id(upload["id"]))
	mp4 := "\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isommp42"
	send := func(query, data string, status int) {
		t.Helper()
		req, err := http.NewRequest("PUT", c.base+path+query, strings.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			body, _ := io.ReadAll(res.Body)
			t.Fatalf("upload: %d %s", res.StatusCode, body)
		}
	}
	send("", mp4, http.StatusBadRequest)
	send("?replace=true", "\x89PNG\r\n\x1a\n", http.StatusBadRequest)
	send("?replace=true", mp4, http.StatusNoContent)
	res, err := c.http.Get(c.base + upload["url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "video/mp4" || string(data) != mp4 {
		t.Fatalf("replacement served: %d %q %v", res.StatusCode, data, err)
	}
	got := c.must("GET", fmt.Sprintf("/api/items/%d", id(item["id"])), nil)
	if got["description"] != "![video](/SOL-1/media/clip.webm)" {
		t.Fatal(got)
	}
	if _, err := svc.DB.W.Exec("UPDATE media SET status='missing' WHERE id=?", id(upload["id"])); err != nil {
		t.Fatal(err)
	}
	send("?replace=true", mp4+"different bytes", http.StatusBadRequest)
	send("?replace=true", mp4, http.StatusNoContent)
}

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
	out := captureLog(t)
	failure := send(http.StatusInternalServerError)
	issues := c.must("GET", "/api/upload-errors", nil)["list"].([]any)
	if len(issues) != 1 || !strings.Contains(fmt.Sprint(issues), "disk space") {
		t.Fatal(failure, issues)
	}
	ref := fmt.Sprintf("U-%d", id(issues[0].(map[string]any)["id"]))
	if !strings.Contains(failure, ref) {
		t.Fatal(failure, issues)
	}
	out.wantOne(t, "PUT /api/uploads/{id}, user 1, reference "+ref, "full")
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
