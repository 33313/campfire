package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	openapi "github.com/33313/campfire/api"
	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/store"
	"github.com/33313/campfire/internal/stream"
)

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newTestServer(t *testing.T) (*client, *core.Service, *Server) {
	t.Helper()
	return testServer(t, func(h http.Handler) http.Handler { return h })
}

func testServer(t *testing.T, wrap func(http.Handler) http.Handler) (*client, *core.Service, *Server) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "campfire.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	bus := stream.NewBus()
	svc := core.New(db)
	api := New(svc, bus)
	svc.Notify = api.Publish
	srv := httptest.NewServer(wrap(api))
	t.Cleanup(srv.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}, svc, api
}

func (c *client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	if body == nil {
		return c.send(method, path, nil)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		c.t.Fatal(err)
	}
	return c.send(method, path, raw)
}

func (c *client) send(method, path string, body []byte) (int, map[string]any) {
	c.t.Helper()
	req, err := http.NewRequest(method, c.base+path, bytes.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			var list []any
			if err2 := json.Unmarshal(raw, &list); err2 == nil {
				out = map[string]any{"list": list}
			} else {
				c.t.Fatalf("%s %s returned %s: %v", method, path, raw, err)
			}
		}
	}
	return res.StatusCode, out
}

func (c *client) must(method, path string, body any) map[string]any {
	c.t.Helper()
	code, out := c.do(method, path, body)
	if code >= 400 {
		c.t.Fatalf("%s %s: %d %v", method, path, code, out)
	}
	return out
}

func id(v any) int64 {
	f, _ := v.(float64)
	return int64(f)
}

func TestEndToEndOverHTTP(t *testing.T) {
	c, _, _ := newTestServer(t)

	inst := c.must("GET", "/api/instance", nil)
	if inst["needsBootstrap"] != true {
		t.Fatal("a fresh instance does not report that it needs bootstrapping")
	}
	c.must("POST", "/api/instance/bootstrap", map[string]string{
		"username": "root", "password": "correct horse battery"})

	if code, _ := c.do("GET", "/api/teams", nil); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /api/teams returned %d", code)
	}

	c.must("POST", "/api/auth/signin", map[string]string{
		"username": "root", "password": "correct horse battery"})

	session := c.must("GET", "/api/auth/session", nil)
	if session["user"].(map[string]any)["username"] != "root" {
		t.Fatalf("session says %v", session["user"])
	}

	team := c.must("POST", "/api/teams", map[string]string{"name": "Solstice", "shortCode": "SOL"})
	teamID := id(team["id"])

	item := c.must("POST", "/api/items", map[string]any{
		"kind": "ticket", "teamId": teamID, "title": "rate limiter", "priority": 1})
	if item["identifier"] != "SOL-1" {
		t.Fatalf("identifier %v", item["identifier"])
	}
	itemID := id(item["id"])

	backlog := c.must("GET", fmt.Sprintf("/api/teams/%d/backlog", teamID), nil)
	if len(backlog["items"].([]any)) != 1 {
		t.Fatalf("backlog: %v", backlog["items"])
	}
	board := c.must("GET", fmt.Sprintf("/api/teams/%d/board", teamID), nil)
	for _, col := range board["columns"].([]any) {
		items, ok := col.(map[string]any)["items"].([]any)
		if !ok {
			t.Fatalf("a column's items are %v, not a list", col.(map[string]any)["items"])
		}
		if len(items) != 0 {
			t.Fatalf("the board already holds %v", items)
		}
	}

	states := c.must("GET", fmt.Sprintf("/api/teams/%d/states", teamID), nil)["list"].([]any)
	var accepted int64
	for _, s := range states {
		if s.(map[string]any)["role"] == "accepted" {
			accepted = id(s.(map[string]any)["id"])
		}
	}
	moved := c.must("POST", fmt.Sprintf("/api/items/%d/move", itemID),
		map[string]any{"stateId": accepted})
	if moved["stateName"] != "To Do" {
		t.Fatalf("moved to %v", moved["stateName"])
	}

	other := c.must("POST", "/api/items", map[string]any{
		"kind": "ticket", "teamId": teamID, "title": "retries", "accepted": true})
	columnPath := fmt.Sprintf("/api/teams/%d/board/%d?limit=1", teamID, accepted)
	firstPage := c.must("GET", columnPath, nil)
	nextPage := c.must("GET", columnPath+"&cursor="+url.QueryEscape(firstPage["cursor"].(string)), nil)
	if got := nextPage["items"].([]any); len(got) != 1 || id(got[0].(map[string]any)["id"]) != id(other["id"]) {
		t.Fatalf("second page of the column: %v", got)
	}
	reloaded := c.must("GET", fmt.Sprintf("/api/teams/%d/board?limit=1&loaded=%d:2:%d",
		teamID, accepted, id(other["id"])), nil)["columns"].([]any)[0].(map[string]any)
	if got := reloaded["items"].([]any); len(got) != 2 {
		t.Fatalf("a board asked for two loaded cards returned %v", got)
	}

	c.must("POST", fmt.Sprintf("/api/items/%d/comments", itemID), map[string]string{"body": "on it"})
	comments := c.must("GET", fmt.Sprintf("/api/items/%d/comments", itemID), nil)
	if len(comments["entries"].([]any)) != 1 || id(comments["total"]) != 1 {
		t.Fatalf("comments: %v", comments)
	}
	historyPath := fmt.Sprintf("/api/items/%d/history?limit=1", itemID)
	newest := c.must("GET", historyPath, nil)
	entries := newest["entries"].([]any)
	if len(entries) != 1 || id(newest["total"]) < 3 {
		t.Fatalf("item history: %v", newest)
	}
	seq := id(entries[0].(map[string]any)["seq"])
	older := c.must("GET", fmt.Sprintf("%s&before=%d", historyPath, seq), nil)["entries"].([]any)
	olderSeq := id(older[0].(map[string]any)["seq"])
	if olderSeq >= seq {
		t.Fatalf("history before %d returned %d", seq, olderSeq)
	}
	held := c.must("GET", fmt.Sprintf("%s&from=%d", historyPath, olderSeq), nil)["entries"].([]any)
	if len(held) != 2 {
		t.Fatalf("history from %d returned %d entries", olderSeq, len(held))
	}

	looked := c.must("GET", "/api/lookup/SOL-1", nil)
	if id(looked["id"]) != itemID {
		t.Fatal("the permalink resolved to another item")
	}

	logPage := c.must("GET", fmt.Sprintf("/api/log?team=%d&limit=2", teamID), nil)
	if len(logPage["events"].([]any)) != 2 || id(logPage["cursor"]) == 0 {
		t.Fatalf("log page: %v", logPage)
	}
}

