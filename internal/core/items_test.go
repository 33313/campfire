package core

import (
	"strings"
	"testing"

	"github.com/33313/campfire/internal/store"
)

type world struct {
	*fixture
	sol, ter   *store.Team
	marta, sam Actor
}

func newWorld(t *testing.T) *world {
	f := newFixture(t)
	w := &world{fixture: f}
	w.marta = f.user("marta")
	w.sam = f.user("sam")
	w.sol = f.team("Solstice", "SOL", f.admin)
	w.ter = f.team("Terra", "TER", f.admin)
	f.join(w.sol, w.marta, "member")
	f.join(w.ter, w.sam, "member")
	return w
}

func (w *world) ticket(team *store.Team, a Actor, title string) *Item {
	w.t.Helper()
	it, err := w.CreateItem(w.ctx, a, NewItem{Kind: store.KindTicket, TeamID: team.ID, Title: title})
	if err != nil {
		w.t.Fatalf("create ticket: %v", err)
	}
	return it
}

func (w *world) bucket(team *store.Team, a Actor, title string) *Item {
	w.t.Helper()
	it, err := w.CreateItem(w.ctx, a, NewItem{Kind: store.KindBucket, TeamID: team.ID, Title: title})
	if err != nil {
		w.t.Fatalf("create bucket: %v", err)
	}
	return it
}

func TestOneCounterServesTicketsAndBuckets(t *testing.T) {
	w := newWorld(t)
	a := w.ticket(w.sol, w.marta, "first")
	b := w.bucket(w.sol, w.marta, "Release 1.0")
	c := w.ticket(w.sol, w.marta, "second")
	if a.Identifier != "SOL-1" || b.Identifier != "SOL-2" || c.Identifier != "SOL-3" {
		t.Fatalf("identifiers %s %s %s", a.Identifier, b.Identifier, c.Identifier)
	}
	d := w.ticket(w.ter, w.sam, "theirs")
	if d.Identifier != "TER-1" {
		t.Fatalf("second team's first item is %s", d.Identifier)
	}
}

func TestIdentifiersAreNeverReused(t *testing.T) {
	w := newWorld(t)
	first := w.ticket(w.sol, w.marta, "gone soon")
	if err := w.DeleteItem(w.ctx, w.admin, first.ID); err != nil {
		t.Fatal(err)
	}
	next := w.ticket(w.sol, w.marta, "after")
	if next.Identifier == first.Identifier {
		t.Fatalf("identifier %s was minted twice", next.Identifier)
	}
}

func TestKindRulesAreEnforced(t *testing.T) {
	w := newWorld(t)
	_, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket,
		TeamID: w.sol.ID, Title: "t", Icon: "bug"})
	requireCode(t, err, CodeInvalid)

	bucket := w.bucket(w.sol, w.marta, "Release 1.0")
	_, err = w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindBucket,
		TeamID: w.sol.ID, Title: "nested", BucketID: bucket.ID})
	requireCode(t, err, CodeInvalid)

	inner := w.bucket(w.sol, w.marta, "inner")
	id := bucket.ID
	_, err = w.UpdateItem(w.ctx, w.marta, inner.ID, ItemPatch{BucketID: &id})
	requireCode(t, err, CodeInvalid)
}

func TestBucketGetsTheDefaultIconAndOnlyKnownIcons(t *testing.T) {
	w := newWorld(t)
	b := w.bucket(w.sol, w.marta, "Release 1.0")
	if b.Icon != store.DefaultBucketIcon {
		t.Fatalf("a new bucket carries icon %q", b.Icon)
	}
	bad := "unicorn"
	_, err := w.UpdateItem(w.ctx, w.marta, b.ID, ItemPatch{Icon: &bad})
	requireCode(t, err, CodeInvalid)
}

func TestCreationEntersDefaultOrAcceptedState(t *testing.T) {
	w := newWorld(t)
	plain := w.ticket(w.sol, w.marta, "plain")
	if plain.StateRole != store.RoleDefault {
		t.Fatalf("a new ticket is in the %q state", plain.StateRole)
	}
	if plain.ActualStart != 0 {
		t.Fatal("an unaccepted ticket already has an actual start")
	}
	accepted, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket,
		TeamID: w.sol.ID, Title: "accepted", Accepted: true})
	if err != nil {
		t.Fatal(err)
	}
	if accepted.StateRole != store.RoleAccepted {
		t.Fatalf("marked as accepted, but in the %q state", accepted.StateRole)
	}
	if accepted.ActualStart == 0 {
		t.Fatal("accepting work did not start its clock")
	}
}

