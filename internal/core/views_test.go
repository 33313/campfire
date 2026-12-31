package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/33313/campfire/internal/store"
)

func TestBoardAndBacklogSplitTheStateModel(t *testing.T) {
	w := newWorld(t)
	inBacklog := w.ticket(w.sol, w.marta, "waiting")
	accepted, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket,
		TeamID: w.sol.ID, Title: "agreed", Accepted: true})
	if err != nil {
		t.Fatal(err)
	}
	rejected := w.ticket(w.sol, w.marta, "not doing this")
	if _, err := w.MoveItem(w.ctx, w.marta, rejected.ID,
		w.state(w.sol, store.RoleRejected).ID, store.ReasonCancelled, ""); err != nil {
		t.Fatal(err)
	}

	board, err := w.Board(w.ctx, w.marta, w.sol.ID, Filter{}, false, 50)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, col := range board.Columns {
		if col.State.Role == store.RoleDefault || col.State.Role == store.RoleRejected {
			t.Fatalf("the board has a %q column", col.State.Role)
		}
		for _, it := range col.Items {
			seen[it.Identifier] = true
		}
	}
	if seen[inBacklog.Identifier] {
		t.Fatal("a backlog item appeared on the board")
	}
	if seen[rejected.Identifier] {
		t.Fatal("a rejected item appeared on the board")
	}
	if !seen[accepted.Identifier] {
		t.Fatal("an accepted item is missing from the board")
	}

	backlog, err := w.Backlog(w.ctx, w.marta, w.sol.ID, Filter{}, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(backlog.Items) != 1 || backlog.Items[0].Identifier != inBacklog.Identifier {
		t.Fatalf("backlog holds %+v", backlog.Items)
	}
}

func TestKindNarrowsABoard(t *testing.T) {
	w := newWorld(t)
	bucket := w.bucket(w.sol, w.marta, "Release 1.0")
	if _, err := w.MoveItem(w.ctx, w.marta, bucket.ID,
		w.state(w.sol, store.RoleAccepted).ID, "", ""); err != nil {
		t.Fatal(err)
	}
	count := func(q string) int {
		board, err := w.Board(w.ctx, w.marta, w.sol.ID, Filter{Query: q}, false, 50)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, col := range board.Columns {
			n += len(col.Items)
		}
		return n
	}
	if count("kind = ticket") != 0 {
		t.Fatal("kind = ticket showed a bucket")
	}
	if count("") != 1 {
		t.Fatal("a bucket did not show on an unfiltered board")
	}
}

