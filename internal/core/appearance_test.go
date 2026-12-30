package core

import (
	"slices"
	"testing"
)

func TestAppearanceHidesFromPickersOnly(t *testing.T) {
	w := newWorld(t)
	b := w.bucket(w.sol, w.marta, "Release 1.0")

	off, hidden := "off", []string{"slate", "rose", "rose"}
	_, err := w.SetAppearance(w.ctx, w.marta, AppearancePatch{ColorMode: &off})
	requireCode(t, err, CodeForbidden)
	ap, err := w.SetAppearance(w.ctx, w.admin, AppearancePatch{ColorMode: &off, HiddenColors: &hidden})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ap.HiddenColors, []string{"rose", "slate"}) {
		t.Fatalf("hidden colours %v, want the palette's order without repeats", ap.HiddenColors)
	}
	bad := []string{"crimson"}
	_, err = w.SetAppearance(w.ctx, w.admin, AppearancePatch{HiddenColors: &bad})
	requireCode(t, err, CodeInvalid)

	rose := "rose"
	if _, err := w.UpdateItem(w.ctx, w.marta, b.ID, ItemPatch{Color: &rose}); err != nil {
		t.Fatalf("a hidden colour was refused: %v", err)
	}

	pink := "#FF88CC"
	_, err = w.UpdateItem(w.ctx, w.marta, b.ID, ItemPatch{Color: &pink})
	requireCode(t, err, CodeInvalid)

	hex := "hex"
	if _, err := w.SetAppearance(w.ctx, w.admin, AppearancePatch{ColorMode: &hex}); err != nil {
		t.Fatal(err)
	}
	got, err := w.UpdateItem(w.ctx, w.marta, b.ID, ItemPatch{Color: &pink})
	if err != nil {
		t.Fatalf("a readable hex colour was refused: %v", err)
	}
	if got.Color != "#ff88cc" {
		t.Fatalf("stored %q, want it lower-cased", got.Color)
	}
	dark := "#2a2420"
	if _, err := w.UpdateItem(w.ctx, w.marta, b.ID, ItemPatch{Color: &dark}); err != nil {
		t.Fatalf("a low-contrast hex colour was refused: %v", err)
	}
}
