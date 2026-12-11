package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
)

// Appearance is how bucket icons and colours are offered (DEV-79), and the
// browser tab's title and icon (DEV-178).
type Appearance struct {
	ColourMode    string   `json:"colourMode"`
	HiddenGroups  []string `json:"hiddenGroups"`
	HiddenColours []string `json:"hiddenColours"`
	// Title is empty for Campfire's own.
	Title string `json:"title"`
	// Icon is the address of the instance's own tab icon, empty for
	// Campfire's mark. It changes whenever the icon does, so the icon can be
	// kept by the browser for good.
	Icon string `json:"icon"`
}

func GetAppearance(ctx context.Context, q Q) (Appearance, error) {
	var mode, groups, colours, title, iconType string
	var iconAt int64
	err := q.QueryRowContext(ctx, `
		SELECT colour_mode, hidden_groups, hidden_colours, title, icon_type, icon_at FROM appearance`).
		Scan(&mode, &groups, &colours, &title, &iconType, &iconAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Appearance{ColourMode: "palette", HiddenGroups: []string{}, HiddenColours: []string{}}, nil
	}
	ap := Appearance{ColourMode: mode, HiddenGroups: strings.Fields(groups),
		HiddenColours: strings.Fields(colours), Title: title}
	if iconType != "" {
		ap.Icon = "/api/instance/icon?v=" + strconv.FormatInt(iconAt, 10)
	}
	return ap, err
}

func SetAppearance(ctx context.Context, q Q, a Appearance) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO appearance (id, colour_mode, hidden_groups, hidden_colours, title) VALUES (1, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET colour_mode = excluded.colour_mode,
			hidden_groups = excluded.hidden_groups, hidden_colours = excluded.hidden_colours,
			title = excluded.title`,
		a.ColourMode, strings.Join(a.HiddenGroups, " "), strings.Join(a.HiddenColours, " "), a.Title)
	return err
}

// TabIcon is the instance's own tab icon, or ErrNotFound while it has none.
func TabIcon(ctx context.Context, q Q) (Image, error) {
	var img Image
	err := q.QueryRowContext(ctx, `SELECT icon_type, icon FROM appearance WHERE icon_type != ''`).
		Scan(&img.ContentType, &img.Data)
	if errors.Is(err, sql.ErrNoRows) {
		return Image{}, ErrNotFound
	}
	return img, err
}

// SetTabIcon replaces the tab icon; an empty img removes it.
func SetTabIcon(ctx context.Context, q Q, img Image, now int64) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO appearance (id, colour_mode, hidden_groups, hidden_colours, icon_type, icon, icon_at)
		VALUES (1, 'palette', '', '', ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET icon_type = excluded.icon_type, icon = excluded.icon,
			icon_at = excluded.icon_at`,
		img.ContentType, img.Data, now)
	return err
}
