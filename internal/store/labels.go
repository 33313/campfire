package store

import "context"

type Label struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"createdAt"`
}

func EnsureLabel(ctx context.Context, q Q, name string, now int64) (Label, error) {
	var l Label
	err := q.QueryRowContext(ctx, `
		INSERT INTO labels (name, name_folded, created_at) VALUES (?, ?, ?)
		ON CONFLICT (name_folded) DO UPDATE SET name = labels.name
		RETURNING id, name, created_at`, name, Fold(name), now).
		Scan(&l.ID, &l.Name, &l.CreatedAt)
	return l, err
}

func LabelByName(ctx context.Context, q Q, name string) (Label, error) {
	var l Label
	err := q.QueryRowContext(ctx,
		`SELECT id, name, created_at FROM labels WHERE name_folded = ?`, Fold(name)).
		Scan(&l.ID, &l.Name, &l.CreatedAt)
	return l, rowError(err)
}

func ListLabels(ctx context.Context, q Q) ([]Label, error) {
	return queryList(ctx, q, scanLabel, `SELECT id, name, created_at FROM labels ORDER BY name_folded`)
}

func AddItemLabel(ctx context.Context, q Q, itemID, labelID int64) (added bool, err error) {
	return changed(q.ExecContext(ctx,
		`INSERT INTO item_labels (item_id, label_id) VALUES (?, ?) ON CONFLICT DO NOTHING`,
		itemID, labelID))
}

func RemoveItemLabel(ctx context.Context, q Q, itemID, labelID int64) (removed bool, err error) {
	removed, err = changed(q.ExecContext(ctx,
		`DELETE FROM item_labels WHERE item_id = ? AND label_id = ?`, itemID, labelID))
	if err != nil || !removed {
		return false, err
	}
	_, err = q.ExecContext(ctx, `
		DELETE FROM labels WHERE id = ?
		  AND NOT EXISTS (SELECT 1 FROM item_labels WHERE label_id = ?)
		  AND NOT EXISTS (SELECT 1 FROM saved_view_refs
		                  WHERE dimension = 'label' AND ref_id = ?)`,
		labelID, labelID, labelID)
	return true, err
}

func ItemLabels(ctx context.Context, q Q, itemID int64) ([]Label, error) {
	return queryList(ctx, q, scanLabel, `
		SELECT l.id, l.name, l.created_at FROM labels l
		JOIN item_labels il ON il.label_id = l.id
		WHERE il.item_id = ? ORDER BY l.name_folded`, itemID)
}

func scanLabel(row scanner) (Label, error) {
	var l Label
	err := row.Scan(&l.ID, &l.Name, &l.CreatedAt)
	return l, err
}