func TestLifecycleTimestamps(t *testing.T) {
	w := newWorld(t)
	it := w.ticket(w.sol, w.marta, "work")
	states, _ := w.ListWorkStates(w.ctx, w.marta, w.sol.ID)
	byRole := map[string]store.WorkState{}
	var intermediate []store.WorkState
	for _, st := range states {
		if st.Role == "" {
			intermediate = append(intermediate, st)
		} else {
			byRole[st.Role] = st
		}
	}

	moved, err := w.MoveItem(w.ctx, w.marta, it.ID, byRole[store.RoleAccepted].ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	start := moved.ActualStart
	if start == 0 {
		t.Fatal("the first move out of the default state did not set actual start")
	}

	moved, _ = w.MoveItem(w.ctx, w.marta, it.ID, intermediate[0].ID, "", "")
	if moved.ActualStart != start {
		t.Fatal("actual start was rewritten by a later move")
	}
	if moved.ActualEnd != 0 {
		t.Fatal("an intermediate state set actual end")
	}

	done, err := w.MoveItem(w.ctx, w.marta, it.ID, byRole[store.RoleFinal].ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if done.ActualEnd == 0 {
		t.Fatal("entering a terminal state did not set actual end")
	}
	back, _ := w.MoveItem(w.ctx, w.marta, it.ID, intermediate[0].ID, "", "")
	if back.ActualEnd != 0 {
		t.Fatal("leaving a terminal state did not clear actual end")
	}
	if back.ActualStart != start {
		t.Fatal("actual start moved on the way back")
	}
}

func TestAnyItemMovesToAnyStateAtAnyTime(t *testing.T) {
	w := newWorld(t)
	it := w.ticket(w.sol, w.marta, "work")
	states, _ := w.ListWorkStates(w.ctx, w.marta, w.sol.ID)
	for _, st := range states {
		reason := ""
		if st.Role == store.RoleRejected {
			reason = store.ReasonCancelled
		}
		if _, err := w.MoveItem(w.ctx, w.marta, it.ID, st.ID, reason, ""); err != nil {
			t.Fatalf("move to %q refused: %v", st.Name, err)
		}
	}
}

func TestRejectionNeedsAReason(t *testing.T) {
	w := newWorld(t)
	it := w.ticket(w.sol, w.marta, "work")
	rejected := w.state(w.sol, store.RoleRejected)
	_, err := w.MoveItem(w.ctx, w.marta, it.ID, rejected.ID, "", "")
	requireCode(t, err, CodeInvalid)
	_, err = w.MoveItem(w.ctx, w.marta, it.ID, rejected.ID, "because", "")
	requireCode(t, err, CodeInvalid)
	got, err := w.MoveItem(w.ctx, w.marta, it.ID, rejected.ID, store.ReasonDuplicate, "same as SOL-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.RejectReason != store.ReasonDuplicate || got.RejectNote != "same as SOL-1" {
		t.Fatalf("rejection recorded as %q / %q", got.RejectReason, got.RejectNote)
	}
}

func TestRelationsAreShownFromBothEnds(t *testing.T) {
	w := newWorld(t)
	blocker := w.ticket(w.sol, w.marta, "blocker")
	blocked := w.ticket(w.sol, w.marta, "blocked")
	if _, err := w.AddRelation(w.ctx, w.marta, blocker.ID, blocked.ID, store.RelBlocks); err != nil {
		t.Fatal(err)
	}
	from, _ := w.GetItem(w.ctx, w.marta, blocker.ID)
	if len(from.Relations) != 1 || from.Relations[0].Kind != "blocks" {
		t.Fatalf("forward end shows %+v", from.Relations)
	}
	to, _ := w.GetItem(w.ctx, w.marta, blocked.ID)
	if len(to.Relations) != 1 || to.Relations[0].Kind != "blocked_by" {
		t.Fatalf("far end shows %+v", to.Relations)
	}
	theirs := w.ticket(w.ter, w.sam, "theirs")
	bucket := w.bucket(w.sol, w.marta, "Release 1.0")
	if _, err := w.AddRelation(w.ctx, w.marta, blocker.ID, theirs.ID, store.RelRelatesTo); err != nil {
		t.Fatalf("cross-team relation refused: %v", err)
	}
	if _, err := w.AddRelation(w.ctx, w.marta, blocker.ID, bucket.ID, store.RelRelatesTo); err != nil {
		t.Fatalf("ticket-to-bucket relation refused: %v", err)
	}
}

func TestARelationIsAddedFromEitherEnd(t *testing.T) {
	w := newWorld(t)
	blocked := w.ticket(w.sol, w.marta, "blocked")
	blocker := w.ticket(w.sol, w.marta, "blocker")
	it, err := w.AddRelation(w.ctx, w.marta, blocked.ID, blocker.ID, "blocked_by")
	if err != nil {
		t.Fatal(err)
	}
	if len(it.Relations) != 1 || it.Relations[0].Kind != "blocked_by" || it.Relations[0].Outgoing {
		t.Fatalf("the item it was added from shows %+v", it.Relations)
	}
	other, _ := w.GetItem(w.ctx, w.marta, blocker.ID)
	if len(other.Relations) != 1 || other.Relations[0].Kind != store.RelBlocks {
		t.Fatalf("the far end shows %+v", other.Relations)
	}
	if _, err := w.AddRelation(w.ctx, w.marta, blocker.ID, blocked.ID, store.RelBlocks); err != nil {
		t.Fatal(err)
	}
	if other, _ = w.GetItem(w.ctx, w.marta, blocker.ID); len(other.Relations) != 1 {
		t.Fatalf("the edge was stored twice: %+v", other.Relations)
	}
	_, err = w.AddRelation(w.ctx, w.marta, blocked.ID, blocker.ID, "blocked")
	requireCode(t, err, CodeInvalid)
}

func TestChangesThatChangeNothingAreNotLogged(t *testing.T) {
	w := newWorld(t)
	one, two := w.ticket(w.sol, w.marta, "one"), w.ticket(w.sol, w.marta, "two")
	quiet := func(what string, logged int, change func() error) {
		t.Helper()
		w.events = nil
		if err := change(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if len(w.events) != logged {
			t.Errorf("%s logged %d events, want %d: %+v", what, len(w.events), logged, w.events)
		}
	}
	relate := func(from, to int64) func() error {
		return func() error {
			it, err := w.AddRelation(w.ctx, w.marta, from, to, store.RelRelatesTo)
			if err == nil && len(it.Relations) != 1 {
				t.Errorf("one link shows as %+v", it.Relations)
			}
			return err
		}
	}
	quiet("relating two items", 1, relate(one.ID, two.ID))
	quiet("relating them again", 0, relate(one.ID, two.ID))
	quiet("relating them from the other end", 0, relate(two.ID, one.ID))

	add := func(id int64) func() error {
		return func() error { _, err := w.AddLabel(w.ctx, w.marta, id, "Garden"); return err }
	}
	remove := func(id int64) func() error {
		return func() error { _, err := w.RemoveLabel(w.ctx, w.marta, id, "garden"); return err }
	}
	quiet("adding a label", 1, add(one.ID))
	quiet("adding it again", 0, add(one.ID))
	quiet("removing it from an item without it", 0, remove(two.ID))
	quiet("removing it", 1, remove(one.ID))

	archive := func(archived bool) func() error {
		return func() error { return w.ArchiveTeam(w.ctx, w.admin, w.ter.ID, archived) }
	}
	quiet("restoring an active team", 0, archive(false))
	quiet("archiving it", 1, archive(true))
	quiet("archiving it again", 0, archive(true))
	admin := func() error { return w.SetUserAdmin(w.ctx, w.admin, w.sam.UserID, true) }
	quiet("making an administrator", 1, admin)
	quiet("making the same user an administrator", 0, admin)

	w.events = nil
	requireCode(t, w.ArchiveTeam(w.ctx, w.admin, 999, true), CodeNotFound)
	requireCode(t, w.SetUserAdmin(w.ctx, w.admin, 999, true), CodeNotFound)
	if len(w.events) != 0 {
		t.Errorf("a missing team or user logged %+v", w.events)
	}
}

func TestAnItemIsCreatedWithItsRelations(t *testing.T) {
	w := newWorld(t)
	dup := w.ticket(w.sol, w.marta, "the first report")
	follow := w.ticket(w.sol, w.marta, "earlier work")
	it, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
		Title: "the second report", Relations: []NewRelation{
			{Kind: store.RelDuplicates, ToID: dup.ID}, {Kind: "followed_up_by", ToID: follow.ID}}})
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[int64]string{}
	for _, r := range it.Relations {
		kinds[r.ItemID] = r.Kind
	}
	if kinds[dup.ID] != store.RelDuplicates || kinds[follow.ID] != "followed_up_by" {
		t.Fatalf("created with %+v", it.Relations)
	}

	_, err = w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
		Title: "orphan", Relations: []NewRelation{{Kind: store.RelRelatesTo, ToID: 9999}}})
	requireCode(t, err, CodeInvalid)
	_, err = w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
		Title: "odd", Relations: []NewRelation{{Kind: "mentions", ToID: dup.ID}}})
	requireCode(t, err, CodeInvalid)
	if page, err := w.ListItems(w.ctx, w.marta, Filter{Query: "text ~ orphan"}, "", 10); err != nil || len(page.Items) != 0 {
		t.Fatal("a refused create left its item behind")
	}
}