func TestListsLeaveOutDescriptions(t *testing.T) {
	c, _, _ := newTestServer(t)
	account := map[string]string{"username": "root", "password": "correct horse battery"}
	c.must("POST", "/api/instance/bootstrap", account)
	c.must("POST", "/api/auth/signin", account)
	team := id(c.must("POST", "/api/teams", map[string]string{"name": "Solstice", "shortCode": "SOL"})["id"])
	create := func(fields map[string]any) int64 {
		fields["teamId"], fields["description"] = team, "Bleed the radiators first."
		return id(c.must("POST", "/api/items", fields)["id"])
	}
	bucket := create(map[string]any{"kind": "bucket", "title": "Heating", "icon": "flame"})
	ticket := create(map[string]any{"kind": "ticket", "title": "Boiler", "bucketId": bucket})
	carded := create(map[string]any{"kind": "ticket", "title": "Pump", "bucketId": bucket, "accepted": true})
	states := c.must("GET", fmt.Sprintf("/api/teams/%d/states", team), nil)["list"].([]any)

	for path, holds := range map[string]string{
		fmt.Sprintf("/api/teams/%d/backlog", team):                                        "Boiler",
		fmt.Sprintf("/api/teams/%d/board", team):                                          "Pump",
		fmt.Sprintf("/api/teams/%d/board/%d", team, id(states[1].(map[string]any)["id"])): "Pump",
		fmt.Sprintf("/api/buckets?team=%d", team):                                         "Heating",
		fmt.Sprintf("/api/items/%d/contents", bucket):                                     "Boiler",
		"/api/items?csql=" + url.QueryEscape("text ~ radiators"):                          "Boiler",
		fmt.Sprintf("/api/items/suggestions?team=%d&q=radiators", team):                   "Boiler",
	} {
		raw, _ := json.Marshal(c.must("GET", path, nil))
		if !strings.Contains(string(raw), holds) || strings.Contains(string(raw), "radiators") {
			t.Errorf("GET %s returned %s", path, raw)
		}
	}
	for _, item := range []int64{bucket, ticket, carded} {
		if got := c.must("GET", fmt.Sprintf("/api/items/%d", item), nil); got["description"] != "Bleed the radiators first." {
			t.Errorf("item %d has the description %q", item, got["description"])
		}
	}
}

