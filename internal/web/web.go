package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed all:app
var files embed.FS

func Handler() *Client {
	sub, err := fs.Sub(files, "app")
	if err != nil {
		panic(err)
	}
	return handler(sub)
}

type Tab struct{ Title, Icon string }

type Client struct {
	assets map[string]*asset
	page   *template.Template
	shell  atomic.Pointer[asset]
}

type asset struct {
	name       string
	plain, gz  []byte
	tag, gzTag string
}

func newAsset(name string, body []byte) *asset {
	a := &asset{name: name, plain: body, tag: fingerprint(body)}
	if gz := compress(body); len(gz) < len(body)*9/10 {
		a.gz, a.gzTag = gz, fingerprint(gz)
	}
	return a
}

func handler(sub fs.FS) *Client {
	c := &Client{assets: map[string]*asset{}}
	fs.WalkDir(sub, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := fs.ReadFile(sub, path)
		if err != nil {
			return err
		}
		if path == "index.html" {
			c.page = template.Must(template.New(path).Parse(string(body)))
			return nil
		}
		c.assets[path] = newAsset(path, body)
		return nil
	})
	c.SetTab(Tab{})
	return c
}

func (c *Client) SetTab(t Tab) {
	if c.page == nil {
		return
	}
	if t.Title == "" {
		t.Title = "Campfire"
	}
	if t.Icon == "" {
		t.Icon = "/mark.svg"
	}
	var b bytes.Buffer
	if err := c.page.Execute(&b, t); err != nil {
		panic(err)
	}
	c.shell.Store(newAsset("index.html", b.Bytes()))
}

func (c *Client) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a := c.assets[strings.TrimPrefix(r.URL.Path, "/")]
	if a == nil {
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/mcp" {
			http.NotFound(w, r)
			return
		}
		a = c.shell.Load()
	}
	if a == nil {
		http.Error(w, "the web client has not been built: run ./build.sh",
			http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "no-cache")
	h.Set("Vary", "Accept-Encoding")
	body, tag := a.plain, a.tag
	if a.gz != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		body, tag = a.gz, a.gzTag
		h.Set("Content-Encoding", "gzip")
	}
	h.Set("ETag", tag)
	http.ServeContent(w, r, a.name, time.Time{}, bytes.NewReader(body))
}

func fingerprint(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + base64.RawURLEncoding.EncodeToString(sum[:15]) + `"`
}

func compress(b []byte) []byte {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	zw.Write(b)
	zw.Close()
	return buf.Bytes()
}
