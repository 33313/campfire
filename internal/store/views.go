package store

import "context"

type Ref struct {
	Field string
	ID    int64
	Name  string
}

type SavedView struct {
	ID         int64    `json:"id"`
	TeamID     int64    `json:"teamId"`
	Name       string   `json:"name"`
	PinBoard   bool     `json:"pinBoard"`
	PinBacklog bool     `json:"pinBacklog"`
	CreatedAt  int64    `json:"createdAt"`
	UpdatedAt  int64    `json:"updatedAt"`
	Query      string   `json:"query"`
	Missing    []string `json:"missing,omitempty"`
	Refs       []Ref    `json:"-"`
}

func CreateSavedView(ctx context.Context, q Q, v SavedView) (int64, error) {
	return insertedID(q.ExecContext(ctx, `
		INSERT INTO saved_views (team_id, name, name_folded, pin_board, pin_backlog, query,
		                         created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		v.TeamID, v.Name, Fold(v.Name), v.PinBoard, v.PinBacklog, v.Query, v.CreatedAt, v.UpdatedAt))
}

func UpdateSavedView(ctx context.Context, q Q, v SavedView) error {
	_, err := q.ExecContext(ctx, `
		UPDATE saved_views SET name = ?, name_folded = ?, pin_board = ?, pin_backlog = ?,
		                       query = ?, updated_at = ? WHERE id = ?`,
		v.Name, Fold(v.Name), v.PinBoard, v.PinBacklog, v.Query, v.UpdatedAt, v.ID)
	return err
}

func DeleteSavedView(ctx context.Context, q Q, id int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM saved_views WHERE id = ?`, id)
	return err
}

func ReplaceRefs(ctx context.Context, q Q, viewID int64, refs []Ref) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM saved_view_refs WHERE view_id = ?`, viewID); err != nil {
		return err
	}
	for _, r := range refs {
		if _, err := q.ExecContext(ctx,
			`INSERT INTO saved_view_refs (view_id, dimension, ref_id) VALUES (?, ?, ?)`,
			viewID, r.Field, r.ID); err != nil {
			return err
		}
	}
	return nil
}

const viewQuery = `SELECT id, team_id, name, pin_board, pin_backlog, query, created_at, updated_at,
	(SELECT json_group_array(json_object('Field', r.dimension, 'ID', r.ref_id,
		'Name', coalesce(s.name, l.name, u.username, t.short_code, bt.short_code || '-' || b.number, '')) ORDER BY r.id)
		FROM saved_view_refs r
		LEFT JOIN work_states s ON r.dimension = 'state' AND s.id = r.ref_id
		LEFT JOIN labels l ON r.dimension = 'label' AND l.id = r.ref_id
		LEFT JOIN users u ON r.dimension IN ('assignee','reporter') AND u.id = r.ref_id
		LEFT JOIN items b ON r.dimension = 'bucket' AND b.id = r.ref_id
		LEFT JOIN teams bt ON bt.id = b.origin_team_id
		LEFT JOIN teams t ON r.dimension = 'team' AND t.id = r.ref_id
		WHERE r.view_id = saved_views.id)
	FROM saved_views`

func scanView(row scanner) (SavedView, error) {
	var v SavedView
	err := row.Scan(&v.ID, &v.TeamID, &v.Name, &v.PinBoard, &v.PinBacklog, &v.Query, &v.CreatedAt, &v.UpdatedAt,
		(*jsonArray[Ref])(&v.Refs))
	return v, rowError(err)
}

func SavedViewQuery(ctx context.Context, q Q, id int64) (name, query string, err error) {
	err = q.QueryRowContext(ctx, `SELECT name, query FROM saved_views WHERE id = ?`, id).Scan(&name, &query)
	return name, query, rowError(err)
}

func SavedViewByID(ctx context.Context, q Q, id int64) (SavedView, error) {
	return scanView(q.QueryRowContext(ctx, viewQuery+` WHERE id = ?`, id))
}

func ListSavedViews(ctx context.Context, q Q, teamID int64) ([]SavedView, error) {
	return queryList(ctx, q, scanView, viewQuery+` WHERE team_id = ? ORDER BY name_folded`, teamID)
}
