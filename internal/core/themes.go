package core

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/33313/campfire/internal/store"
)

var themeKey = regexp.MustCompile(`^[0-9a-f]{16}$`)
var themeColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var themeTokens = strings.Fields("page sunk surface bar border border-strong rule-faint text bright muted muted-soft dim faint ghost accent accent-hover alert ok pr-merged on-accent")
var builtinThemes = []string{"campfire", "dracula", "tokyo-night"}

type Themes struct {
	Instance store.ThemeSettings `json:"instance"`
	Personal store.ThemeSettings `json:"personal"`
}

func (s *Service) Themes(ctx context.Context, a Actor) (out Themes, err error) {
	if err = requireUser(a); err != nil {
		return out, err
	}
	out.Instance, err = store.GetThemeSettings(ctx, s.DB.R, 0)
	if err == nil {
		out.Personal, err = store.GetThemeSettings(ctx, s.DB.R, a.UserID)
	}
	return out, err
}

func (s *Service) InstanceTheme(ctx context.Context) (store.ThemeSettings, error) {
	v, err := store.GetThemeSettings(ctx, s.DB.R, 0)
	v.Themes = slices.DeleteFunc(v.Themes, func(t store.Theme) bool { return "instance:"+t.Key != v.Selected })
	return v, err
}

func (s *Service) SetThemeSettings(ctx context.Context, a Actor, scope string, in store.ThemeSettings) error {
	if err := requireUser(a); err != nil {
		return err
	}
	owner := a.UserID
	switch scope {
	case "instance":
		if err := RequireInstanceAdmin(a); err != nil {
			return err
		}
		owner = 0
	case "personal":
	default:
		return errf(CodeInvalid, "unknown theme scope")
	}
	if len(in.Themes) > 24 {
		return errf(CodeInvalid, "a theme library can hold at most 24 themes")
	}
	if in.Themes == nil {
		in.Themes = []store.Theme{}
	}
	keys := map[string]bool{}
	for i := range in.Themes {
		t := &in.Themes[i]
		t.Name = strings.TrimSpace(t.Name)
		if !themeKey.MatchString(t.Key) || keys[t.Key] || t.Name == "" || utf8.RuneCountInString(t.Name) > 60 {
			return errf(CodeInvalid, "theme keys must be unique and names must be 1 to 60 characters")
		}
		keys[t.Key] = true
		for token, color := range t.Colors {
			if !slices.Contains(themeTokens, token) || !themeColor.MatchString(color) {
				return errf(CodeInvalid, "theme colours must be hex values for known tokens")
			}
		}
	}
	return s.write(ctx, a, func(t *wtx) error {
		instance, err := store.GetThemeSettings(ctx, t.Tx, 0)
		if err != nil {
			return err
		}
		allowed := in.Selected == "" || slices.Contains(builtinThemes, in.Selected)
		if key, ok := strings.CutPrefix(in.Selected, scope+":"); ok {
			allowed = keys[key]
		} else if key, ok := strings.CutPrefix(in.Selected, "instance:"); ok && owner != 0 {
			allowed = slices.ContainsFunc(instance.Themes, func(t store.Theme) bool { return t.Key == key })
		}
		if !allowed {
			return errf(CodeInvalid, "that theme is not available")
		}
		if err := store.SetThemeSettings(ctx, t.Tx, owner, in); err != nil || owner != 0 {
			return err
		}
		return logThemes(ctx, t, instance, in)
	})
}

func logThemes(ctx context.Context, t *wtx, before, after store.ThemeSettings) error {
	record := func(field, was, now string) error {
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance", Field: field, OldValue: was, NewValue: now})
	}
	if was, now := selectedTheme(before), selectedTheme(after); before.Selected != after.Selected && was != now {
		if err := record("theme", was, now); err != nil {
			return err
		}
	}
	old := map[string]store.Theme{}
	for _, theme := range before.Themes {
		old[theme.Key] = theme
	}
	for _, theme := range after.Themes {
		was, existed := old[theme.Key]
		delete(old, theme.Key)
		if was.Name != theme.Name {
			if err := record("themes", was.Name, theme.Name); err != nil {
				return err
			}
		}
		if existed && !maps.Equal(was.Colors, theme.Colors) {
			if err := record("themes", "", theme.Name+" (colours)"); err != nil {
				return err
			}
		}
	}
	for _, theme := range before.Themes {
		if _, removed := old[theme.Key]; removed {
			if err := record("themes", theme.Name, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

func selectedTheme(s store.ThemeSettings) string {
	for _, theme := range s.Themes {
		if "instance:"+theme.Key == s.Selected {
			return theme.Name
		}
	}
	if s.Selected == "" {
		return builtinThemes[0]
	}
	return s.Selected
}
