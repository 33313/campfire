package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/store"
)

type harness struct {
	t      *testing.T
	server *httptest.Server
	svc    *core.Service
	token  string
	admin  core.Actor
	team   *store.Team
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "campfire.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	svc := core.New(db)
	ctx := context.Background()

	u, err := svc.Bootstrap(ctx, "greg", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	admin := core.Actor{UserID: u.ID, Username: u.Username, IsAdmin: true}
	team, err := svc.CreateTeam(ctx, admin, "Solstice", "SOL")
	if err != nil {
		t.Fatal(err)
	}
	issued, err := svc.IssueAgentToken(ctx, admin, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(svc, "test"))
	t.Cleanup(srv.Close)
	return &harness{t: t, server: srv, svc: svc, token: issued.Token, admin: admin, team: team}
}

func (h *harness) rpc(method string, params any, token string) map[string]any {
	h.t.Helper()
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": method, "params": params,
	})
	req, _ := http.NewRequest("POST", h.server.URL, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return map[string]any{"status": float64(res.StatusCode)}
	}
	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		h.t.Fatal(err)
	}
	return out
}

func (h *harness) call(name string, args map[string]any) map[string]any {
	h.t.Helper()
	out := h.rpc("tools/call", map[string]any{"name": name, "arguments": args}, h.token)
	result, _ := out["result"].(map[string]any)
	if result == nil {
		h.t.Fatalf("%s: %v", name, out)
	}
	if result["isError"] == true {
		h.t.Fatalf("%s: %s", name, textOf(result))
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(textOf(result)), &decoded); err != nil {
		return map[string]any{"raw": textOf(result)}
	}
	return decoded
}

func (h *harness) callErr(name string, args map[string]any) string {
	h.t.Helper()
	out := h.rpc("tools/call", map[string]any{"name": name, "arguments": args}, h.token)
	result, _ := out["result"].(map[string]any)
	if result == nil || result["isError"] != true {
		h.t.Fatalf("%s was expected to be refused, got %v", name, out)
	}
	return textOf(result)
}

func textOf(result map[string]any) string {
	content, _ := result["content"].([]any)
	if len(content) == 0 {
		return ""
	}
	first, _ := content[0].(map[string]any)
	s, _ := first["text"].(string)
	return s
}

func TestExcludedOperationsHaveNoTool(t *testing.T) {
	h := newHarness(t)
	out := h.rpc("tools/list", nil, h.token)
	result := out["result"].(map[string]any)
	names := map[string]bool{}
	for _, raw := range result["tools"].([]any) {
		names[raw.(map[string]any)["name"].(string)] = true
	}
	for _, forbidden := range []string{
		"create_user", "create_invitation", "create_password_reset",
		"create_team", "archive_team", "set_member", "remove_member",
		"create_work_state", "update_work_state", "delete_work_state",
		"reassign_bucket", "delete_item", "delete_comment",
		"issue_agent_token", "revoke_agent_token",
		"list_snapshots", "create_snapshot", "restore_snapshot",
	} {
		if names[forbidden] {
			t.Errorf("%s is exposed to agents", forbidden)
		}
	}
	out = h.rpc("tools/call", map[string]any{"name": "delete_item",
		"arguments": map[string]any{"itemId": 1}}, h.token)
	rpcErr, _ := out["error"].(map[string]any)
	if rpcErr == nil || !strings.Contains(rpcErr["message"].(string), "no such tool") {
		t.Fatalf("calling an excluded tool gave %v", out)
	}
}

func TestUnauthenticatedCallsAreRefused(t *testing.T) {
	h := newHarness(t)
	if got := h.rpc("tools/list", nil, "")["status"]; got != float64(http.StatusUnauthorized) {
		t.Fatalf("no token: status %v", got)
	}
	if got := h.rpc("tools/list", nil, "not-a-real-token")["status"]; got != float64(http.StatusUnauthorized) {
		t.Fatalf("a nonsense token: status %v", got)
	}
}

func TestFaultsAreLoggedAndRefusalsAreClear(t *testing.T) {
	h := newHarness(t)
	var out bytes.Buffer
	before := log.Writer()
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(before) })

	view := map[string]any{"teamId": h.team.ID, "name": "Mine", "query": "kind = ticket"}
	h.call("create_saved_view", view)
	if got := h.callErr("create_saved_view", view); got != "conflict: this team already has a view with that name" {
		t.Fatalf("a duplicate view: %s", got)
	}
	big := h.rpc("tools/call", map[string]any{"name": "list_labels", "arguments": map[string]any{"x": strings.Repeat("x", 2<<20)}}, h.token)
	refused, _ := big["error"].(map[string]any)
	if refused["code"] != float64(codeParse) || refused["message"] != "the request is over the 1MB limit" {
		t.Fatalf("an oversized call: %v", big)
	}
	if out.Len() != 0 {
		t.Fatalf("a refusal was logged: %s", &out)
	}

	if _, err := h.svc.DB.W.Exec(`DROP TABLE item_labels; DROP TABLE labels`); err != nil {
		t.Fatal(err)
	}
	got := h.callErr("list_labels", nil)
	ref := regexp.MustCompile(`E-\d+`).FindString(got)
	line := out.String()
	if !strings.HasPrefix(got, "internal: ") || ref == "" || strings.Count(line, ", reference ") != 1 ||
		!strings.Contains(line, "POST /mcp list_labels, user 1, reference "+ref+": ") || !strings.Contains(line, "no such table") {
		t.Fatalf("the agent saw %q and the log has %q", got, line)
	}
}

