package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/store"
)

const day = 24 * time.Hour

type fakePull struct {
	id      int64
	title   string
	state   string
	updated time.Time
}

type fakeForge struct {
	t       *testing.T
	kind    string
	repos   []string
	pulls   map[string][]fakePull
	denied  map[string]bool
	limited map[string]bool

	asked   []string
	counted int
	read    int
}

const fakePage = 3

func (f *fakeForge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.SplitN(r.URL.Path, "/", 4)[3]
	f.counted++
	switch path {
	case "user":
		fmt.Fprint(w, `{"login":"marta","username":"marta"}`)
		return
	case "user/repos", "projects":
		var out []map[string]any
		for i, name := range f.repos {
			if f.kind == "gitlab" {
				out = append(out, map[string]any{"id": i, "path_with_namespace": name})
			} else {
				out = append(out, map[string]any{"id": i, "full_name": name})
			}
		}
		json.NewEncoder(w).Encode(out)
		return
	}
	var name string
	for i, repo := range f.repos {
		if path == "repos/"+repo+"/pulls" || path == fmt.Sprintf("projects/%d/merge_requests", i) {
			name = repo
		}
	}
	f.asked = append(f.asked, name)
	if f.limited[name] {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"API rate limit exceeded"}`)
		return
	}
	if name == "" || f.denied[name] {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"Forbidden"}`)
		return
	}
	pulls := slices.Clone(f.pulls[name])
	slices.SortFunc(pulls, func(a, b fakePull) int { return b.updated.Compare(a.updated) })
	if after := r.URL.Query().Get("updated_after"); after != "" {
		since, err := time.Parse(time.RFC3339, after)
		if err != nil {
			f.t.Errorf("updated_after=%s: %v", after, err)
		}
		pulls = slices.DeleteFunc(pulls, func(p fakePull) bool { return p.updated.Before(since) })
	}
	page := 0
	fmt.Sscan(r.URL.Query().Get("page"), &page)
	pulls = pulls[min(len(pulls), page*fakePage):]
	if len(pulls) > fakePage {
		pulls = pulls[:fakePage]
		q := r.URL.Query()
		q.Set("page", fmt.Sprint(page+1))
		w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?%s>; rel="next"`, r.Host, r.URL.Path, q.Encode()))
	}
	out := []map[string]any{}
	for _, p := range pulls {
		state := p.state
		if f.kind == "gitlab" && state == "open" {
			state = "opened"
		}
		out = append(out, map[string]any{"id": p.id, "number": p.id, "iid": p.id, "title": p.title, "state": state,
			"updated_at": p.updated.UTC().Format(time.RFC3339)})
	}
	body, _ := json.Marshal(out)
	if f.kind == "github" {
		tag := fmt.Sprintf(`W/"%x"`, sha256.Sum256(body))
		w.Header().Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag {
			f.counted--
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	f.read += len(pulls)
	w.Write(body)
}

type syncWorld struct {
	*fakeForge
	c    *client
	srv  *Server
	now  time.Time
	team int64
}

func newSyncWorld(t *testing.T, kind string) *syncWorld {
	c, svc, srv := newTestServer(t)
	w := &syncWorld{c: c, srv: srv, now: time.Now().Truncate(time.Second), fakeForge: &fakeForge{t: t, kind: kind,
		repos: []string{"acme/web", "acme/api"}, pulls: map[string][]fakePull{}, denied: map[string]bool{}, limited: map[string]bool{}}}
	forge := httptest.NewServer(w.fakeForge)
	t.Cleanup(forge.Close)
	srv.Forges.HTTP = forge.Client()
	c.must("POST", "/api/instance/bootstrap", map[string]string{"username": "root", "password": "correct horse battery"})
	w.signIn()
	w.team = id(c.must("POST", "/api/teams", map[string]string{"name": "Solstice", "shortCode": "SOL"})["id"])
	if _, err := svc.AddForge(t.Context(), core.Actor{UserID: 1, IsAdmin: true},
		store.Forge{Kind: kind, Mode: "poll", URL: forge.URL, Token: "tok"}, srv.checkToken); err != nil {
		t.Fatal(err)
	}
	svc.Clock = func() int64 { return w.now.UnixMicro() }
	return w
}

func (w *syncWorld) signIn() {
	w.c.must("POST", "/api/auth/signin", map[string]string{"username": "root", "password": "correct horse battery"})
}

func (w *syncWorld) ticket() {
	w.c.must("POST", "/api/items", map[string]any{"kind": "ticket", "teamId": w.team, "title": "work"})
}

func (w *syncWorld) poll(after time.Duration) (syncError string) {
	w.t.Helper()
	w.now = w.now.Add(after)
	w.asked, w.counted, w.read = nil, 0, 0
	w.srv.pollOnce(context.Background(), w.now)
	f := w.c.must("GET", "/api/forges", nil)["list"].([]any)[0].(map[string]any)
	if id(f["syncedAt"]) != w.now.UnixMicro() {
		w.t.Fatal("the poll did not run")
	}
	syncError, _ = f["syncError"].(string)
	return syncError
}

func (w *syncWorld) states(ticket int) string {
	w.t.Helper()
	var out []string
	prs, _ := w.c.must("GET", fmt.Sprintf("/api/lookup/SOL-%d", ticket), nil)["pullRequests"].([]any)
	for _, pr := range prs {
		out = append(out, pr.(map[string]any)["state"].(string))
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func TestARoutineSyncReadsOnlyWhatChanged(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "forgejo"} {
		t.Run(kind, func(t *testing.T) {
			w := newSyncWorld(t, kind)
			w.ticket()
			w.ticket()
			for i := range int64(20) {
				w.pulls["acme/web"] = append(w.pulls["acme/web"],
					fakePull{100 + i, "chore", "open", w.now.Add(-time.Duration(i+2) * day)})
			}
			w.pulls["acme/web"] = append(w.pulls["acme/web"], fakePull{1, "SOL-1: old", "open", w.now.Add(-80 * day)},
				fakePull{2, "SOL-2: too old", "open", w.now.Add(-100 * day)})
			w.pulls["acme/api"] = []fakePull{{3, "SOL-1: new", "open", w.now.Add(-time.Hour)}}
			if msg := w.poll(0); msg != "" || w.states(1) != "open open" || w.states(2) != "" {
				t.Fatalf("the first sync: %q, SOL-1 %q, SOL-2 %q", msg, w.states(1), w.states(2))
			}

			w.poll(5 * time.Minute)
			if len(w.asked) != 2 || kind == "github" && w.counted != 1 || kind == "gitlab" && w.read != 2 {
				t.Fatalf("with nothing new it asked %v, spent %d requests and read %d", w.asked, w.counted, w.read)
			}

			w.pulls["acme/web"][20] = fakePull{1, "SOL-1: old", "closed", w.now.Add(time.Minute)}
			w.poll(5 * time.Minute)
			if len(w.asked) != 2 || kind == "github" && w.counted != 2 || w.states(1) != "closed open" {
				t.Fatalf("one change asked %v, spent %d requests and left SOL-1 %q", w.asked, w.counted, w.states(1))
			}
		})
	}
}

func TestASyncCatchesUp(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "forgejo"} {
		t.Run(kind, func(t *testing.T) {
			w := newSyncWorld(t, kind)
			for range 3 {
				w.ticket()
			}
			w.pulls["acme/web"] = []fakePull{{1, "SOL-1", "open", w.now.Add(-time.Hour)}}
			w.pulls["acme/api"] = []fakePull{{2, "SOL-2", "open", w.now.Add(-time.Hour)}}
			w.poll(0)

			w.limited["acme/api"] = true
			w.pulls["acme/web"][0] = fakePull{1, "SOL-1", "closed", w.now.Add(time.Minute)}
			w.pulls["acme/api"][0] = fakePull{2, "SOL-2", "closed", w.now.Add(time.Minute)}
			if msg := w.poll(5 * time.Minute); !strings.Contains(msg, "rate limit") || w.states(1) != "closed" {
				t.Fatalf("a sync cut short: %q, SOL-1 %q", msg, w.states(1))
			}
			w.poll(3 * time.Hour)
			w.limited["acme/api"] = false
			if msg := w.poll(3 * time.Hour); msg != "" || w.states(2) != "closed" {
				t.Fatalf("after failed syncs: %q, SOL-2 %q", msg, w.states(2))
			}

			for i := range int64(5) {
				w.pulls["acme/web"] = append(w.pulls["acme/web"], fakePull{10 + i, "chore", "open", w.now.Add(time.Duration(100+i) * day)})
			}
			w.pulls["acme/web"][0] = fakePull{1, "SOL-1", "open", w.now.Add(day)}
			w.now = w.now.Add(120 * day)
			w.signIn()
			if w.poll(0); w.states(1) != "open" {
				t.Fatalf("after 120 days down SOL-1 lists %q", w.states(1))
			}

			w.pulls["acme/api"] = append(w.pulls["acme/api"], fakePull{3, "SOL-4: before its ticket", "open", w.now})
			w.repos = append(w.repos, "acme/shared")
			w.pulls["acme/shared"] = []fakePull{{4, "SOL-3", "open", w.now.Add(-60 * day)}}
			if w.poll(5 * time.Minute); w.states(3) != "open" {
				t.Fatalf("a repository new to the token was not read back: %q", w.states(3))
			}
			w.ticket()
			if w.poll(day); w.states(4) != "open" {
				t.Fatalf("a day later SOL-4 lists %q", w.states(4))
			}
		})
	}
}

func TestAForgesClockCanDiffer(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "forgejo"} {
		for _, skew := range []time.Duration{-2 * time.Hour, 2 * time.Hour} {
			t.Run(fmt.Sprint(kind, skew), func(t *testing.T) {
				w := newSyncWorld(t, kind)
				w.ticket()
				w.pulls["acme/web"] = []fakePull{{1, "SOL-1", "open", w.now.Add(skew)}}
				w.poll(time.Minute)
				w.pulls["acme/web"][0] = fakePull{1, "SOL-1", "closed", w.now.Add(skew)}
				if w.poll(5 * time.Minute); w.states(1) != "closed" {
					t.Fatalf("SOL-1 lists %q", w.states(1))
				}
			})
		}
	}
}

func TestClosedRepositoriesAreRetriedHourly(t *testing.T) {
	w := newSyncWorld(t, "github")
	w.ticket()
	w.pulls["acme/api"] = []fakePull{{1, "SOL-1", "open", w.now.Add(-time.Hour)}}
	w.denied["acme/api"] = true
	if msg := w.poll(0); msg != "" || len(w.asked) != 2 {
		t.Fatalf("the first sync: %q, asked %v", msg, w.asked)
	}
	if w.poll(5 * time.Minute); !slices.Equal(w.asked, []string{"acme/web"}) {
		t.Fatalf("a closed repository was asked again: %v", w.asked)
	}
	w.denied["acme/api"] = false
	if w.poll(time.Hour); w.states(1) != "open" {
		t.Fatalf("once open again, SOL-1 lists %q", w.states(1))
	}

	w.denied["acme/web"], w.denied["acme/api"] = true, true
	for range 2 {
		if msg := w.poll(5 * time.Minute); msg == "" {
			t.Fatal("a token that reads nothing synced without an error")
		}
	}
	w.denied["acme/web"], w.denied["acme/api"] = false, false
	w.pulls["acme/api"][0].state, w.pulls["acme/api"][0].updated = "closed", w.now
	w.now = w.now.Add(time.Minute)
	synced := w.c.must("POST", "/api/forges/1/sync", nil)
	if synced["syncError"] != nil || w.states(1) != "closed" {
		t.Fatalf("Sync: %v, SOL-1 %q", synced["syncError"], w.states(1))
	}
}
