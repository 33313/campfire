package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

func TestThePageCarriesTheTab(t *testing.T) {
	c := handler(fstest.MapFS{
		"index.html": {Data: []byte(`<!doctype html><title>{{.Title}}</title><link rel="icon" href="{{.Icon}}">`)},
	})
	page := func() (string, string) {
		w := httptest.NewRecorder()
		c.ServeHTTP(w, httptest.NewRequest("GET", "/SOL-42", nil))
		return w.Body.String(), w.Header().Get("ETag")
	}

	body, before := page()
	if !strings.Contains(body, "<title>Campfire</title>") || !strings.Contains(body, `href="/mark.svg"`) {
		t.Fatalf("an instance without its own tab served %s", body)
	}
	c.SetTab(Tab{Title: "Worldchan </title><script>", Icon: "/api/instance/icon?v=7"})
	body, after := page()
	if !strings.Contains(body, "<title>Worldchan &lt;/title&gt;&lt;script&gt;</title>") ||
		!strings.Contains(body, `href="/api/instance/icon?v=7"`) {
		t.Fatalf("the instance's tab, escaped, was not served: %s", body)
	}
	if after == before {
		t.Fatal("the page changed under the same ETag")
	}
}

func TestThePageCarriesItsReadersColors(t *testing.T) {
	index, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	c := handler(fstest.MapFS{"index.html": {Data: index}})
	c.Colors = func(r *http.Request) map[string]string {
		if r.Header.Get("Cookie") == "" {
			return map[string]string{"accent-hover": "#112233", "page": `red"><script>;}`}
		}
		return map[string]string{"page": "#445566"}
	}
	get := func(cookie, tag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Cookie", cookie)
		r.Header.Set("If-None-Match", tag)
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		return w
	}

	out := get("", "")
	if body := out.Body.String(); !strings.Contains(body, "--accent-hover:#112233;") || strings.Contains(body, "red") {
		t.Fatalf("signed out: %s", body)
	}
	if h := out.Header(); h.Get("Cache-Control") != "private, no-cache" || h.Get("Vary") != "Accept-Encoding, Cookie" {
		t.Fatalf("one reader's page can reach another: %v", h)
	}
	in := get("session", out.Header().Get("ETag"))
	if !strings.Contains(in.Body.String(), "--page:#445566;") {
		t.Fatalf("signed in, holding the signed-out page: %d %s", in.Code, in.Body)
	}
	if again := get("session", in.Header().Get("ETag")); again.Code != http.StatusNotModified {
		t.Fatalf("an unchanged page was %d, not 304", again.Code)
	}
}

func TestHashedFilesAreKeptAndThePageIsChecked(t *testing.T) {
	h := handler(fstest.MapFS{
		"index.html":          {Data: []byte("<!doctype html><script src=/assets/index-B.js></script>")},
		"assets/index-B.js":   {Data: []byte("console.log('campfire')")},
		"mark.svg":            {Data: []byte("<svg/>")},
		"assets/Admin-B.js":   {Data: []byte("export default 1")},
		"assets/plex-B.woff2": {Data: []byte("font")},
	})
	const kept = "public, max-age=31536000, immutable"
	for path, want := range map[string]struct {
		code  int
		cache string
	}{
		"/assets/index-B.js":   {http.StatusOK, kept},
		"/assets/plex-B.woff2": {http.StatusOK, kept},
		"/assets/Admin-A.js":   {http.StatusNotFound, "no-cache"},
		"/mark.svg":            {http.StatusOK, "no-cache"},
		"/":                    {http.StatusOK, "private, no-cache"},
		"/SOL-42":              {http.StatusOK, "private, no-cache"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if cache := w.Header().Get("Cache-Control"); w.Code != want.code || cache != want.cache {
			t.Errorf("%s: %d %q, want %d %q", path, w.Code, cache, want.code, want.cache)
		}
	}
}

func TestTheClientIsCompressedAndRevalidated(t *testing.T) {
	h := handler(fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html><script src=/app.js></script>")},
		"app.js":     {Data: []byte(strings.Repeat("console.log('campfire');\n", 400))},
	})
	get := func(path string, header ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		for i := 0; i < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	js := get("/app.js", "Accept-Encoding", "gzip")
	if js.Header().Get("Content-Encoding") != "gzip" || js.Body.Len() >= 400*25/2 {
		t.Fatalf("app.js went out as %d bytes, encoded %q", js.Body.Len(), js.Header().Get("Content-Encoding"))
	}
	if again := get("/app.js", "Accept-Encoding", "gzip", "If-None-Match", js.Header().Get("ETag")); again.Code != http.StatusNotModified {
		t.Fatalf("a second load of an unchanged file was %d, not 304", again.Code)
	}
	if plain := get("/app.js"); plain.Header().Get("Content-Encoding") != "" || plain.Body.Len() != 400*25 {
		t.Fatal("a client that takes no gzip got something other than the file")
	}
	if shell := get("/SOL-42"); !strings.Contains(shell.Body.String(), "doctype") {
		t.Fatal("a client route did not get the shell")
	}
	if api := get("/api/nothing"); api.Code != http.StatusNotFound {
		t.Fatalf("an unknown API path was %d, not 404", api.Code)
	}

	if raw := get("/index.html"); strings.Contains(raw.Body.String(), "{{") {
		t.Fatal("the page was served as the template it is built from")
	}

	unbuilt := httptest.NewRecorder()
	handler(fstest.MapFS{".gitkeep": {}}).ServeHTTP(unbuilt, httptest.NewRequest("GET", "/", nil))
	if unbuilt.Code != http.StatusInternalServerError {
		t.Fatalf("an unbuilt client answered %d", unbuilt.Code)
	}
}