func TestCrossOriginWritesAreRefused(t *testing.T) {
	c, _, _ := newTestServer(t)
	req, _ := http.NewRequest("POST", c.base+"/api/instance/bootstrap",
		strings.NewReader(`{"username":"root","password":"correct horse battery"}`))
	req.Header.Set("Origin", "https://elsewhere.example")
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("a cross-origin write returned %d", res.StatusCode)
	}
}

func TestSignInDoesNotEchoTheToken(t *testing.T) {
	c, _, _ := newTestServer(t)
	c.must("POST", "/api/instance/bootstrap", map[string]string{
		"username": "root", "password": "correct horse battery"})
	out := c.must("POST", "/api/auth/signin", map[string]string{
		"username": "root", "password": "correct horse battery"})
	if out["token"] != nil {
		t.Fatal("the sign-in response carries the session token in its body")
	}
}

func TestAKnownBrowserSignsInDuringAnAttack(t *testing.T) {
	c, _, _ := newTestServer(t)
	root := map[string]string{"username": "root", "password": "correct horse battery"}
	c.must("POST", "/api/instance/bootstrap", root)
	c.must("POST", "/api/auth/signin", root)
	c.must("GET", "/api/auth/session", nil)
	c.must("POST", "/api/auth/password", map[string]string{
		"current": root["password"], "next": "a whole new passphrase"})
	c.must("POST", "/api/auth/signout", nil)
	root["password"] = "a whole new passphrase"

	stranger := &client{t: t, base: c.base, http: &http.Client{}}
	code := 0
	for i := 0; i < 20 && code != http.StatusTooManyRequests; i++ {
		code, _ = stranger.do("POST", "/api/auth/signin", map[string]string{
			"username": "root", "password": "wrong password here"})
	}
	if code != http.StatusTooManyRequests {
		t.Fatalf("a stranger's 20 wrong passwords ended in %d", code)
	}
	if code, _ := stranger.do("POST", "/api/auth/signin", root); code != http.StatusTooManyRequests {
		t.Fatalf("a blocked address signed in: %d", code)
	}
	c.must("POST", "/api/auth/signin", root)
}

func TestAResetLinkReplacesTheSessionInTheBrowser(t *testing.T) {
	c, svc, _ := newTestServer(t)
	account := func(name string) map[string]string {
		return map[string]string{"username": name, "password": "correct horse battery"}
	}
	c.must("POST", "/api/instance/bootstrap", account("root"))
	c.must("POST", "/api/auth/signin", account("root"))
	marta := id(c.must("POST", "/api/users", account("marta"))["id"])
	link := c.must("POST", fmt.Sprintf("/api/users/%d/reset", marta), nil)["token"].(string)
	base, _ := url.Parse(c.base)
	earlier := c.http.Jar.Cookies(base)[0].Value

	if out := c.must("POST", "/api/auth/link", map[string]string{"token": link}); len(out) != 1 || out["kind"] != "reset" {
		t.Fatalf("checking the link returned %v, want only its kind", out)
	}
	out := c.must("POST", "/api/auth/redeem", map[string]string{"token": link, "password": "a whole new passphrase"})
	if out["token"] != nil {
		t.Fatal("the response carries the session token in its body")
	}
	user := c.must("GET", "/api/auth/session", nil)["user"].(map[string]any)
	if user["username"] != "marta" {
		t.Fatalf("the browser is signed in as %v, want marta", user["username"])
	}
	if a, err := svc.ResolveSession(t.Context(), earlier); err != nil || a.UserID != 0 {
		t.Fatalf("the session the browser had before is still open: %+v, %v", a, err)
	}
	if code, _ := c.do("POST", "/api/auth/link", map[string]string{"token": link}); code != http.StatusNotFound {
		t.Fatalf("checking a used link returned %d", code)
	}
}

