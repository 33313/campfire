package core

import (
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
