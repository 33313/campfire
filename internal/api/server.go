package api

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/33313/campfire/internal/auth"
	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/forge"
	"github.com/33313/campfire/internal/store"
	"github.com/33313/campfire/internal/stream"
	"github.com/33313/campfire/internal/updates"
)

const sessionCookie = "campfire_session"

type Server struct {
	svc               *core.Service
	bus               *stream.Bus
	mux               *http.ServeMux
	patterns          []string
	HiddenTabGrace    time.Duration
	Snapshots         Snapshots
	Data              Data
	MaxImage          int64
	MaxVideo          int64
	uploadErrors      uploadErrors
	Updates           *updates.Checker
	InstallUpdate     func(context.Context) error
	UpdateUnavailable string
	Forges            *forge.Client
}

func New(svc *core.Service, bus *stream.Bus) *Server {
	s := &Server{svc: svc, bus: bus, mux: http.NewServeMux(), Forges: forge.New()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) Patterns() []string { return s.patterns }

func (s *Server) actor(r *http.Request) (core.Actor, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return core.Actor{}, nil
	}
	return s.svc.ResolveSession(r.Context(), c.Value)
}

type handler func(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error)

func (s *Server) handle(pattern string, h handler) {
	s.patterns = append(s.patterns, pattern)
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			fail(w, &core.Error{Code: core.CodeForbidden,
				Message: "request blocked: it came from another site"})
			return
		}
		a, err := s.actor(r)
		if err != nil {
			fail(w, err)
			return
		}
		r = r.WithContext(auth.WithSource(r.Context(), source(r)))
		body, err := h(w, r, a)
		if err != nil {
			fail(w, err)
			return
		}
		if stream, ok := body.(http.HandlerFunc); ok {
			stream(w, r)
			return
		}
		if media, ok := body.(store.MediaStream); ok {
			w.Header().Set("Content-Type", media.ContentType)
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
			http.ServeContent(w, r, "", time.Time{}, media.Reader)
			return
		}
		if f, ok := body.(file); ok {
			sendFile(w, f)
			return
		}
		if body == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		reply(w, r, body)
	})
}

type file struct {
	contentType string
	data        []byte
}

func sendFile(w http.ResponseWriter, f file) {
	h := w.Header()
	h.Set("Content-Type", f.contentType)
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	h.Set("X-Content-Type-Options", "nosniff")
	csp := "default-src 'none'; sandbox"
	if f.contentType == "image/svg+xml" {
		csp = "default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:; sandbox"
	}
	h.Set("Content-Security-Policy", csp)
	w.Write(f.data)
}

func secure(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func sameOrigin(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	i := strings.Index(origin, "://")
	return i >= 0 && origin[i+3:] == r.Host
}

func respond(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		return
	}
}

func reply(w http.ResponseWriter, r *http.Request, body any) {
	buf, err := json.Marshal(body)
	if err != nil {
		fail(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Vary", "Accept-Encoding")
	if r.Method == http.MethodGet {
		sum := sha256.Sum256(buf)
		tag := `W/"` + base64.RawURLEncoding.EncodeToString(sum[:15]) + `"`
		h.Set("ETag", tag)
		if strings.Contains(r.Header.Get("If-None-Match"), tag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	if len(buf) < 1024 || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Write(buf)
		return
	}
	h.Set("Content-Encoding", "gzip")
	zw := gzips.Get().(*gzip.Writer)
	defer gzips.Put(zw)
	zw.Reset(w)
	zw.Write(buf)
	zw.Close()
}

var gzips = sync.Pool{New: func() any { return gzip.NewWriter(nil) }}

func statusFor(code core.Code) int {
	switch code {
	case core.CodeInvalid:
		return http.StatusBadRequest
	case core.CodeUnauthenticated:
		return http.StatusUnauthorized
	case core.CodeForbidden:
		return http.StatusForbidden
	case core.CodeNotFound:
		return http.StatusNotFound
	case core.CodeConflict:
		return http.StatusConflict
	case core.CodeRateLimited:
		return http.StatusTooManyRequests
	case core.CodeTooFarBehind:
		return http.StatusGone
	}
	return http.StatusInternalServerError
}

func fail(w http.ResponseWriter, err error) {
	var e *core.Error
	if errors.As(err, &e) {
		respond(w, statusFor(e.Code), map[string]any{"error": e})
		return
	}
	respond(w, http.StatusInternalServerError, map[string]any{
		"error": &core.Error{Code: "internal", Message: "something went wrong"}})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return &core.Error{Code: core.CodeInvalid, Message: "the request body is not valid: " + err.Error()}
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	v, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || v <= 0 {
		return 0, &core.Error{Code: core.CodeNotFound, Message: "not found"}
	}
	return v, nil
}

func queryInt(r *http.Request, name string) int64 {
	v, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	return v
}

func queryInts(r *http.Request, name string) []int64 {
	var out []int64
	for _, raw := range r.URL.Query()[name] {
		for _, part := range strings.Split(raw, ",") {
			if v, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil {
				out = append(out, v)
			}
		}
	}
	return out
}

func queryBool(r *http.Request, name string) bool {
	v := r.URL.Query().Get(name)
	return v == "1" || v == "true"
}