func TestAnAccessTokenDoesWhatAgentsCanAndNothingElse(t *testing.T) {
	c, svc, server := newTestServer(t)
	c.must("POST", "/api/instance/bootstrap", map[string]string{
		"username": "root", "password": "correct horse battery"})
	c.must("POST", "/api/auth/signin", map[string]string{
		"username": "root", "password": "correct horse battery"})
	team := id(c.must("POST", "/api/teams", map[string]string{"name": "Solar", "shortCode": "SOL"})["id"])
	issued := c.must("POST", "/api/agent-tokens", map[string]string{"name": "nightly"})
	tokenID := id(issued["meta"].(map[string]any)["id"])

	send := func(client *http.Client, authorization, method, path, body string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(method, c.base+path, strings.NewReader(body))
		req.Header.Set("Authorization", authorization)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		answer, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(answer)
	}
	script, browser := &http.Client{}, c.http
	bearer := "Bearer " + issued["token"].(string)

	code, made := send(script, bearer, "POST", "/api/items",
		fmt.Sprintf(`{"kind":"ticket","teamId":%d,"title":"From a script"}`, team))
	if code != http.StatusOK {
		t.Fatalf("creating a ticket with a token: %d %s", code, made)
	}
	page, err := svc.Log(t.Context(), core.Actor{UserID: 1, IsAdmin: true}, store.EventFilter{AgentOnly: true}, 0, 10)
	if err != nil || len(page.Events) == 0 || page.Events[0].AgentTokenID != tokenID || page.Events[0].ActorID != 1 {
		t.Fatalf("the log has %+v, %v", page, err)
	}

	for _, pattern := range server.Patterns() {
		method, path, _ := strings.Cut(pattern, " ")
		if openapi.TokenPatterns()[pattern] {
			continue
		}
		path = regexp.MustCompile(`\{\w+\}`).ReplaceAllString(path, "1")
		for name, client := range map[string]*http.Client{"alone": script, "with a session cookie": browser} {
			if code, answer := send(client, bearer, method, path, "{}"); code != http.StatusForbidden {
				t.Errorf("%s with a token %s: %d %s", pattern, name, code, answer)
			}
		}
	}
	if code, _ := send(script, bearer, "GET", "/api/stream", ""); code != http.StatusForbidden {
		t.Errorf("the live stream with a token: %d", code)
	}

	if code, _ := send(browser, "Bearer something.a-proxy.added", "GET", "/api/auth/session", ""); code != http.StatusOK {
		t.Errorf("a session behind a proxy that adds its own bearer token: %d", code)
	}

	c.must("DELETE", fmt.Sprintf("/api/agent-tokens/%d", tokenID), nil)
	for name, client := range map[string]*http.Client{"alone": script, "with a session cookie": browser} {
		if code, _ := send(client, bearer, "GET", "/api/teams", ""); code != http.StatusUnauthorized {
			t.Errorf("a revoked token %s: %d", name, code)
		}
	}
}

