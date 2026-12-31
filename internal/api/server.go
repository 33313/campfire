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
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	openapi "github.com/33313/campfire/api"
	"github.com/33313/campfire/internal/auth"
	"github.com/33313/campfire/internal/backup"
	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/forge"
	"github.com/33313/campfire/internal/store"
	"github.com/33313/campfire/internal/stream"
	"github.com/33313/campfire/internal/updates"
)

const (
	sessionCookie = "campfire_session"
	browserCookie = "campfire_browser"
)

type Server struct {
	svc               *core.Service
	bus               *stream.Bus
	mux               *http.ServeMux
	patterns          []string
	HiddenTabGrace    time.Duration
	Snapshots         Snapshots
	snapshotChecks    *backup.Checks
	Data              Data
	MaxImage          int64
	MaxVideo          int64
	uploadErrors      uploadErrors
	Updates           *updates.Checker
	InstallUpdate     func(context.Context, core.Actor) error
	UpdateUnavailable string
	Forges            *forge.Client
}

func New(svc *core.Service, bus *stream.Bus) *Server {
	s := &Server{svc: svc, bus: bus, mux: http.NewServeMux(), Forges: forge.New(), snapshotChecks: backup.NewChecks()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) Patterns() []string { return s.patterns }

func cookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Server) actor(r *http.Request) (core.Actor, error) {
	token := auth.Bearer(r)
	if !auth.IsToken(token) {
		return s.svc.ResolveSession(r.Context(), cookie(r, sessionCookie))
	}
	a, err := s.svc.ResolveAgentToken(r.Context(), token)
	if err != nil {
		return a, err
	}
	if a.UserID == 0 {
		return a, &core.Error{Code: core.CodeUnauthenticated, Message: "this access token is wrong or was revoked"}
	}
	if !openapi.TokenPatterns()[r.Pattern] {
		return a, &core.Error{Code: core.CodeForbidden, Message: "an access token can't be used for this"}
	}
	return a, nil
}

type handler func(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error)

func (s *Server) handle(pattern string, h handler) {
	s.patterns = append(s.patterns, pattern)
	h = recovering(h)
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		var a core.Actor
		defer core.ReportPanic(r.Context(), pattern, &a)
		if !sameOrigin(r) {
			fail(w, r, a, &core.Error{Code: core.CodeForbidden,
				Message: "request blocked: it came from another site"})
			return
		}
		a, err := s.actor(r)
		if err != nil {
			fail(w, r, a, err)
			return
		}
		r = r.WithContext(auth.WithSource(r.Context(), source(r)))
		body, err := h(w, r, a)
		if err != nil {
			fail(w, r, a, err)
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
			content := &watchedReader{ReadSeeker: media.Reader}
			http.ServeContent(w, r, "", time.Time{}, content)
			if content.err != nil {
				core.Report(r.Context(), pattern, a, content.err)
			}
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
		reply(w, r, a, body)
	})
}

func recovering(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request, a core.Actor) (body any, err error) {
		defer func() {
			if p := recover(); p != nil {
				err = core.Panicked(p)
			}
		}()
		return h(w, r, a)
	}
}

type watchedReader struct {
	io.ReadSeeker
	err error
}

func (c *watchedReader) Read(p []byte) (int, error) {
	n, err := c.ReadSeeker.Read(p)
	if err != nil && err != io.EOF {
		c.err = err
	}
	return n, err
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

type inspectorKey struct{}

type inspector func(part string, body any)

func inspect(r *http.Request, part string, body any) {
	if see, ok := r.Context().Value(inspectorKey{}).(inspector); ok {
		see(part, body)
	}
}

func reply(w http.ResponseWriter, r *http.Request, a core.Actor, body any) {
	inspect(r, "response", body)
	buf, err := json.Marshal(body)
	if err != nil {
		fail(w, r, a, err)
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
	case core.CodeTooLarge:
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusInternalServerError
}

func fail(w http.ResponseWriter, r *http.Request, a core.Actor, err error) {
	e := core.Report(r.Context(), r.Pattern, a, err)
	if e.Code == core.CodeTooLarge {
		io.CopyN(io.Discard, r.Body, maxDiscard)
	}
	body := map[string]any{"error": e}
	inspect(r, "error", body)
	respond(w, statusFor(e.Code), body)
}

const (
	maxJSON    = 1 << 20
	maxDiscard = 64 << 20
)

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return bodyErr(err, "the request body is not valid: "+err.Error())
	}
	inspect(r, "request", v)
	return nil
}

func bodyErr(err error, message string) error {
	var big *http.MaxBytesError
	if errors.As(err, &big) {
		return core.TooLarge(big.Limit)
	}
	return &core.Error{Code: core.CodeInvalid, Message: message}
}

func pathID(r *http.Request, name string) (int64, error) {
	v, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || v <= 0 {
		return 0, &core.Error{Code: core.CodeNotFound, Message: "not found"}
	}
	return v, nil
}

type query struct{ url.Values }

func queryFrom(r *http.Request) query { return query{r.URL.Query()} }

func (q query) limit() int { return int(q.number("limit")) }

func (q query) number(name string) int64 {
	v, _ := strconv.ParseInt(q.Get(name), 10, 64)
	return v
}

func (q query) numbers(name string) []int64 {
	var out []int64
	for _, raw := range q.Values[name] {
		for part := range strings.SplitSeq(raw, ",") {
			if v, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil {
				out = append(out, v)
			}
		}
	}
	return out
}

func (q query) flag(name string) bool {
	v := q.Get(name)
	return v == "1" || v == "true"
}

func withID(next func(http.ResponseWriter, *http.Request, core.Actor, int64) (any, error)) handler {
	return func(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		return next(w, r, a, id)
	}
}

func withBody[T any](next func(http.ResponseWriter, *http.Request, core.Actor, T) (any, error)) handler {
	return func(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
		var in T
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return next(w, r, a, in)
	}
}

func withIDBody[T any](next func(http.ResponseWriter, *http.Request, core.Actor, int64, T) (any, error)) handler {
	return withID(func(w http.ResponseWriter, r *http.Request, a core.Actor, id int64) (any, error) {
		var in T
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return next(w, r, a, id, in)
	})
}

func action[R any](fn func(context.Context, core.Actor) (R, error)) handler {
	return func(_ http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
		return fn(r.Context(), a)
	}
}

func bodyAction[T, R any](fn func(context.Context, core.Actor, T) (R, error)) handler {
	return withBody(func(_ http.ResponseWriter, r *http.Request, a core.Actor, in T) (any, error) {
		return fn(r.Context(), a, in)
	})
}

func byID[R any](fn func(context.Context, core.Actor, int64) (R, error)) handler {
	return withID(func(_ http.ResponseWriter, r *http.Request, a core.Actor, id int64) (any, error) {
		return fn(r.Context(), a, id)
	})
}

func commandByID(fn func(context.Context, core.Actor, int64) error) handler {
	return withID(func(_ http.ResponseWriter, r *http.Request, a core.Actor, id int64) (any, error) {
		return nil, fn(r.Context(), a, id)
	})
}

func (s *Server) handleAdmin(pattern string, next handler) {
	s.handle(pattern, func(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
		if err := core.RequireInstanceAdmin(a); err != nil {
			return nil, err
		}
		return next(w, r, a)
	})
}