func TestBucketMembershipFollowsTicketEditPermission(t *testing.T) {
	w := newWorld(t)
	solTicket := w.ticket(w.sol, w.marta, "ours")
	terBucket := w.bucket(w.ter, w.sam, "Release 1.0")

	id := terBucket.ID
	if _, err := w.UpdateItem(w.ctx, w.marta, solTicket.ID, ItemPatch{BucketID: &id}); err != nil {
		t.Fatalf("cross-team bucket membership refused: %v", err)
	}
	zero := int64(0)
	_, err := w.UpdateItem(w.ctx, w.sam, solTicket.ID, ItemPatch{BucketID: &zero})
	requireCode(t, err, CodeForbidden)
}

func TestBucketOwnerAdminMayOnlyRemove(t *testing.T) {
	w := newWorld(t)
	w.join(w.ter, w.sam, "admin")
	solTicket := w.ticket(w.sol, w.marta, "ours")
	terBucket := w.bucket(w.ter, w.sam, "Release 1.0")
	id := terBucket.ID
	if _, err := w.UpdateItem(w.ctx, w.marta, solTicket.ID, ItemPatch{BucketID: &id}); err != nil {
		t.Fatal(err)
	}

	zero := int64(0)
	got, err := w.UpdateItem(w.ctx, w.sam, solTicket.ID, ItemPatch{BucketID: &zero})
	if err != nil {
		t.Fatalf("the bucket owner's administrator could not remove the ticket: %v", err)
	}
	if got.BucketID != 0 {
		t.Fatal("the ticket is still in the bucket")
	}
	page, err := w.Log(w.ctx, w.sam, store.EventFilter{ItemID: solTicket.ID}, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	var logged bool
	for _, e := range page.Events {
		if e.Field == "bucket" && e.ActorID == w.sam.UserID {
			logged = true
		}
	}
	if !logged {
		t.Fatal("the removal wrote no event on the ticket")
	}

	title := "renamed by an outsider"
	_, err = w.UpdateItem(w.ctx, w.sam, solTicket.ID, ItemPatch{Title: &title})
	requireCode(t, err, CodeForbidden)
	_, err = w.UpdateItem(w.ctx, w.sam, solTicket.ID, ItemPatch{BucketID: &id})
	requireCode(t, err, CodeForbidden)
}

func TestReassignedBucketKeepsItsIdentifier(t *testing.T) {
	w := newWorld(t)
	bucket := w.bucket(w.sol, w.marta, "Release 1.0")
	before := bucket.Identifier

	_, err := w.ReassignBucket(w.ctx, w.marta, bucket.ID, w.ter.ID)
	requireCode(t, err, CodeForbidden)

	moved, err := w.ReassignBucket(w.ctx, w.admin, bucket.ID, w.ter.ID)
	if err != nil {
		t.Fatal(err)
	}
	if moved.Identifier != before {
		t.Fatalf("identifier changed from %s to %s", before, moved.Identifier)
	}
	if moved.TeamID != w.ter.ID {
		t.Fatal("the bucket did not change owner")
	}
	cards, _, err := w.BucketIndex(w.ctx, w.sam, w.ter.ID, ScopeOwned, Filter{HideDoneBuckets: true}, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 1 || cards[0].Identifier != before {
		t.Fatalf("TERRA's owned buckets are %+v", cards)
	}
}

func TestATicketsTeamCannotChange(t *testing.T) {
	w := newWorld(t)
	it := w.ticket(w.sol, w.marta, "stays put")
	_, err := w.ReassignBucket(w.ctx, w.admin, it.ID, w.ter.ID)
	requireCode(t, err, CodeInvalid)
}

func TestEditingRequiresMembershipOfTheOwningTeam(t *testing.T) {
	w := newWorld(t)
	it := w.ticket(w.sol, w.marta, "ours")
	title := "theirs now"
	_, err := w.UpdateItem(w.ctx, w.sam, it.ID, ItemPatch{Title: &title})
	requireCode(t, err, CodeForbidden)
	if _, err := w.GetItem(w.ctx, w.sam, it.ID); err != nil {
		t.Fatalf("reading another team's item was refused: %v", err)
	}
}

func TestAnyoneMayCommentAnywhere(t *testing.T) {
	w := newWorld(t)
	it := w.ticket(w.sol, w.marta, "ours")
	c, err := w.AddComment(w.ctx, w.sam, it.ID, "a thought from outside the team")
	if err != nil {
		t.Fatalf("an outsider could not comment: %v", err)
	}
	if _, err := w.UpdateComment(w.ctx, w.marta, c.ID, "rewritten"); err == nil {
		t.Fatal("someone else's comment was rewritten")
	}
}

func TestConcurrentEditIsRefusedOnAStaleVersion(t *testing.T) {
	w := newWorld(t)
	it := w.ticket(w.sol, w.marta, "work")
	first := "first edit"
	if _, err := w.UpdateItem(w.ctx, w.marta, it.ID, ItemPatch{Title: &first, Version: it.Version}); err != nil {
		t.Fatal(err)
	}
	second := "second edit from a stale view"
	_, err := w.UpdateItem(w.ctx, w.marta, it.ID, ItemPatch{Title: &second, Version: it.Version})
	requireCode(t, err, CodeConflict)
}

func TestTitleIsRequiredAndBounded(t *testing.T) {
	w := newWorld(t)
	_, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID, Title: "   "})
	requireCode(t, err, CodeInvalid)
	_, err = w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
		Title: strings.Repeat("x", maxTitle+1)})
	requireCode(t, err, CodeInvalid)
}

