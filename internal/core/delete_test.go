package core

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/33313/campfire/internal/store"
)

func TestDeletingABucketKeepsItsTickets(t *testing.T) {
	w := newWorld(t)
	doomed := w.bucket(w.sol, w.marta, "Release 1.0")
	kept := w.bucket(w.sol, w.marta, "Release 2.0")
	in := func(team *store.Team, a Actor, title string, bucket *Item) *Item {
		t.Helper()
		it, err := w.CreateItem(w.ctx, a, NewItem{Kind: store.KindTicket, TeamID: team.ID,
			Title: title, BucketID: bucket.ID})
		if err != nil {
			t.Fatal(err)
		}
		return it
	}
	ours := in(w.sol, w.marta, "ours", doomed)
	theirs := in(w.ter, w.sam, "theirs", doomed)
	done := in(w.sol, w.marta, "done", doomed)
	done, err := w.MoveItem(w.ctx, w.marta, done.ID, w.state(w.sol, store.RoleFinal).ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	elsewhere := in(w.sol, w.marta, "elsewhere", kept)

	if items, teams, err := w.ItemImpact(w.ctx, w.admin, doomed.ID); err != nil || items != 3 || teams != 2 {
		t.Fatalf("impact %d tickets, %d teams, %v", items, teams, err)
	}
	requireCode(t, w.DeleteItem(w.ctx, w.marta, doomed.ID), CodeForbidden)
	w.events = nil
	if err := w.DeleteItem(w.ctx, w.admin, doomed.ID); err != nil {
		t.Fatal(err)
	}

	_, err = w.GetItem(w.ctx, w.admin, doomed.ID)
	requireCode(t, err, CodeNotFound)
	for _, before := range []*Item{ours, theirs, done} {
		after, err := w.GetItem(w.ctx, w.marta, before.ID)
		if err != nil {
			t.Fatal(err)
		}
		if after.BucketID != 0 || after.BucketIdentifier != "" {
			t.Fatalf("%s is still in bucket %d", after.Identifier, after.BucketID)
		}
		if after.StateID != before.StateID || after.Rank != before.Rank || after.ActualEnd != before.ActualEnd {
			t.Fatalf("%s moved: %+v", after.Identifier, after.Item)
		}
		if after.Version != before.Version+1 {
			t.Fatalf("%s went from version %d to %d", after.Identifier, before.Version, after.Version)
		}
		page, err := w.Log(w.ctx, w.marta, store.EventFilter{ItemID: before.ID}, 0, 1)
		if err != nil {
			t.Fatal(err)
		}
		e := page.Events[0]
		if e.Field != "bucket" || e.OldValue != doomed.Identifier+" Release 1.0" || e.NewValue != "0" ||
			e.ActorID != w.admin.UserID || e.TeamID != before.TeamID {
			t.Fatalf("%s recorded %+v", before.Identifier, e)
		}
		if !slices.ContainsFunc(w.events, func(e store.Event) bool { return e.ItemIdentifier == before.Identifier }) {
			t.Fatalf("nobody was told that %s changed", before.Identifier)
		}
	}
	if after, err := w.GetItem(w.ctx, w.marta, elsewhere.ID); err != nil || after.BucketID != kept.ID ||
		after.Version != elsewhere.Version {
		t.Fatalf("a ticket in another bucket changed: %+v %v", after, err)
	}
}

func TestDeletingAnItemRemovesItsRelations(t *testing.T) {
	w := newWorld(t)
	doomed := w.ticket(w.sol, w.marta, "doomed")
	blocked := w.ticket(w.sol, w.marta, "blocked")
	source := w.ticket(w.ter, w.sam, "source")
	for _, r := range []struct {
		from, to *Item
		kind     string
	}{{doomed, blocked, store.RelBlocks}, {source, doomed, store.RelFollowsUp}, {source, blocked, store.RelRelatesTo}} {
		if _, err := w.AddRelation(w.ctx, w.admin, r.from.ID, r.to.ID, r.kind); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.DeleteItem(w.ctx, w.admin, doomed.ID); err != nil {
		t.Fatal(err)
	}
	for it, other := range map[*Item]*Item{blocked: source, source: blocked} {
		after, err := w.GetItem(w.ctx, w.marta, it.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(after.Relations) != 1 || after.Relations[0].ItemID != other.ID {
			t.Fatalf("%s relations %+v", after.Identifier, after.Relations)
		}
	}
}

func TestDeletingAnItemKeepsItsFilesForOtherItems(t *testing.T) {
	w := newWorld(t)
	edit := &MediaEdit{Uploads: []Upload{{Key: "/pending/1", Name: "demo.png"}}}
	owner, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
		Title: "owner", Description: "![demo](/pending/1)", Media: edit})
	if err != nil {
		t.Fatal(err)
	}
	data := "\x89PNG\r\n\x1a\ndemo"
	if err := w.UploadMedia(w.ctx, w.marta, edit.Uploads[0].ID, strings.NewReader(data), 1<<20, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID,
		Title: "other", Description: owner.Description}); err != nil {
		t.Fatal(err)
	}
	if err := w.DeleteItem(w.ctx, w.admin, owner.ID); err != nil {
		t.Fatal(err)
	}
	media, err := w.ReadMedia(w.ctx, w.marta, owner.Identifier, "demo.png")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(media.Reader); err != nil || string(got) != data {
		t.Fatalf("read %q, %v", got, err)
	}
}