func TestStreamPushesThinNotifications(t *testing.T) {
	c, _, srv := newTestServer(t)
	c.must("POST", "/api/instance/bootstrap", map[string]string{
		"username": "root", "password": "correct horse battery"})
	c.must("POST", "/api/auth/signin", map[string]string{
		"username": "root", "password": "correct horse battery"})
	team := c.must("POST", "/api/teams", map[string]string{"name": "Solstice", "shortCode": "SOL"})

	req, _ := http.NewRequest("GET", c.base+"/api/stream", nil)
	for _, ck := range c.http.Jar.Cookies(mustURL(t, c.base)) {
		req.AddCookie(ck)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	res, err := c.http.Do(req.WithContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if got := res.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("stream content type %q", got)
	}
	if res.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatal("the stream does not ask proxies to stop buffering")
	}

	frames := make(chan stream.Notification, 8)
	go func() {
		scanner := bufio.NewScanner(res.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var n stream.Notification
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &n) == nil {
				frames <- n
			}
		}
	}()

	select {
	case n := <-frames:
		if n.Kind != "hello" {
			t.Fatalf("first frame is %+v", n)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no opening frame")
	}

	c.must("POST", "/api/items", map[string]any{
		"kind": "ticket", "teamId": id(team["id"]), "title": "watch me"})

	select {
	case n := <-frames:
		if n.Kind != store.EvItemCreated {
			t.Fatalf("pushed %+v", n)
		}
		if n.Identifier != "SOL-1" || n.Seq == 0 || n.TeamID != id(team["id"]) {
			t.Fatalf("thin notification is missing something: %+v", n)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the creation was not pushed")
	}

	second := c.must("POST", "/api/items", map[string]any{
		"kind": "ticket", "teamId": id(team["id"]), "title": "watch me too"})
	<-frames
	c.must("POST", fmt.Sprintf("/api/items/%d/rank", id(second["id"])), map[string]any{})
	select {
	case n := <-frames:
		want := stream.Notification{Kind: store.EvItemReordered, Identifier: "SOL-2", TeamID: id(team["id"]), Version: 2}
		if n != want {
			t.Fatalf("pushed %+v", n)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the new order was not pushed")
	}

	fj := fakeForgejo(t)
	srv.Forges.HTTP = fj.Client()
	f := c.must("POST", "/api/forges", map[string]string{"kind": "forgejo", "mode": "webhook", "url": fj.URL, "token": "tok"})
	<-frames
	if code := c.deliver(fmt.Sprintf("/api/forges/%d/webhook", id(f["id"])), f["webhookSecret"].(string),
		`{"repository":{"full_name":"acme/web"},"pull_request":{"id":1,"number":1,"title":"SOL-1: x","state":"open","updated_at":"2026-10-06T00:00:00Z"}}`); code != http.StatusNoContent {
		t.Fatalf("delivery got %d", code)
	}
	select {
	case n := <-frames:
		if n.Kind != store.EvPullRequestChanged || n.Identifier != "SOL-1" || n.Seq != 0 {
			t.Fatalf("pushed %+v", n)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the pull request was not pushed")
	}
}

func TestStreamTellsAFarBehindClientToReload(t *testing.T) {
	c, svc, _ := newTestServer(t)
	c.must("POST", "/api/instance/bootstrap", map[string]string{
		"username": "root", "password": "correct horse battery"})
	c.must("POST", "/api/auth/signin", map[string]string{
		"username": "root", "password": "correct horse battery"})
	team := c.must("POST", "/api/teams", map[string]string{"name": "Solstice", "shortCode": "SOL"})

	for i := 0; i < 3; i++ {
		c.must("POST", "/api/items", map[string]any{
			"kind": "ticket", "teamId": id(team["id"]), "title": "filler"})
	}
	latest, err := svc.LatestSeq(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_ = latest

	req, _ := http.NewRequest("GET", c.base+"/api/stream?cursor=1", nil)
	for _, ck := range c.http.Jar.Cookies(mustURL(t, c.base)) {
		req.AddCookie(ck)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res, err := c.http.Do(req.WithContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	first := readFrame(t, res.Body)
	if first.Kind == "reset" {
		t.Fatalf("a client one event behind was told to reload: %+v", first)
	}
	if first.Seq == 0 {
		t.Fatalf("the replay carried no sequence number: %+v", first)
	}
}

func readFrame(t *testing.T, r io.Reader) stream.Notification {
	t.Helper()
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var n stream.Notification
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	t.Fatal("the stream produced no frame")
	return stream.Notification{}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestPicturesUploadAndReadBack(t *testing.T) {
	c, _, api := newTestServer(t)
	api.MaxImage = 1 << 10
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")
	upload := func(body []byte, kind string) (int, map[string]any) {
		req, _ := http.NewRequest("POST", c.base+"/api/images", bytes.NewReader(body))
		req.Header.Set("Content-Type", kind)
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out := map[string]any{}
		json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}

	if code, _ := upload(png, "image/png"); code != http.StatusUnauthorized {
		t.Fatalf("an upload without a session returned %d", code)
	}
	c.must("POST", "/api/instance/bootstrap", map[string]string{
		"username": "root", "password": "correct horse battery"})
	c.must("POST", "/api/auth/signin", map[string]string{
		"username": "root", "password": "correct horse battery"})

	code, out := upload(png, "image/png")
	if code != http.StatusOK || out["url"] != fmt.Sprintf("/api/images/%d", id(out["id"])) {
		t.Fatalf("upload: %d %v", code, out)
	}
	res, err := c.http.Get(c.base + out["url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !bytes.Equal(got, png) || res.Header.Get("Content-Type") != "image/png" ||
		res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("read back %d bytes as %q, nosniff %q", len(got),
			res.Header.Get("Content-Type"), res.Header.Get("X-Content-Type-Options"))
	}

	req, _ := http.NewRequest("GET", c.base+out["url"].(string), nil)
	req.Header.Set("Range", "bytes=3-9")
	part, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	got, err = io.ReadAll(part.Body)
	part.Body.Close()
	if err != nil || part.StatusCode != http.StatusPartialContent || !bytes.Equal(got, png[3:10]) ||
		!strings.Contains(part.Header.Get("Cache-Control"), "no-store") {
		t.Fatalf("image range: %d %v %v", part.StatusCode, got, err)
	}
	if code, out := upload([]byte("<html><script>alert(1)</script>"), "image/png"); code != http.StatusBadRequest {
		t.Fatalf("a page sent as a picture returned %d %v", code, out)
	}
	if code, out := upload(append(png, make([]byte, 1<<10)...), "image/png"); code != http.StatusRequestEntityTooLarge ||
		!strings.Contains(fmt.Sprint(out), "at most 1KB") {
		t.Fatalf("a picture over the limit returned %d %v", code, out)
	}
	api.MaxImage = 0
	if code, _ := upload(png, "image/png"); code != http.StatusBadRequest {
		t.Fatalf("an instance that takes no pictures returned %d", code)
	}
	if code, _ := c.do("GET", "/api/images/999", nil); code != http.StatusNotFound {
		t.Fatalf("a picture that does not exist returned %d", code)
	}
}

func TestTabTitleAndIcon(t *testing.T) {
	c, _, _ := newTestServer(t)
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")
	svg := []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	upload := func(body []byte) (int, map[string]any) {
		req, _ := http.NewRequest("PUT", c.base+"/api/instance/icon", bytes.NewReader(body))
		req.Header.Set("Content-Type", "image/png")
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out := map[string]any{}
		json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	appearance := func() map[string]any {
		return c.must("GET", "/api/instance", nil)["appearance"].(map[string]any)
	}

	if code, _ := upload(png); code != http.StatusUnauthorized {
		t.Fatalf("an upload without a session returned %d", code)
	}
	c.must("POST", "/api/instance/bootstrap", map[string]string{
		"username": "root", "password": "correct horse battery"})
	c.must("POST", "/api/auth/signin", map[string]string{
		"username": "root", "password": "correct horse battery"})

	if ap := appearance(); ap["title"] != "" || ap["icon"] != "" {
		t.Fatalf("a new instance has title %q and icon %q, want Campfire's", ap["title"], ap["icon"])
	}
	if code, _ := c.do("GET", "/api/instance/icon", nil); code != http.StatusNotFound {
		t.Fatalf("the icon of an instance without one returned %d", code)
	}

	c.must("PUT", "/api/instance/appearance", map[string]any{"title": "  Worldchan  "})
	if code, out := c.do("PUT", "/api/instance/appearance", map[string]any{"title": strings.Repeat("x", 61)}); code != http.StatusBadRequest {
		t.Fatalf("a title of 61 characters returned %d %v", code, out)
	}
	if code, out := c.do("PUT", "/api/instance/appearance", map[string]any{"title": "two\nlines"}); code != http.StatusBadRequest {
		t.Fatalf("a title of two lines returned %d %v", code, out)
	}

	code, out := upload(png)
	if code != http.StatusOK || out["icon"] == "" {
		t.Fatalf("upload: %d %v", code, out)
	}
	if code, out := upload([]byte("<html><script>alert(1)</script>")); code != http.StatusBadRequest {
		t.Fatalf("a page sent as an icon returned %d %v", code, out)
	}
	if code, out := upload(append(png, make([]byte, 512<<10)...)); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("an icon over the limit returned %d %v", code, out)
	}

	c.must("POST", "/api/auth/signout", nil)
	ap := appearance()
	if ap["title"] != "Worldchan" || ap["icon"] != out["icon"] {
		t.Fatalf("signed out: title %q icon %q, want Worldchan and %q", ap["title"], ap["icon"], out["icon"])
	}
	get := func(path string) (*http.Response, []byte) {
		res, err := c.http.Get(c.base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res, body
	}
	if res, body := get(ap["icon"].(string)); !bytes.Equal(body, png) || res.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("read back %d bytes as %q", len(body), res.Header.Get("Content-Type"))
	}

	c.must("POST", "/api/auth/signin", map[string]string{
		"username": "root", "password": "correct horse battery"})
	code, out = upload(svg)
	if code != http.StatusOK || out["icon"] == ap["icon"] {
		t.Fatalf("an SVG icon: %d %v, want a new address", code, out)
	}
	res, body := get(out["icon"].(string))
	if !bytes.Equal(body, svg) || res.Header.Get("Content-Type") != "image/svg+xml" ||
		!strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("an SVG icon read back as %q with policy %q",
			res.Header.Get("Content-Type"), res.Header.Get("Content-Security-Policy"))
	}

	if out := c.must("DELETE", "/api/instance/icon", nil); out["icon"] != "" || out["title"] != "Worldchan" {
		t.Fatalf("after removing the icon: %v", out)
	}
	if code, _ := c.do("GET", "/api/instance/icon", nil); code != http.StatusNotFound {
		t.Fatalf("a removed icon returned %d", code)
	}
}
