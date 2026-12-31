package core

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/33313/campfire/internal/store"
)

func TestInstanceThemeChangesAreRecorded(t *testing.T) {
	w := newWorld(t)
	theme := func(key, name, accent string) store.Theme {
		return store.Theme{Key: key, Name: name, Colors: map[string]string{"accent": accent}}
	}
	const a, b = "1111111111111111", "2222222222222222"
	for _, step := range []struct {
		scope string
		in    store.ThemeSettings
		want  [][3]string
	}{
		{"instance", store.ThemeSettings{Selected: "instance:" + a, Themes: []store.Theme{theme(a, "Sky", "#112233")}},
			[][3]string{{"theme", "campfire", "Sky"}, {"themes", "", "Sky"}}},
		{"instance", store.ThemeSettings{Selected: "instance:" + a, Themes: []store.Theme{theme(a, "Sky", "#112233")}}, nil},
		{"instance", store.ThemeSettings{Selected: "instance:" + a, Themes: []store.Theme{theme(a, "Sky", "#445566"), theme(b, "Sea", "#112233")}},
			[][3]string{{"themes", "", "Sky (colours)"}, {"themes", "", "Sea"}}},
		{"instance", store.ThemeSettings{Selected: "dracula", Themes: []store.Theme{theme(b, "Lake", "#112233")}},
			[][3]string{{"theme", "Sky", "dracula"}, {"themes", "Sea", "Lake"}, {"themes", "Sky", ""}}},
		{"personal", store.ThemeSettings{Selected: "tokyo-night"}, nil},
	} {
		w.events = nil
		if err := w.SetThemeSettings(w.ctx, w.admin, step.scope, step.in); err != nil {
			t.Fatal(err)
		}
		var got [][3]string
		for _, e := range w.events {
			got = append(got, [3]string{e.Field, e.OldValue, e.NewValue})
		}
		if !slices.Equal(got, step.want) {
			t.Errorf("%+v recorded %q, want %q", step.in, got, step.want)
		}
	}
}

func TestBuiltinThemesNameEveryColor(t *testing.T) {
	for _, theme := range builtinThemes {
		if len(theme.Colors) != len(builtinThemes[0].Colors) {
			t.Errorf("%s has %d colors, not %d", theme.Key, len(theme.Colors), len(builtinThemes[0].Colors))
		}
		for token, color := range theme.Colors {
			if !validThemeColor(token, color) {
				t.Errorf("%s: %s is %q", theme.Key, token, color)
			}
		}
	}
}

func TestBuiltinThemesKeepTextReadable(t *testing.T) {
	luminance := func(hex string) float64 {
		var r, g, b int
		if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
			t.Fatal(err)
		}
		linear := func(channel int) float64 {
			v := float64(channel) / 255
			if v <= 0.04045 {
				return v / 12.92
			}
			return math.Pow((v+0.055)/1.055, 2.4)
		}
		return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
	}
	contrast := func(a, b string) float64 {
		x, y := luminance(a)+0.05, luminance(b)+0.05
		return max(x, y) / min(x, y)
	}
	for _, theme := range builtinThemes {
		for _, token := range []string{"text", "bright", "muted", "muted-soft", "dim", "faint", "ghost", "accent", "accent-hover", "alert", "ok", "pr-merged"} {
			if got := contrast(theme.Colors[token], theme.Colors["surface"]); got < 4.5 {
				t.Errorf("%s: %s has a contrast of %.2f on a panel, below 4.5", theme.Key, token, got)
			}
		}
	}
}

func TestThePageHasTheThemeItsReaderSees(t *testing.T) {
	w := newWorld(t)
	page := func(a Actor) string {
		t.Helper()
		colors, err := w.PageColors(w.ctx, a)
		if err != nil || len(colors) != len(builtinThemes[0].Colors) {
			t.Fatalf("%d colors, %v", len(colors), err)
		}
		return colors["accent"] + " " + colors["page"]
	}
	want := func(when string, signedOut, marta, sam string) {
		t.Helper()
		if got := [3]string{page(Actor{}), page(w.marta), page(w.sam)}; got != [3]string{signedOut, marta, sam} {
			t.Errorf("%s: %q", when, got)
		}
	}
	const campfire, dracula = "#f0a84a #131110", "#bd93f9 #282a36"
	want("at first", campfire, campfire, campfire)

	sky := store.Theme{Key: "1111111111111111", Name: "Sky", Colors: map[string]string{"accent": "#112233"}}
	set := func(a Actor, scope, selected string, themes ...store.Theme) {
		t.Helper()
		if err := w.SetThemeSettings(w.ctx, a, scope, store.ThemeSettings{Selected: selected, Themes: themes}); err != nil {
			t.Fatal(err)
		}
	}
	set(w.admin, "instance", "instance:"+sky.Key, sky)
	set(w.marta, "personal", "dracula")
	want("a shared default, and one person's own", "#112233 #131110", dracula, "#112233 #131110")
	set(w.sam, "personal", "instance:"+sky.Key)
	set(w.admin, "instance", "dracula")
	want("after the theme someone chose was deleted", dracula, dracula, dracula)
	set(w.sam, "personal", "personal:"+sky.Key, sky)
	want("someone's own theme", dracula, dracula, "#112233 #131110")

	if err := store.SetThemeSettings(w.ctx, w.DB.W, 0, store.ThemeSettings{Selected: "instance:x", Themes: []store.Theme{
		{Key: "x", Colors: map[string]string{"accent": "url(https://example.com)", "z-index": "#112233"}}}}); err != nil {
		t.Fatal(err)
	}
	want("a database with a bad color", campfire, dracula, "#112233 #131110")
}

func TestThemeSettingsAreScoped(t *testing.T) {
	w := newWorld(t)
	shared := store.Theme{Key: "1111111111111111", Name: "Shared", Colors: map[string]string{"accent": "#f7bf6e"}}
	private := store.Theme{Key: "2222222222222222", Name: "Private"}
	instance := store.ThemeSettings{Selected: "instance:" + shared.Key, Themes: []store.Theme{shared}}
	requireCode(t, w.SetThemeSettings(w.ctx, w.marta, "instance", instance), CodeForbidden)
	if err := w.SetThemeSettings(w.ctx, w.admin, "instance", instance); err != nil {
		t.Fatal(err)
	}
	if err := w.SetThemeSettings(w.ctx, w.marta, "personal", store.ThemeSettings{
		Selected: instance.Selected, Themes: []store.Theme{private},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := w.Themes(w.ctx, w.marta)
	if err != nil || got.Personal.Selected != instance.Selected || len(got.Personal.Themes) != 1 {
		t.Fatalf("reader's selection and personal library: %+v, %v", got, err)
	}
	other, err := w.Themes(w.ctx, w.admin)
	if err != nil || len(other.Personal.Themes) != 0 || other.Instance.Selected != instance.Selected {
		t.Fatalf("admin's separate library and shared default: %+v, %v", other, err)
	}
	requireCode(t, w.SetThemeSettings(w.ctx, w.admin, "personal", store.ThemeSettings{
		Selected: "personal:" + private.Key,
	}), CodeInvalid)
	shared.Colors["accent"] = "url(https://example.com)"
	requireCode(t, w.SetThemeSettings(w.ctx, w.admin, "instance", instance), CodeInvalid)
}
