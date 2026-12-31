package api

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/33313/campfire/internal/core"
)

type logged struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func captureLog(t *testing.T) *logged {
	l := &logged{}
	before := log.Writer()
	log.SetOutput(l)
	t.Cleanup(func() { log.SetOutput(before) })
	return l
}

func (l *logged) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logged) take() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	defer l.buf.Reset()
	return l.buf.String()
}

func (l *logged) wantOne(t *testing.T, parts ...string) string {
	t.Helper()
	out := l.take()
	if strings.Count(out, ", reference ") != 1 || strings.Contains(out, "http: ") {
		t.Fatalf("want one logged error, got %q", out)
	}
	for _, part := range parts {
		if !strings.Contains(out, part) {
			t.Fatalf("the log misses %q: %q", part, out)
		}
	}
	return out
}

func messageOf(body map[string]any) string {
	e, _ := body["error"].(map[string]any)
	return fmt.Sprint(e["message"])
}

func TestServerErrorsAreLoggedOnce(t *testing.T) {
	c, s := signedInAdmin(t)
	out := captureLog(t)
	if _, err := s.svc.DB.W.Exec(`DROP TABLE item_labels; DROP TABLE labels`); err != nil {
		t.Fatal(err)
	}
	code, body := c.do("GET", "/api/labels?token=hidden", nil)
	ref := regexp.MustCompile(`E-\d+`).FindString(messageOf(body))
	if code != http.StatusInternalServerError || ref == "" {
		t.Fatalf("a broken database answered %d %v", code, body)
	}
	if line := out.wantOne(t, "GET /api/labels, user 1, reference "+ref, "no such table"); strings.Contains(line, "hidden") {
		t.Fatalf("the query string was logged: %s", line)
	}

	if _, err := s.svc.DB.W.Exec(`ALTER TABLE events RENAME TO gone`); err != nil {
		t.Fatal(err)
	}
	res, err := c.http.Get(c.base + "/api/stream?cursor=1")
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	out.wantOne(t, "GET /api/stream, user 1", "no such table")

	if _, err := s.svc.DB.W.Exec(`ALTER TABLE sessions RENAME TO gone_too`); err != nil {
		t.Fatal(err)
	}
	if code, _ := c.do("GET", "/api/stream", nil); code != http.StatusInternalServerError {
		t.Fatalf("a stream whose session could not be read answered %d", code)
	}
	out.wantOne(t, "GET /api/stream", "no such table")
}

func TestPanicsAreLoggedOnce(t *testing.T) {
	c, s := signedInAdmin(t)
	out := captureLog(t)
	s.handle("GET /api/test/early", func(http.ResponseWriter, *http.Request, core.Actor) (any, error) { panic("early") })
	s.handle("GET /api/test/late", func(http.ResponseWriter, *http.Request, core.Actor) (any, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte("partial"))
			w.(http.Flusher).Flush()
			panic("late")
		}), nil
	})
	if code, body := c.do("GET", "/api/test/early", nil); code != http.StatusInternalServerError || !strings.Contains(messageOf(body), "E-") {
		t.Fatalf("a panic answered %d %v", code, body)
	}
	out.wantOne(t, "GET /api/test/early, user 1", "panic: early", "faults_test.go")
	if res, err := c.http.Get(c.base + "/api/test/late"); err == nil {
		_, err = io.ReadAll(res.Body)
		res.Body.Close()
		if err == nil {
			t.Fatal("a reply cut short by a panic looked complete")
		}
	}
	out.wantOne(t, "GET /api/test/late, user 1", "panic: late")
}

func TestAnAbandonedRequestIsNotLogged(t *testing.T) {
	c, s := signedInAdmin(t)
	out := captureLog(t)
	started, finished := make(chan struct{}), make(chan error, 1)
	s.handle("GET /api/test/slow", func(_ http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
		close(started)
		<-r.Context().Done()
		_, err := s.svc.ListLabels(r.Context(), a)
		core.Report(r.Context(), "slow", a, err)
		finished <- err
		return nil, err
	})
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", c.base+"/api/test/slow", nil)
	go func() { <-started; cancel() }()
	if _, err := c.http.Do(req); err == nil {
		t.Fatal("the request was not abandoned")
	}
	if err := <-finished; err == nil {
		t.Fatal("the query ran to the end")
	}
	if got := out.take(); got != "" {
		t.Fatalf("logged %q", got)
	}
}

func TestRefusalsAreClearAndNotLogged(t *testing.T) {
	c, _ := signedInAdmin(t)
	out := captureLog(t)
	c.must("POST", "/api/teams", map[string]string{"name": "Solstice", "shortCode": "SOL"})
	long := strings.Repeat("x", 6<<20)
	for _, try := range []struct {
		path    string
		body    map[string]string
		status  int
		message string
	}{
		{"/api/teams", map[string]string{"name": "Other", "shortCode": "sol"},
			http.StatusConflict, "another team already uses that short code"},
		{"/api/users", map[string]string{"username": "Root", "password": "correct horse battery"},
			http.StatusConflict, "that username is already taken"},
		{"/api/teams", map[string]string{"name": long},
			http.StatusRequestEntityTooLarge, "the request is over the 1MB limit"},
		{"/api/forges/1/webhook", map[string]string{"title": long},
			http.StatusRequestEntityTooLarge, "the request is over the 5MB limit"},
	} {
		if code, body := c.do("POST", try.path, try.body); code != try.status || messageOf(body) != try.message {
			t.Errorf("%s: %d %v", try.path, code, body)
		}
	}
	if got := out.take(); got != "" {
		t.Fatalf("logged %q", got)
	}
}