func TestAPlannedEndIsADayThatExists(t *testing.T) {
	w := newWorld(t)
	it := w.ticket(w.sol, w.marta, "Fit the boiler")
	for day, exists := range map[string]bool{
		"2026-09-30": true, "2028-02-29": true, "": true,
		"2026-99-99": false, "2026-02-29": false, "2026-9-30": false, "tomorrow": false,
	} {
		_, updated := w.UpdateItem(w.ctx, w.marta, it.ID, ItemPatch{PlannedEnd: &day})
		_, created := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
			Title: "Another", PlannedEnd: day})
		if (updated == nil) != exists || (created == nil) != exists {
			t.Errorf("planned end %q: update %v, create %v", day, updated, created)
		}
	}
}

func TestCreateWithAssigneeAndLabels(t *testing.T) {
	w := newWorld(t)
	it, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
		Title: "Replace the boiler", AssigneeID: w.sam.UserID, Labels: []string{"heating", "capex"}})
	if err != nil {
		t.Fatal(err)
	}
	if it.AssigneeID != w.sam.UserID || it.AssigneeName != "sam" {
		t.Fatalf("assignee %d/%q, want sam", it.AssigneeID, it.AssigneeName)
	}
	if len(it.Labels) != 2 {
		t.Fatalf("labels %v, want two", it.Labels)
	}
	_, err = w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
		Title: "Nobody", AssigneeID: 9999})
	requireCode(t, err, CodeNotFound)
}

