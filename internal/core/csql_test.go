package core

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/33313/campfire/internal/csql"
	"github.com/33313/campfire/internal/store"
)

func TestQueriesComposeWithAndOrNot(t *testing.T) {
	w := newWorld(t)
	mk := func(title string, in NewItem) {
		in.Kind, in.TeamID, in.Title = store.KindTicket, w.sol.ID, title
		if _, err := w.CreateItem(w.ctx, w.marta, in); err != nil {
			t.Fatal(err)
		}
	}
	roses := w.bucket(w.sol, w.marta, "Róże")
	mk("pruning", NewItem{AssigneeID: w.marta.UserID, Priority: 1, Labels: []string{"garden"}, BucketID: roses.ID})
	mk("watering", NewItem{AssigneeID: w.marta.UserID, Priority: 3})
	mk("compost", NewItem{Priority: 2, Labels: []string{"garden", "soil"}, Description: "Turn the heap"})
	mk("fence", NewItem{Priority: 4})

	titles := func(q string) []string {
		t.Helper()
		page, err := w.ListItems(w.ctx, w.marta, Filter{Query: "kind = ticket and (" + q + ")"}, "", 50)
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		var out []string
		for _, it := range page.Items {
			out = append(out, it.Title)
		}
		slices.Sort(out)
		return out
	}
	for q, want := range map[string][]string{
		"assignee = marta":                                       {"pruning", "watering"},
		"assignee = me and label = garden":                       {"pruning"},
		"assignee = marta or label = soil":                       {"compost", "pruning", "watering"},
		"not label = garden":                                     {"fence", "watering"},
		"label = garden and not (bucket = RÓŻE or priority = 1)": {"compost"},
		"assignee != marta":                                      {"compost", "fence"},
		"assignee = none and label = none":                       {"fence"},
		"priority <= P2":                                         {"compost", "pruning"},
		"label in (soil) or bucket != none":                      {"compost", "pruning"},
		`text ~ heap or text ~ "PRUN"`:                           {"compost", "pruning"},
		"label not in (garden, soil) and priority > 3":           {"fence"},
		"kind != bucket and priority = 4":                        {"fence"},
	} {
		if got := titles(q); !slices.Equal(got, want) {
			t.Errorf("%q matched %v, want %v", q, got, want)
		}
	}
	other := w.bucket(w.ter, w.sam, "róże")
	_, err := w.ListItems(w.ctx, w.marta, Filter{Query: `bucket = "Róże"`}, "", 50)
	if err == nil || !strings.Contains(err.Error(), roses.Identifier) || !strings.Contains(err.Error(), other.Identifier) {
		t.Fatalf("ambiguous bucket title: %v", err)
	}
}

