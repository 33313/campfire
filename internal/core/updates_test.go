package core

import "testing"

// The configuration file's deprecated updates.automatic decides until an
// administrator sets automatic updates, and only then (DEV-172).
func TestAutomaticUpdatesFollowTheConfigUntilSet(t *testing.T) {
	w := newWorld(t)
	w.AutomaticUpdatesDefault = true
	if on, err := w.AutomaticUpdates(w.ctx); err != nil || !on {
		t.Fatalf("unset: %v, %v; want the configuration's on", on, err)
	}
	requireCode(t, w.SetAutomaticUpdates(w.ctx, w.marta, false), CodeForbidden)
	if err := w.SetAutomaticUpdates(w.ctx, w.admin, false); err != nil {
		t.Fatal(err)
	}
	if on, err := w.AutomaticUpdates(w.ctx); err != nil || on {
		t.Fatalf("set off: %v, %v; want off over the configuration's on", on, err)
	}
}
