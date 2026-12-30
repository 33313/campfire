package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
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
		name := tl["name"].(string)
		if _, ok := toolHints[name]; !ok {
			t.Errorf("tool %s has no hints", name)
		}
		readOnly := strings.HasPrefix(name, "get_") || strings.HasPrefix(name, "list_") || name == "lookup_item"
		destructive := strings.HasPrefix(name, "delete_") || strings.HasPrefix(name, "remove_") ||
			strings.HasPrefix(name, "update_") || name == "bulk_edit_items"
		hint := tl["annotations"].(map[string]any)
		if hint["readOnlyHint"] != readOnly || hint["destructiveHint"] != destructive {
			t.Errorf("tool %s is marked %v", name, hint)
		}
	}
	if len(tools) != len(toolHints) {
		t.Errorf("%d tools and hints for %d", len(tools), len(toolHints))
	}
}

func TestAnAgentReadsTheLogForward(t *testing.T) {
	h := newHarness(t)
	for _, title := range []string{"one", "two", "three"} {
		h.call("create_item", map[string]any{"kind": "ticket", "teamId": h.team.ID, "title": title})
	}
	read := func(args map[string]any) (titles []string, cursor any) {
		t.Helper()
		args["teamId"] = h.team.ID
		page := h.call("get_log", args)
		for _, raw := range page["events"].([]any) {
			if e := raw.(map[string]any); e["kind"] == "item.created" {
				titles = append(titles, e["newValue"].(string))
			}
		}
		return titles, page["cursor"]
	}
	if got, _ := read(map[string]any{}); !slices.Equal(got, []string{"three", "two", "one"}) {
		t.Fatalf("the plain log lists %v", got)
	}
	if got, cursor := read(map[string]any{"after": 0}); !slices.Equal(got, []string{"one", "two", "three"}) || cursor != nil {
		t.Fatalf("the log from the start lists %v, cursor %v", got, cursor)
	}
	one := h.call("get_log", map[string]any{"itemId": 1})["events"].([]any)[0].(map[string]any)["seq"]
	got, cursor := read(map[string]any{"after": one, "limit": 1})
	if !slices.Equal(got, []string{"two"}) || cursor == nil {
		t.Fatalf("after the first item the log lists %v, cursor %v", got, cursor)
	}
	if got, _ = read(map[string]any{"after": cursor}); !slices.Equal(got, []string{"three"}) {
		t.Fatalf("from the cursor the log lists %v", got)
	}
	if msg := h.callErr("get_log", map[string]any{"teamId": h.team.ID, "after": 1, "before": 2}); !strings.Contains(msg, "not both") {
		t.Fatalf("both directions gave %q", msg)
	}
}

func TestAnAgentSeesThatThereAreMoreComments(t *testing.T) {
	h := newHarness(t)
	item := h.call("create_item", map[string]any{"kind": "ticket", "teamId": h.team.ID, "title": "long"})["id"]
	list := func(args map[string]any) (first, last, note string) {
		t.Helper()
		args["itemId"] = item
		result := h.rpc("tools/call", map[string]any{"name": "list_comments", "arguments": args}, h.token)["result"].(map[string]any)
		var comments []store.Comment
		if err := json.Unmarshal([]byte(textOf(result)), &comments); err != nil {
			t.Fatalf("list_comments answered %s: %v", textOf(result), err)
		}
		if content := result["content"].([]any); len(content) > 1 {
			note = content[1].(map[string]any)["text"].(string)
		}
		if len(comments) == 0 {
			return "", "", note
		}
		return comments[0].Body, comments[len(comments)-1].Body, note
	}
	expect := func(args map[string]any, first, last, note string) {
		t.Helper()
		f, l, n := list(args)
		if f != first || l != last || note == "" && n != "" || !strings.Contains(n, note) {
			t.Errorf("list_comments %v gave %q to %q and the note %q", args, f, l, n)
		}
	}
	say := func(from, to int) {
		for i := from; i <= to; i++ {
			h.call("add_comment", map[string]any{"itemId": item, "body": fmt.Sprint(i)})
		}
	}
	expect(map[string]any{}, "", "", "")
	say(1, 50)
	expect(map[string]any{}, "1", "50", "")
	expect(map[string]any{"newest": true}, "1", "50", "")
	say(51, 60)
	expect(map[string]any{}, "1", "50", "not shown: 10. For the ones after these, call list_comments with after: 50.")
	expect(map[string]any{"after": 50}, "51", "60", "")
	expect(map[string]any{"newest": true}, "11", "60", "not shown: 10. For the ones before these, call list_comments with before: 11.")
	expect(map[string]any{"before": 11}, "1", "10", "")
	expect(map[string]any{"newest": true, "limit": 1}, "60", "60", "not shown: 59")
	if msg := h.callErr("list_comments", map[string]any{"itemId": item, "newest": true, "after": 3}); !strings.Contains(msg, "after") {
		t.Errorf("newest and after together gave %q", msg)
	}
}