func TestBucketColourIsFixedAndBucketsOnly(t *testing.T) {
	w := newWorld(t)
	b, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindBucket, TeamID: w.sol.ID,
		Title: "Winter readiness", Icon: "flag", Color: "rust"})
	if err != nil {
		t.Fatal(err)
	}
	if b.Color != "rust" {
		t.Fatalf("colour %q, want rust", b.Color)
	}
	tk, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
		Title: "Bleed the radiators", BucketID: b.ID})
	if err != nil {
		t.Fatal(err)
	}
	if tk.BucketColor != "rust" || tk.Color != "" {
		t.Fatalf("ticket colour %q, bucket colour %q", tk.Color, tk.BucketColor)
	}

	_, err = w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
		Title: "Coloured ticket", Color: "rust"})
	requireCode(t, err, CodeInvalid)
	_, err = w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindBucket, TeamID: w.sol.ID,
		Title: "Chartreuse", Color: "chartreuse"})
	requireCode(t, err, CodeInvalid)

	clear := ""
	after, err := w.UpdateItem(w.ctx, w.marta, b.ID, ItemPatch{Color: &clear})
	if err != nil {
		t.Fatal(err)
	}
	if after.Color != "" {
		t.Fatalf("colour %q after clearing", after.Color)
	}
}