func TestRevocationTakesEffectImmediately(t *testing.T) {
	h := newHarness(t)
	h.call("list_teams", map[string]any{})
	tokens, err := h.svc.ListAgentTokens(context.Background(), h.admin, h.admin.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.svc.RevokeAgentToken(context.Background(), h.admin, tokens[0].ID); err != nil {
		t.Fatal(err)
	}
	if got := h.rpc("tools/list", nil, h.token)["status"]; got != float64(http.StatusUnauthorized) {
		t.Fatalf("a revoked token still worked: %v", got)
	}
}

func TestInitializeAndToolsList(t *testing.T) {
	h := newHarness(t)
	out := h.rpc("initialize", map[string]any{}, h.token)
	result := out["result"].(map[string]any)
	if result["protocolVersion"] != protocolVersion {
		t.Fatalf("protocol version %v", result["protocolVersion"])
	}
	if result["capabilities"].(map[string]any)["tools"] == nil {
		t.Fatal("the server does not advertise tools")
	}

	out = h.rpc("tools/list", nil, h.token)
	tools := out["result"].(map[string]any)["tools"].([]any)
	if len(tools) < 20 {
		t.Fatalf("only %d tools", len(tools))
	}
	for _, raw := range tools {
		tl := raw.(map[string]any)
		if tl["description"] == "" || tl["inputSchema"] == nil {
			t.Fatalf("tool %v is missing a description or a schema", tl["name"])
		}
	}
}

func TestAnAgentCanRunAnOrdinaryDay(t *testing.T) {
	h := newHarness(t)

	states := h.call("list_work_states", map[string]any{"teamId": h.team.ID})
	var stateList []any
	json.Unmarshal([]byte(states["raw"].(string)), &stateList)
	byRole := map[string]float64{}
	for _, raw := range stateList {
		s := raw.(map[string]any)
		if role, ok := s["role"].(string); ok {
			byRole[role] = s["id"].(float64)
		}
	}

	item := h.call("create_item", map[string]any{
		"kind": "ticket", "teamId": h.team.ID, "title": "cap the pre-fetch buffer",
		"priority": 2, "labels": []string{"stream"},
	})
	if item["identifier"] != "SOL-1" {
		t.Fatalf("created %v", item["identifier"])
	}
	itemID := item["id"].(float64)

	moved := h.call("move_item", map[string]any{"itemId": itemID, "stateId": byRole["accepted"]})
	if moved["stateRole"] != "accepted" {
		t.Fatalf("moved to %v", moved["stateRole"])
	}
	if moved["actualStart"] == nil {
		t.Fatal("the move out of the default state did not start the clock")
	}

	h.call("add_comment", map[string]any{"itemId": itemID, "body": "starting on this"})
	looked := h.call("lookup_item", map[string]any{"identifier": "SOL-1"})
	if looked["id"] != itemID {
		t.Fatal("the permalink did not resolve")
	}

	clone := h.call("clone_item", map[string]any{"itemId": itemID})
	if relations, _ := clone["relations"].([]any); len(relations) != 0 {
		t.Fatalf("clone created automatic relations: %v", relations)
	}

	split := h.call("split_item", map[string]any{
		"itemId": itemID, "titles": []string{"cap it", "fall back to too-far-behind"},
	})
	if len(split["new"].([]any)) != 2 {
		t.Fatalf("split produced %v", split["new"])
	}

	msg := h.callErr("move_item", map[string]any{"itemId": itemID, "stateId": byRole["rejected"]})
	if !strings.Contains(msg, "reason") {
		t.Fatalf("a reasonless rejection reported %q", msg)
	}
	h.call("move_item", map[string]any{
		"itemId": itemID, "stateId": byRole["rejected"], "reason": "cancelled"})

	logPage := h.call("get_log", map[string]any{"teamId": h.team.ID, "agentOnly": true})
	events := logPage["events"].([]any)
	if len(events) == 0 {
		t.Fatal("nothing in the log is attributed to the agent")
	}
	for _, raw := range events {
		e := raw.(map[string]any)
		if e["agentName"] != "laptop" || e["actorName"] != "greg" {
			t.Fatalf("event attributed to %v / %v", e["actorName"], e["agentName"])
		}
	}
}

func TestResultsLeaveOutTeamAndUserPictures(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	const png = "data:image/png;base64,iVBORw0KGgo="
	if err := h.svc.SetTeamProfile(ctx, h.admin, h.team.ID, png, ""); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.UpdateProfile(ctx, h.admin, "", png, ""); err != nil {
		t.Fatal(err)
	}
	bucket := h.call("create_item", map[string]any{
		"kind": "bucket", "teamId": h.team.ID, "title": "v1", "icon": "flame"})
	item := h.call("create_item", map[string]any{
		"kind": "ticket", "teamId": h.team.ID, "title": "crop the logo",
		"description": "![logo](" + png + ")", "bucketId": bucket["id"]})

	text := func(name string, args map[string]any) string {
		out := h.rpc("tools/call", map[string]any{"name": name, "arguments": args}, h.token)
		result := out["result"].(map[string]any)
		if result["isError"] == true {
			t.Fatalf("%s: %s", name, textOf(result))
		}
		return textOf(result)
	}
	for name, args := range map[string]map[string]any{
		"list_teams":          {},
		"get_team":            {"teamId": h.team.ID},
		"list_users":          {},
		"get_board":           {"teamId": h.team.ID},
		"get_bucket_contents": {"bucketId": bucket["id"]},
	} {
		if strings.Contains(text(name, args), `"avatar"`) {
			t.Errorf("%s carries a picture", name)
		}
	}
	if !strings.Contains(text("get_item", map[string]any{"itemId": item["id"]}), png) {
		t.Error("get_item dropped the picture in the description")
	}
}

func TestListsKeepDescriptions(t *testing.T) {
	h := newHarness(t)
	for _, accepted := range []bool{false, true} {
		h.call("create_item", map[string]any{"kind": "ticket", "teamId": h.team.ID, "title": "Boiler",
			"accepted": accepted, "description": "Bleed the radiators first."})
	}
	bucket := h.call("create_item", map[string]any{"kind": "bucket", "teamId": h.team.ID, "title": "Heating",
		"icon": "flame", "description": "Everything about the radiators."})
	h.call("create_item", map[string]any{"kind": "ticket", "teamId": h.team.ID, "title": "Pump",
		"bucketId": bucket["id"], "description": "It feeds the radiators."})
	for name, args := range map[string]map[string]any{
		"get_board":           {"teamId": h.team.ID},
		"get_backlog":         {"teamId": h.team.ID},
		"list_items":          {},
		"list_buckets":        {"teamId": h.team.ID},
		"get_bucket_contents": {"bucketId": bucket["id"]},
	} {
		out := h.rpc("tools/call", map[string]any{"name": name, "arguments": args}, h.token)
		if text := textOf(out["result"].(map[string]any)); !strings.Contains(text, "radiators") {
			t.Errorf("%s left out the descriptions: %s", name, text)
		}
	}
}

func TestAnAgentIsBoundedByItsUsersPermissions(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	other, err := h.svc.CreateTeam(ctx, h.admin, "Terra", "TER")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.svc.RemoveMember(ctx, h.admin, other.ID, h.admin.UserID); err != nil {
		t.Fatal(err)
	}
	h.call("create_item", map[string]any{"kind": "ticket", "teamId": other.ID, "title": "as admin"})

	marta, err := h.svc.CreateUser(ctx, h.admin, "marta", "correct horse battery", "", false)
	if err != nil {
		t.Fatal(err)
	}
	issued, err := h.svc.IssueAgentToken(ctx,
		core.Actor{UserID: marta.ID, Username: marta.Username}, "marta's agent")
	if err != nil {
		t.Fatal(err)
	}
	out := h.rpc("tools/call", map[string]any{
		"name":      "create_item",
		"arguments": map[string]any{"kind": "ticket", "teamId": other.ID, "title": "as an outsider"},
	}, issued.Token)
	result := out["result"].(map[string]any)
	if result["isError"] != true || !strings.Contains(textOf(result), "forbidden") {
		t.Fatalf("an outsider's agent was allowed to write: %s", textOf(result))
	}
	out = h.rpc("tools/call", map[string]any{
		"name": "list_teams", "arguments": map[string]any{},
	}, issued.Token)
	if out["result"].(map[string]any)["isError"] == true {
		t.Fatal("an outsider's agent could not read")
	}
}

func TestToolsReadExactlyWhatTheyAdvertise(t *testing.T) {
	h := newHarness(t)
	zero := map[string]any{"integer": 0, "string": "", "boolean": false, "array": []any{}}
	for name, tl := range New(h.svc, "test").tools {
		args := map[string]any{}
		for prop, schema := range tl.Schema["properties"].(map[string]any) {
			args[prop] = zero[schema.(map[string]any)["type"].(string)]
		}
		raw, _ := json.Marshal(args)
		if _, err := tl.Call(context.Background(), core.Actor{}, raw); err != nil &&
			strings.Contains(err.Error(), "the arguments are not valid") {
			t.Errorf("%s does not read what it advertises: %v", name, err)
		}
		args["notAnArgument"] = 1
		raw, _ = json.Marshal(args)
		if _, err := tl.Call(context.Background(), core.Actor{}, raw); err == nil ||
			!strings.Contains(err.Error(), "notAnArgument") {
			t.Errorf("%s accepted an argument it does not have: %v", name, err)
		}
	}
}