func TestAnAgentsEditCanBeRefusedAsAConflict(t *testing.T) {
	h := newHarness(t)
	item := h.call("create_item", map[string]any{"kind": "ticket", "teamId": h.team.ID, "title": "one"})
	theirs := "By hand."
	if _, err := h.svc.UpdateItem(context.Background(), h.admin, int64(item["id"].(float64)), core.ItemPatch{Description: &theirs}); err != nil {
		t.Fatal(err)
	}
	edit := map[string]any{"itemId": item["id"], "description": "By an agent.", "version": item["version"]}
	if msg := h.callErr("update_item", edit); !strings.HasPrefix(msg, "conflict") {
		t.Fatalf("an edit over a newer one gave %q", msg)
	}
	now := h.call("get_item", map[string]any{"itemId": item["id"]})
	if now["description"] != theirs {
		t.Fatalf("the refused edit left %q", now["description"])
	}
	edit["version"] = now["version"]
	h.call("update_item", edit)
	delete(edit, "version")
	if got := h.call("update_item", edit); got["description"] != "By an agent." {
		t.Fatalf("an edit without a version left %q", got["description"])
	}
}

func TestRepliesSayWhatHappened(t *testing.T) {
	h := newHarness(t)
	one := h.call("create_item", map[string]any{"kind": "ticket", "teamId": h.team.ID, "title": "a <b> & c"})
	two := h.call("create_item", map[string]any{"kind": "ticket", "teamId": h.team.ID, "title": "two"})
	bucket := h.call("create_item", map[string]any{"kind": "bucket", "teamId": h.team.ID, "title": "v1", "icon": "flame"})
	related := h.call("add_relation", map[string]any{"itemId": one["id"], "toId": two["id"], "kind": "blocks"})
	relation := related["relations"].([]any)[0].(map[string]any)["id"]
	view := h.call("create_saved_view", map[string]any{"teamId": h.team.ID, "name": "mine"})["id"]

	text := func(name string, args map[string]any) string {
		return textOf(h.rpc("tools/call", map[string]any{"name": name, "arguments": args}, h.token)["result"].(map[string]any))
	}
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"remove_relation", map[string]any{"relationId": relation}, fmt.Sprintf(`{"relationId":%v,"removed":true}`, relation)},
		{"delete_saved_view", map[string]any{"viewId": view}, fmt.Sprintf(`{"deleted":true,"viewId":%v}`, view)},
		{"bulk_edit_items", map[string]any{"itemIds": []int{99}, "field": "priority", "value": 1},
			`{"changed":[],"refused":[{"itemId":99,"reason":"not found"}]}`},
		{"get_bucket_contents", map[string]any{"bucketId": bucket["id"]}, `[]`},
		{"get_bucket_contents", map[string]any{"bucketId": 99}, "not_found: there is no bucket with that id"},
		{"get_bucket_contents", map[string]any{"bucketId": one["id"]}, "not_found: there is no bucket with that id"},
	} {
		if got := text(c.tool, c.args); got != c.want {
			t.Errorf("%s answered %s, want %s", c.tool, got, c.want)
		}
	}
	if got := text("get_item", map[string]any{"itemId": one["id"]}); !strings.Contains(got, `"title":"a <b> & c"`) {
		t.Errorf("get_item answered %s", got)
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