func TestTextFiltersAndSuggestionsMatchTheSameItems(t *testing.T) {
	w := newWorld(t)
	inTitle := func(title string) int64 { return w.ticket(w.sol, w.marta, title).ID }
	turtle, street, percent := inTitle("Żółw w ogrodzie"), inTitle("ΟΔΟΣ"), inTitle("100% done_ish")
	described, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
		Title: "Garden", Description: "Nakarmić ŻÓŁWIA"})
	if err != nil {
		t.Fatal(err)
	}
	for phrase, want := range map[string][]int64{
		"żółw": {turtle, described.ID}, "ŻÓŁW": {turtle, described.ID}, "zolw": nil,
		"οδος": {street}, "Οδοσ": {street},
		"100%": {percent}, "e_i": {percent}, "100_": nil, `\`: nil,
	} {
		page, err := w.ListItems(w.ctx, w.marta, Filter{Query: "text ~ " + csql.Quote(phrase)}, "", 50)
		if err != nil {
			t.Fatalf("%q: %v", phrase, err)
		}
		suggested, err := w.SuggestItems(w.ctx, w.marta, phrase, w.sol.ID)
		if err != nil {
			t.Fatalf("%q: %v", phrase, err)
		}
		ids := func(items []store.Item) (out []int64) {
			for _, it := range items {
				out = append(out, it.ID)
			}
			slices.Sort(out)
			return out
		}
		if filtered, offered := ids(page.Items), ids(suggested); !slices.Equal(filtered, want) || !slices.Equal(offered, want) {
			t.Errorf("%q: the filter found %v and suggestions %v, want %v", phrase, filtered, offered, want)
		}
		except, err := w.ListItems(w.ctx, w.marta, Filter{Query: "text !~ " + csql.Quote(phrase)}, "", 50)
		if err != nil || except.Total != 4-len(want) {
			t.Errorf("%q: !~ found %d items, %v", phrase, except.Total, err)
		}
	}
}

func TestTheLongestFiltersRun(t *testing.T) {
	w := newWorld(t)
	w.ticket(w.sol, w.marta, "Prune the roses")
	level := "not (" + strings.Repeat("priority = 3 and label != none or ", 9)
	deep := strings.Repeat(level, csql.MaxDepth/2) + "priority = 1" + strings.Repeat(")", csql.MaxDepth/2)
	for name, q := range map[string]string{
		"and":  strings.Repeat("text !~ boiler and ", csql.MaxConditions-1) + "priority = 3",
		"or":   strings.Repeat("label = none or ", csql.MaxConditions-1) + "priority = 1",
		"list": "priority in (" + strings.Repeat("1, ", csql.MaxConditions-1) + "3)",
		"deep": deep,
	} {
		if _, err := w.ListItems(w.ctx, w.marta, Filter{Query: q}, "", 50); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		_, err := w.ListItems(w.ctx, w.marta, Filter{Query: q + " and " + q}, "", 50)
		if name != "deep" {
			requireCode(t, err, CodeInvalid)
		}
	}

	long := strings.Repeat("priority = 3 and ", csql.MaxConditions-1) + "priority = 3"
	view, err := w.CreateSavedView(w.ctx, w.marta, ViewInput{TeamID: w.sol.ID, Name: "Long", Query: long})
	if err != nil {
		t.Fatal(err)
	}
	with := func(views int) error {
		_, err := w.ListItems(w.ctx, w.marta, Filter{Query: "priority = 3", ViewIDs: slices.Repeat([]int64{view.ID}, views)}, "", 50)
		return err
	}
	if err := with(4); err != nil {
		t.Fatalf("four long views: %v", err)
	}
	requireCode(t, with(5), CodeInvalid)
}

func TestDaysAreReadInTheReadersZone(t *testing.T) {
	w := newWorld(t)
	at := func(s string) {
		tm, _ := time.Parse(time.RFC3339, s)
		w.Clock = func() int64 { return tm.UnixMicro() }
	}
	mk := func(title, due string) {
		if _, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
			Title: title, PlannedEnd: due}); err != nil {
			t.Fatal(err)
		}
	}
	at("2026-09-20T10:00:00Z")
	mk("old", "")
	at("2026-09-30T23:30:00Z")
	mk("late", "2026-09-29")
	at("2026-10-01T12:00:00Z")
	mk("fresh", "2026-10-03")

	titles := func(q, tz string) []string {
		t.Helper()
		page, err := w.ListItems(w.ctx, w.marta, Filter{Query: "kind = ticket and (" + q + ")", TZ: tz}, "", 50)
		if err != nil {
			t.Fatalf("%q in %q: %v", q, tz, err)
		}
		var out []string
		for _, it := range page.Items {
			out = append(out, it.Title)
		}
		slices.Sort(out)
		return out
	}
	for _, tc := range []struct {
		q, tz string
		want  []string
	}{
		{"created = today", "", []string{"fresh"}},
		{"created = today", "Europe/Warsaw", []string{"fresh", "late"}},
		{"created >= -7d", "", []string{"fresh", "late"}},
		{"created < 2026-09-21 or due = none", "", []string{"old"}},
		{"due < today", "", []string{"late"}},
		{"due >= today and due <= +2d", "", []string{"fresh"}},
		{"not due > 2026-09-29", "", []string{"late", "old"}},
		{"completed = none and started = none", "", []string{"fresh", "late", "old"}},
	} {
		if got := titles(tc.q, tc.tz); !slices.Equal(got, tc.want) {
			t.Errorf("%q in %q matched %v, want %v", tc.q, tc.tz, got, tc.want)
		}
	}
	_, err := w.ListItems(w.ctx, w.marta, Filter{Query: "created = today", TZ: "Mars/Olympus"}, "", 50)
	requireCode(t, err, CodeInvalid)
}

func TestFilterAndSavedViewShareTheSameDay(t *testing.T) {
	w := newWorld(t)
	view, err := w.CreateSavedView(w.ctx, w.marta, ViewInput{TeamID: w.sol.ID, Name: "Today", Query: "created = today"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 30, 23, 59, 59, 0, time.UTC)
	w.Clock = func() int64 { return now.UnixMicro() }
	ticket := w.ticket(w.sol, w.marta, "Before midnight")
	w.Clock = func() int64 {
		at := now
		now = now.Add(time.Second)
		return at.UnixMicro()
	}
	page, err := w.ListItems(w.ctx, w.marta, Filter{Query: "created = today", ViewIDs: []int64{view.ID}}, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != ticket.ID {
		t.Fatalf("expected the ticket created before midnight, got %v", page.Items)
	}
}

func TestReservedWordsAreNoOnesName(t *testing.T) {
	w := newWorld(t)
	it := w.ticket(w.sol, w.marta, "named")
	states, _ := w.ListWorkStates(w.ctx, w.marta, w.sol.ID)
	for _, word := range []string{"me", "None", "TODAY", "and", " or ", "not", "in"} {
		_, err := w.CreateUser(w.ctx, w.admin, word, "a long enough password", "", false)
		requireCode(t, err, CodeInvalid)
		_, err = w.AddLabel(w.ctx, w.marta, it.ID, word)
		requireCode(t, err, CodeInvalid)
		_, err = w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
			Title: "labelled", Labels: []string{word}})
		requireCode(t, err, CodeInvalid)
		_, err = w.CreateTeam(w.ctx, w.admin, word, "ZQX")
		requireCode(t, err, CodeInvalid)
		requireCode(t, w.RenameTeam(w.ctx, w.admin, w.sol.ID, word), CodeInvalid)
		_, err = w.CreateWorkState(w.ctx, w.admin, w.sol.ID, word, "")
		requireCode(t, err, CodeInvalid)
		requireCode(t, w.UpdateWorkState(w.ctx, w.admin, states[0].ID, word, "", 0), CodeInvalid)
	}
	_, err := w.CreateTeam(w.ctx, w.admin, "Mirror", "ME")
	requireCode(t, err, CodeInvalid)
	if _, err := w.AddLabel(w.ctx, w.marta, it.ID, "none-yet"); err != nil {
		t.Fatal(err)
	}
}
