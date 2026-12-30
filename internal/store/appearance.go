package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
)

type Appearance struct {
	ColorMode    string   `json:"colorMode"`
	HiddenGroups []string `json:"hiddenGroups"`
	HiddenColors []string `json:"hiddenColors"`
	Title        string   `json:"title"`
	Icon         string   `json:"icon"`
}

func GetAppearance(ctx context.Context, q Q) (Appearance, error) {
	var mode, groups, colors, title, iconType string
	var iconAt int64
	err := q.QueryRowContext(ctx, `
		SELECT color_mode, hidden_groups, hidden_colors, title, icon_type, icon_at FROM appearance`).
		Scan(&mode, &groups, &colors, &title, &iconType, &iconAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Appearance{ColorMode: "palette", HiddenGroups: []string{}, HiddenColors: []string{}}, nil
	}
	ap := Appearance{ColorMode: mode, HiddenGroups: strings.Fields(groups),
		HiddenColors: strings.Fields(colors), Title: title}
	if iconType != "" {
		ap.Icon = "/api/instance/icon?v=" + strconv.FormatInt(iconAt, 10)
	}
	return ap, err
}

func SetAppearance(ctx context.Context, q Q, a Appearance) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO appearance (id, color_mode, hidden_groups, hidden_colors, title) VALUES (1, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET color_mode = excluded.color_mode,
			hidden_groups = excluded.hidden_groups, hidden_colors = excluded.hidden_colors,
			title = excluded.title`,
		a.ColorMode, strings.Join(a.HiddenGroups, " "), strings.Join(a.HiddenColors, " "), a.Title)
	return err
}

func TabIcon(ctx context.Context, q Q) (Image, error) {
	var img Image
	err := q.QueryRowContext(ctx, `SELECT icon_type, icon FROM appearance WHERE icon_type != ''`).
		Scan(&img.ContentType, &img.Data)
	if errors.Is(err, sql.ErrNoRows) {
		return Image{}, ErrNotFound
	}
	return img, err
}

func SetTabIcon(ctx context.Context, q Q, img Image, now int64) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO appearance (id, color_mode, hidden_groups, hidden_colors, icon_type, icon, icon_at)
		VALUES (1, 'palette', '', '', ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET icon_type = excluded.icon_type, icon = excluded.icon,
			icon_at = excluded.icon_at`,
		img.ContentType, img.Data, now)
	return err
}
