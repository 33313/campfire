package core

import (
	"fmt"
	"slices"
	"testing"

	"github.com/33313/campfire/internal/store"
)

func TestTheNewestCommentsComeFirstAndOlderOnesFollow(t *testing.T) {
	w := newWorld(t)
	it := w.ticket(w.sol, w.marta, "busy")
	other := w.ticket(w.sol, w.marta, "quiet")
	var ids []int64
	for i := range 250 {
		c, err := w.AddComment(w.ctx, w.marta, it.ID, fmt.Sprintf("comment %d", i))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
		if i%50 == 0 {
			if _, err := w.AddComment(w.ctx, w.marta, other.ID, "elsewhere"); err != nil {
				t.Fatal(err)
			}
		}
	}
	read := func(win Window, total int, want []int64) {
		t.Helper()
		page, err := w.RecentComments(w.ctx, w.sam, it.ID, win)
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, c := range page.Entries {
			got = append(got, c.ID)
		}
		if page.Total != total || !slices.Equal(got, want) {
			t.Fatalf("%+v: total %d and comments %v, want %d and %v", win, page.Total, got, total, want)
		}
	}
	read(Window{Limit: 100}, 250, ids[150:])
	read(Window{Limit: 100, Before: ids[150]}, 250, ids[50:150])
	read(Window{Limit: 100, Before: ids[50]}, 250, ids[:50])
	read(Window{Limit: 100, From: ids[10]}, 250, ids[10:])

	if err := w.DeleteComment(w.ctx, w.marta, ids[10]); err != nil {
		t.Fatal(err)
	}
	read(Window{Limit: 100, From: ids[10]}, 249, ids[11:])

	for _, id := range ids[200:] {
		if err := w.DeleteComment(w.ctx, w.marta, id); err != nil {
			t.Fatal(err)
		}
	}
	read(Window{Limit: 100, From: ids[200]}, 199, ids[100:200])
}

func TestItemHistoryCountsOnlyItsOwnEntries(t *testing.T) {
	w := newWorld(t)
	it := w.ticket(w.sol, w.marta, "busy")
	w.ticket(w.sol, w.marta, "quiet")
	for i := range 120 {
		if _, err := w.AddComment(w.ctx, w.marta, it.ID, fmt.Sprintf("comment %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	all, err := w.Log(w.ctx, w.marta, store.EventFilter{ItemID: it.ID}, 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	first, err := w.ItemHistory(w.ctx, w.sam, it.ID, Window{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	rest, err := w.ItemHistory(w.ctx, w.sam, it.ID, Window{Limit: 100, Before: first.Entries[99].Seq})
	if err != nil {
		t.Fatal(err)
	}
	if got := append(first.Entries, rest.Entries...); first.Total != len(all.Events) || !slices.Equal(got, all.Events) {
		t.Fatalf("total %d and %d entries, want %d", first.Total, len(got), len(all.Events))
	}
}
