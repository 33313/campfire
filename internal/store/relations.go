package store

import "context"

const (
	RelBlocks     = "blocks"
	RelFollowsUp  = "follows_up"
	RelDuplicates = "duplicates"
	RelRelatesTo  = "relates_to"
)

var inverseLabel = map[string]string{
	RelBlocks:     "blocked_by",
	RelFollowsUp:  "followed_up_by",
	RelDuplicates: "duplicated_by",
	RelRelatesTo:  RelRelatesTo,
}

func ValidRelationKind(kind string) bool {
	_, ok := inverseLabel[kind]
	return ok
}

func StoredRelation(kind string) (stored string, reversed, ok bool) {
	if ValidRelationKind(kind) {
		return kind, false, true
	}
	for stored, inverse := range inverseLabel {
		if kind == inverse {
			return stored, true, true
		}
	}
	return "", false, false
}

type Relation struct {
	ID         int64  `json:"id"`
	Kind       string `json:"kind"`
	Outgoing   bool   `json:"outgoing"`
	ItemID     int64  `json:"itemId"`
	Identifier string `json:"identifier"`
	Title      string `json:"title"`
	ItemKind   string `json:"itemKind"`
	StateName  string `json:"stateName,omitempty"`
	StateRole  string `json:"stateRole,omitempty"`
	CreatedAt  int64  `json:"createdAt"`
}

func AddRelation(ctx context.Context, q Q, from, to int64, kind string, by, now int64) (added bool, err error) {
	return changed(q.ExecContext(ctx, `
		INSERT INTO relations (from_item_id, to_item_id, kind, created_by, created_at)
		SELECT ?1, ?2, ?3, ?4, ?5 WHERE NOT EXISTS (SELECT 1 FROM relations WHERE kind = ?3
			AND (from_item_id = ?1 AND to_item_id = ?2
			  OR from_item_id = ?2 AND to_item_id = ?1 AND kind = 'relates_to'))`,
		from, to, kind, by, now))
}

func RelationByID(ctx context.Context, q Q, id int64) (from, to int64, kind string, err error) {
	err = q.QueryRowContext(ctx,
		`SELECT from_item_id, to_item_id, kind FROM relations WHERE id = ?`, id).Scan(&from, &to, &kind)
	return from, to, kind, rowError(err)
}

func RemoveRelation(ctx context.Context, q Q, id int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM relations WHERE id = ?`, id)
	return err
}

func ItemRelations(ctx context.Context, q Q, itemID int64) ([]Relation, error) {
	return queryList(ctx, q, func(row scanner) (Relation, error) {
		var rel Relation
		err := row.Scan(&rel.ID, &rel.Kind, &rel.Outgoing, &rel.ItemID, &rel.Identifier,
			&rel.Title, &rel.ItemKind, &rel.StateName, &rel.StateRole, &rel.CreatedAt)
		if !rel.Outgoing {
			rel.Kind = inverseLabel[rel.Kind]
		}
		return rel, err
	}, `
		SELECT r.id, r.kind, r.from_item_id = ?, o.id, ot.short_code || '-' || o.number, o.title,
		       o.kind, s.name, coalesce(s.role, ''), r.created_at
		FROM relations r
		JOIN items o ON o.id = CASE WHEN r.from_item_id = ? THEN r.to_item_id ELSE r.from_item_id END
		JOIN teams ot ON ot.id = o.origin_team_id
		JOIN work_states s ON s.id = o.state_id
		WHERE r.from_item_id = ? OR r.to_item_id = ?
		ORDER BY r.id`, itemID, itemID, itemID, itemID)
}