func TestRankingOrdersAColumn(t *testing.T) {
	w := newWorld(t)
	a := w.ticket(w.sol, w.marta, "a")
	b := w.ticket(w.sol, w.marta, "b")
	c := w.ticket(w.sol, w.marta, "c")

	order := func() []string {
		col, err := w.Backlog(w.ctx, w.marta, w.sol.ID, Filter{}, "", 50)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range col.Items {
			out = append(out, it.Title)
		}
		return out
	}
	if got := order(); got[0] != "a" || got[2] != "c" {
		t.Fatalf("initial order %v", got)
	}
	if _, err := w.RankItem(w.ctx, w.marta, c.ID, 0, 0, a.ID); err != nil {
		t.Fatal(err)
	}
	if got := order(); got[0] != "c" || got[1] != "a" || got[2] != "b" {
		t.Fatalf("after dragging c to the top: %v", got)
	}
	if _, err := w.RankItem(w.ctx, w.marta, c.ID, 0, a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if got := order(); got[0] != "a" || got[1] != "c" || got[2] != "b" {
		t.Fatalf("after dragging c into the middle: %v", got)
	}
	_ = b
}

func TestANewOrderIsAnnouncedButNotLogged(t *testing.T) {
	w := newWorld(t)
	a := w.ticket(w.sol, w.marta, "a")
	b := w.ticket(w.sol, w.marta, "b")
	before, err := w.LatestSeq(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	w.events = nil
	ranked, err := w.RankItem(w.ctx, w.marta, b.ID, 0, 0, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.events) != 1 {
		t.Fatalf("announced %+v", w.events)
	}
	if e := w.events[0]; e.Kind != store.EvItemReordered || e.Seq != 0 || e.ItemIdentifier != b.Identifier ||
		e.TeamID != w.sol.ID || e.ItemVersion != ranked.Version {
		t.Fatalf("announced %+v", e)
	}
	if after, _ := w.LatestSeq(w.ctx); after != before {
		t.Fatal("a new order was written to the log")
	}

	w.events = nil
	if _, err := w.RankItem(w.ctx, w.marta, b.ID, w.state(w.sol, store.RoleAccepted).ID, 0, 0); err != nil {
		t.Fatal(err)
	}
	if len(w.events) != 1 || w.events[0].Kind != store.EvItemStateChanged {
		t.Fatalf("a move to another column announced %+v", w.events)
	}
}

func TestRankingCanAlsoMoveBetweenColumns(t *testing.T) {
	w := newWorld(t)
	it := w.ticket(w.sol, w.marta, "a")
	accepted := w.state(w.sol, store.RoleAccepted)
	moved, err := w.RankItem(w.ctx, w.marta, it.ID, accepted.ID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if moved.StateID != accepted.ID {
		t.Fatal("the drag across columns did not change state")
	}
	if moved.ActualStart == 0 {
		t.Fatal("a drag out of the default state did not start the clock")
	}
}

func TestBucketIndexScopes(t *testing.T) {
	w := newWorld(t)
	w.bucket(w.sol, w.marta, "Ours")
	theirs := w.bucket(w.ter, w.sam, "Theirs")
	w.bucket(w.ter, w.sam, "Unrelated")
	for range 2 {
		if _, err := w.CreateItem(w.ctx, w.marta, NewItem{TeamID: w.sol.ID, Kind: store.KindTicket, Title: "our work", BucketID: theirs.ID}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		scope string
		team  int64
		want  []string
	}{
		{ScopeParticipation, w.sol.ID, []string{"Theirs", "Ours"}},
		{ScopeOwned, w.sol.ID, []string{"Ours"}},
		{ScopeInstance, w.sol.ID, []string{"Unrelated", "Theirs", "Ours"}},
		{ScopeParticipation, 0, nil},
		{ScopeOwned, 0, nil},
	} {
		cards, _, err := w.BucketIndex(w.ctx, w.marta, tc.team, tc.scope, Filter{HideDoneBuckets: true}, "", 50)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, c := range cards {
			got = append(got, c.Title)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s for team %d: got %v, want %v", tc.scope, tc.team, got, tc.want)
		}
	}
}

func TestBucketIndexSearchesEveryBucketInScope(t *testing.T) {
	w := newWorld(t)
	lamp, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindBucket, TeamID: w.sol.ID,
		Title: "Éclairage", Description: "Every LAMP in the house"})
	if err != nil {
		t.Fatal(err)
	}
	assignee := w.marta.UserID
	if _, err := w.UpdateItem(w.ctx, w.marta, lamp.ID, ItemPatch{AssigneeID: &assignee}); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		w.bucket(w.sol, w.marta, fmt.Sprintf("Newer %d", i))
	}
	w.bucket(w.ter, w.sam, "Lamp elsewhere")
	backlog := w.state(w.sol, store.RoleDefault).Name

	for _, c := range []struct {
		name, scope string
		filter      Filter
		want        []string
	}{
		{"description", ScopeOwned, Filter{Text: " lamp "}, []string{"Éclairage"}},
		{"title in another case", ScopeOwned, Filter{Text: "éCLAIR"}, []string{"Éclairage"}},
		{"identifier", ScopeOwned, Filter{Text: strings.ToLower(lamp.Identifier)}, []string{"Éclairage"}},
		{"whole instance", ScopeInstance, Filter{Text: "lamp"}, []string{"Lamp elsewhere", "Éclairage"}},
		{"owner", ScopeOwned, Filter{Query: fmt.Sprintf("assignee = #%d", assignee)}, []string{"Éclairage"}},
		{"state and text", ScopeOwned, Filter{Text: "newer 2", Query: fmt.Sprintf("state = %q", backlog)}, []string{"Newer 2"}},
		{"nothing", ScopeOwned, Filter{Text: "lantern"}, nil},
	} {
		cards, _, err := w.BucketIndex(w.ctx, w.marta, w.sol.ID, c.scope, c.filter, "", 2)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var got []string
		for _, card := range cards {
			got = append(got, card.Title)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBucketStatesCoverEveryBucketInScope(t *testing.T) {
	w := newWorld(t)
	w.bucket(w.sol, w.marta, "Waiting")
	w.bucket(w.ter, w.sam, "Also waiting")
	done := w.bucket(w.sol, w.marta, "Finished")
	if _, err := w.MoveItem(w.ctx, w.marta, done.ID, w.state(w.sol, store.RoleFinal).ID, "", ""); err != nil {
		t.Fatal(err)
	}
	names, err := w.BucketStates(w.ctx, w.marta, w.sol.ID, ScopeInstance, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	var roles []string
	for _, n := range names {
		roles = append(roles, n.Role)
	}
	slices.Sort(roles)
	if !slices.Equal(roles, []string{store.RoleDefault, store.RoleFinal}) {
		t.Fatalf("states %+v", names)
	}
}

func TestBucketContentsHoldEveryTicket(t *testing.T) {
	w := newWorld(t)
	bucket := w.bucket(w.sol, w.marta, "Large")
	for i := range 520 {
		if _, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
			Title: fmt.Sprintf("Ticket %d", i), BucketID: bucket.ID, Labels: []string{"kept"}}); err != nil {
			t.Fatal(err)
		}
	}
	groups, err := w.BucketContents(w.ctx, w.marta, bucket.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	for _, it := range groups[0].Items {
		if !slices.Equal(it.Labels, []string{"kept"}) {
			t.Fatalf("ticket %s has labels %v", it.Identifier, it.Labels)
		}
		seen[it.ID] = true
	}
	if len(groups) != 1 || len(groups[0].Items) != 520 || len(seen) != 520 {
		t.Fatalf("%d groups, %d items, %d distinct", len(groups), len(groups[0].Items), len(seen))
	}
}

func TestBucketContentsAreGroupedByOwningTeam(t *testing.T) {
	w := newWorld(t)
	bucket := w.bucket(w.sol, w.marta, "Release 1.0")
	mine := w.ticket(w.sol, w.marta, "mine")
	theirs := w.ticket(w.ter, w.sam, "theirs")
	id := bucket.ID
	for a, it := range map[Actor]*Item{w.marta: mine, w.sam: theirs} {
		if _, err := w.UpdateItem(w.ctx, a, it.ID, ItemPatch{BucketID: &id}); err != nil {
			t.Fatal(err)
		}
	}
	groups, err := w.BucketContents(w.ctx, w.marta, bucket.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 {
		t.Fatalf("%d groups", len(groups))
	}
	for _, g := range groups {
		for _, it := range g.Items {
			if it.TeamID != g.Team.ID {
				t.Fatal("an item is grouped under the wrong team")
			}
		}
	}
}

func TestRankRetriesWhenTheMidpointIsTaken(t *testing.T) {
	w := newWorld(t)
	a := w.ticket(w.sol, w.marta, "a")
	b := w.ticket(w.sol, w.marta, "b")
	mover := w.ticket(w.sol, w.marta, "mover")

	first, _ := w.GetItem(w.ctx, w.marta, a.ID)
	second, _ := w.GetItem(w.ctx, w.marta, b.ID)
	taken, err := store.RankBetween(first.Rank, second.Rank)
	if err != nil {
		t.Fatal(err)
	}
	winner := w.ticket(w.sol, w.marta, "winner")
	if _, err := w.DB.W.Exec(`UPDATE items SET rank = ? WHERE id = ?`, taken, winner.ID); err != nil {
		t.Fatal(err)
	}

	moved, err := w.RankItem(w.ctx, w.marta, mover.ID, 0, a.ID, b.ID)
	if err != nil {
		t.Fatalf("the losing drop was refused instead of retried: %v", err)
	}
	if moved.Rank == taken {
		t.Fatal("the retry produced the rank that was already taken")
	}
	if !(moved.Rank > first.Rank && moved.Rank < second.Rank) {
		t.Fatalf("retried rank %q is not between %q and %q", moved.Rank, first.Rank, second.Rank)
	}

	col, err := w.Backlog(w.ctx, w.marta, w.sol.ID, Filter{}, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(col.Items); i++ {
		if col.Items[i].Rank <= col.Items[i-1].Rank {
			t.Fatal("the column is no longer strictly ordered")
		}
	}
}

func TestRanksStayShortHoweverItemsAreMoved(t *testing.T) {
	w := newWorld(t)
	var order []int64
	for range 12 {
		order = append(order, w.ticket(w.sol, w.marta, "t").ID)
	}
	elsewhere := w.ticket(w.ter, w.sam, "elsewhere")
	first, err := w.Backlog(w.ctx, w.marta, w.sol.ID, Filter{}, "", 5)
	if err != nil {
		t.Fatal(err)
	}

	for _, move := range []struct {
		name string
		take int
		put  func(rest []int64) int
	}{
		{"to the end", 3, func(rest []int64) int { return len(rest) }},
		{"to the start", 8, func([]int64) int { return 0 }},
		{"below the third", 11, func([]int64) int { return 3 }},
		{"above the last", 0, func(rest []int64) int { return len(rest) - 1 }},
	} {
		longest := 0
		for range 250 {
			id := order[move.take]
			rest := slices.Delete(slices.Clone(order), move.take, move.take+1)
			at := move.put(rest)
			var after, before int64
			if at > 0 {
				after = rest[at-1]
			}
			if at < len(rest) {
				before = rest[at]
			}
			moved, err := w.RankItem(w.ctx, w.marta, id, 0, after, before)
			if err != nil {
				t.Fatalf("%s: %v", move.name, err)
			}
			longest = max(longest, len(moved.Rank))
			order = slices.Insert(rest, at, id)
		}
		col, err := w.Backlog(w.ctx, w.marta, w.sol.ID, Filter{}, "", 50)
		if err != nil {
			t.Fatal(err)
		}
		for i, it := range col.Items {
			if it.ID != order[i] {
				t.Fatalf("%s: item %d of the backlog is %d, want %d", move.name, i, it.ID, order[i])
			}
		}
		if longest > store.MaxRank {
			t.Fatalf("%s: a rank grew to %d characters", move.name, longest)
		}
	}

	_, err = w.Backlog(w.ctx, w.marta, w.sol.ID, Filter{}, first.Cursor, 5)
	requireCode(t, err, CodeInvalid)
	if it, err := w.GetItem(w.ctx, w.sam, elsewhere.ID); err != nil || it.Rank != elsewhere.Rank {
		t.Fatalf("another team's rank changed: %+v %v", it, err)
	}
}

func TestRankingWithNoNeighbourLandsAtTheEnd(t *testing.T) {
	w := newWorld(t)
	a := w.ticket(w.sol, w.marta, "a")
	w.ticket(w.sol, w.marta, "b")
	if _, err := w.RankItem(w.ctx, w.marta, a.ID, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	col, err := w.Backlog(w.ctx, w.marta, w.sol.ID, Filter{}, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if last := col.Items[len(col.Items)-1].Title; last != "a" {
		t.Fatalf("a dropped past the last card sits at %q, not the end", last)
	}
}

func TestBoardHonoursAStateClauseFromAView(t *testing.T) {
	w := newWorld(t)
	accepted := w.state(w.sol, store.RoleAccepted)
	it := w.ticket(w.sol, w.marta, "moved")
	if _, err := w.RankItem(w.ctx, w.marta, it.ID, accepted.ID, 0, 0); err != nil {
		t.Fatal(err)
	}
	w.ticket(w.sol, w.marta, "stays")

	board, err := w.Board(w.ctx, w.marta, w.sol.ID, Filter{Query: fmt.Sprintf("state = #%d", accepted.ID)}, false, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, col := range board.Columns {
		if col.State.ID != accepted.ID && len(col.Items) > 0 {
			t.Fatalf("column %q ignored the view's state clause", col.State.Name)
		}
	}
}

func TestBucketProgressCountsStartedWorkSeparately(t *testing.T) {
	w := newWorld(t)
	milestone := w.bucket(w.sol, w.marta, "Winter release")

	inBacklog := w.ticket(w.sol, w.marta, "not started")
	accepted := w.ticket(w.sol, w.marta, "picked up")
	underway := w.ticket(w.sol, w.marta, "waiting on a part")
	done := w.ticket(w.sol, w.marta, "finished")
	dropped := w.ticket(w.sol, w.marta, "not doing this")
	for _, it := range []*Item{inBacklog, accepted, underway, done, dropped} {
		if _, err := w.UpdateItem(w.ctx, w.marta, it.ID,
			ItemPatch{BucketID: &milestone.ID}); err != nil {
			t.Fatal(err)
		}
	}

	intermediate, err := w.CreateWorkState(w.ctx, w.admin, w.sol.ID, "Awaiting parts", "")
	if err != nil {
		t.Fatal(err)
	}
	move := func(it *Item, stateID int64, reason string) {
		t.Helper()
		fresh, err := w.GetItem(w.ctx, w.marta, it.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.MoveItem(w.ctx, w.marta, fresh.ID, stateID, reason, ""); err != nil {
			t.Fatal(err)
		}
	}
	move(accepted, w.state(w.sol, store.RoleAccepted).ID, "")
	move(underway, intermediate.ID, "")
	move(done, w.state(w.sol, store.RoleFinal).ID, "")
	move(dropped, w.state(w.sol, store.RoleRejected).ID, store.ReasonCancelled)

	empty := w.bucket(w.sol, w.marta, "Empty")
	cards, _, err := w.BucketIndex(w.ctx, w.marta, w.sol.ID, ScopeOwned, Filter{}, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 2 || cards[0].ID != empty.ID || cards[0].Progress != (store.Progress{}) || cards[1].ID != milestone.ID {
		t.Fatalf("unexpected bucket cards: %+v", cards)
	}
	p := cards[1].Progress
	detail, err := w.GetItem(w.ctx, w.marta, milestone.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Progress == nil || *detail.Progress != p {
		t.Fatalf("bucket detail has progress %v, index has %v", detail.Progress, p)
	}
	if p.Total != 5 {
		t.Fatalf("total %d, want 5", p.Total)
	}
	if p.Done != 2 {
		t.Fatalf("done %d, want 2 (the finished one and the rejected one)", p.Done)
	}
	if p.Accepted != 2 {
		t.Fatalf("accepted %d, want 2 (the accepted one and the one in progress)", p.Accepted)
	}
}

func TestOldDoneItemsAreHiddenFromTheBoard(t *testing.T) {
	w := newWorld(t)
	now := int64(1_700_000_000_000_000)
	w.Clock = func() int64 { return now }
	done := w.state(w.sol, store.RoleFinal)
	it := w.ticket(w.sol, w.marta, "Sweep the chimney")
	if _, err := w.MoveItem(w.ctx, w.marta, it.ID, done.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	final := func(allDone bool) Column {
		board, err := w.Board(w.ctx, w.marta, w.sol.ID, Filter{}, allDone, 50)
		if err != nil {
			t.Fatal(err)
		}
		for _, col := range board.Columns {
			if col.State.ID == done.ID {
				return col
			}
		}
		t.Fatal("no final column")
		return Column{}
	}

	now += DoneFor
	if col := final(false); len(col.Items) != 1 || col.Count != 1 {
		t.Fatalf("done for exactly DoneFor: %d items, count %d", len(col.Items), col.Count)
	}
	now++
	if col := final(false); len(col.Items) != 0 || col.Count != 0 {
		t.Fatalf("done for longer than DoneFor: %d items, count %d", len(col.Items), col.Count)
	}
	if col := final(true); len(col.Items) != 1 || col.Count != 1 {
		t.Fatalf("allDone: %d items, count %d", len(col.Items), col.Count)
	}
}

func TestABoardColumnPagesInRankOrder(t *testing.T) {
	w := newWorld(t)
	now := int64(1_700_000_000_000_000)
	w.Clock = func() int64 { return now }
	done := w.state(w.sol, store.RoleFinal)
	finish := func(title string) *Item {
		t.Helper()
		it := w.ticket(w.sol, w.marta, title)
		if _, err := w.MoveItem(w.ctx, w.marta, it.ID, done.ID, "", ""); err != nil {
			t.Fatal(err)
		}
		return it
	}
	finish("old")
	now += DoneFor + 1
	for _, title := range []string{"a", "b", "c", "d", "e"} {
		finish(title)
	}

	var got []string
	cursor := ""
	for pages := 0; ; pages++ {
		col, err := w.BoardColumn(w.ctx, w.marta, w.sol.ID, done.ID, Filter{Query: "kind = ticket"}, false, cursor, 2)
		if err != nil {
			t.Fatal(err)
		}
		if col.Count != 5 {
			t.Fatalf("count %d, want 5", col.Count)
		}
		for _, it := range col.Items {
			got = append(got, it.Title)
		}
		if cursor = col.Cursor; cursor == "" || pages > 5 {
			break
		}
	}
	if strings.Join(got, "") != "abcde" {
		t.Fatalf("paged through %v", got)
	}

	if _, err := w.BoardColumn(w.ctx, w.marta, w.sol.ID, w.state(w.sol, store.RoleDefault).ID, Filter{}, false, "", 2); err == nil {
		t.Fatal("the backlog was served as a board column")
	}
	if _, err := w.BoardColumn(w.ctx, w.marta, w.sol.ID, w.state(w.ter, store.RoleFinal).ID, Filter{}, false, "", 2); err == nil {
		t.Fatal("another team's column was served")
	}
}

func TestABoardReturnsWhatWasAlreadyLoaded(t *testing.T) {
	w := newWorld(t)
	accepted := w.state(w.sol, store.RoleAccepted)
	var items []*Item
	add := func(before int64) *Item {
		t.Helper()
		it := w.ticket(w.sol, w.marta, fmt.Sprintf("card %d", len(items)))
		if _, err := w.RankItem(w.ctx, w.marta, it.ID, accepted.ID, 0, before); err != nil {
			t.Fatal(err)
		}
		return it
	}
	for range 10 {
		items = append(items, add(0))
	}
	column := func(loaded Loaded) Column {
		t.Helper()
		board, err := w.Board(w.ctx, w.marta, w.sol.ID,
			Filter{Loaded: map[int64]Loaded{accepted.ID: loaded}}, false, 2)
		if err != nil {
			t.Fatal(err)
		}
		return board.Columns[0]
	}
	last := func(col Column) int64 { return col.Items[len(col.Items)-1].ID }

	if col := column(Loaded{}); len(col.Items) != 2 || col.Cursor == "" {
		t.Fatalf("first page: %d items, cursor %q", len(col.Items), col.Cursor)
	}
	if col := column(Loaded{Count: 5, LastID: items[4].ID}); len(col.Items) != 5 || last(col) != items[4].ID {
		t.Fatalf("five loaded: %d items", len(col.Items))
	}
	add(items[0].ID)
	if col := column(Loaded{Count: 5, LastID: items[4].ID}); len(col.Items) != 6 || last(col) != items[4].ID {
		t.Fatalf("a card added on top pushed a loaded one out: %d items", len(col.Items))
	}
	if col := column(Loaded{Count: 5, LastID: items[9].ID}); len(col.Items) != 7 {
		t.Fatalf("a last card moved far down brought %d items, want one page more", len(col.Items))
	}
	if col := column(Loaded{Count: 11, LastID: items[9].ID}); len(col.Items) != 11 || col.Count != 11 {
		t.Fatalf("everything loaded: %d items of %d", len(col.Items), col.Count)
	}
}

func TestDoneBucketsAreHidden(t *testing.T) {
	w := newWorld(t)
	now := int64(1_700_000_000_000_000)
	w.Clock = func() int64 { return now }
	move := func(it *Item, role, reason string) {
		t.Helper()
		if _, err := w.MoveItem(w.ctx, w.marta, it.ID, w.state(w.sol, role).ID, reason, ""); err != nil {
			t.Fatal(err)
		}
	}
	w.bucket(w.sol, w.marta, "Open")
	move(w.bucket(w.sol, w.marta, "Done"), store.RoleFinal, "")
	move(w.bucket(w.sol, w.marta, "Dropped"), store.RoleRejected, store.ReasonCancelled)
	doing := w.bucket(w.sol, w.marta, "Doing")
	states, _ := w.ListWorkStates(w.ctx, w.marta, w.sol.ID)
	for _, st := range states {
		if st.Role == "" {
			if _, err := w.MoveItem(w.ctx, w.marta, doing.ID, st.ID, "", ""); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	move(w.ticket(w.sol, w.marta, "Shipped"), store.RoleFinal, "")

	sorted := func(out []string) string { slices.Sort(out); return strings.Join(out, ", ") }
	index := func(all bool) string {
		cards, _, err := w.BucketIndex(w.ctx, w.marta, w.sol.ID, ScopeOwned, Filter{HideDoneBuckets: !all}, "", 50)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range cards {
			out = append(out, c.Title)
		}
		return sorted(out)
	}
	listed := func() string {
		page, err := w.ListItems(w.ctx, w.marta, Filter{Query: "team = SOL", HideDoneBuckets: true}, "", 50)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range page.Items {
			out = append(out, it.Title)
		}
		return sorted(out)
	}

	if got := index(false); got != "Doing, Done, Open" {
		t.Fatalf("index, just finished: %s", got)
	}
	if got := listed(); got != "Doing, Done, Open, Shipped" {
		t.Fatalf("list, just finished: %s", got)
	}
	now += DoneFor + 1
	if got := index(false); got != "Doing, Open" {
		t.Fatalf("index, finished for longer than DoneFor: %s", got)
	}
	if got := listed(); got != "Doing, Open, Shipped" {
		t.Fatalf("list, finished for longer than DoneFor: %s", got)
	}
	if got := index(true); got != "Doing, Done, Dropped, Open" {
		t.Fatalf("index, all: %s", got)
	}
}

func TestSuggestionsRankBeforeLimiting(t *testing.T) {
	w := newWorld(t)
	first := w.ticket(w.sol, w.marta, "UI polish")
	second := w.ticket(w.sol, w.marta, "Build UI fixtures")
	third := w.ticket(w.sol, w.marta, "Build pipeline")
	var newest *Item
	for range 8 {
		it, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID, Title: "Release notes", Description: "UI"})
		if err != nil {
			t.Fatal(err)
		}
		newest = it
	}
	w.ticket(w.ter, w.sam, "UI in another team")
	hits, err := w.SuggestItems(w.ctx, w.marta, "ui", w.sol.ID)
	if err != nil || len(hits) != 6 || hits[0].ID != first.ID || hits[1].ID != second.ID || hits[2].ID != third.ID {
		t.Fatalf("suggestions %v, %v", hits, err)
	}
	if hits[3].ID != newest.ID {
		t.Fatalf("newest description match was %s, want %s", hits[3].Identifier, newest.Identifier)
	}
	hits, err = w.SuggestItems(w.ctx, w.marta, first.Identifier, 0)
	if err != nil || len(hits) == 0 || hits[0].ID != first.ID {
		t.Fatalf("identifier lookup %v, %v", hits, err)
	}
}

func TestBacklogPagesInRankOrder(t *testing.T) {
	w := newWorld(t)
	for _, title := range []string{"a", "b", "c"} {
		w.ticket(w.sol, w.marta, title)
	}
	first, err := w.Backlog(w.ctx, w.marta, w.sol.ID, Filter{}, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 2 || first.Cursor == "" || first.Count != 3 {
		t.Fatalf("first page: %d items, cursor %q, count %d", len(first.Items), first.Cursor, first.Count)
	}
	rest, err := w.Backlog(w.ctx, w.marta, w.sol.ID, Filter{}, first.Cursor, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest.Items) != 1 || rest.Items[0].Title != "c" {
		t.Fatalf("second page: %+v", rest.Items)
	}
}
