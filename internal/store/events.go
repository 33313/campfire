package store

import (
	"context"
	"database/sql"
	"strings"
)

const (
	EvItemCreated        = "item.created"
	EvItemUpdated        = "item.updated"
	EvItemStateChanged   = "item.state_changed"
	EvItemDeleted        = "item.deleted"
	EvLabelAdded         = "item.label_added"
	EvLabelRemoved       = "item.label_removed"
	EvRelationAdded      = "item.relation_added"
	EvRelationRemoved    = "item.relation_removed"
	EvPullRequestChanged = "item.pull_request_changed"
	EvItemReordered      = "item.reordered"
	EvMediaAdded         = "item.media_added"
	EvMediaDeleted       = "item.media_deleted"
	EvCommentCreated     = "comment.created"
	EvCommentUpdated     = "comment.updated"
	EvCommentDeleted     = "comment.deleted"
	EvTeamCreated        = "team.created"
	EvTeamUpdated        = "team.updated"
	EvTeamArchived       = "team.archived"
	EvMemberAdded        = "team.member_added"
	EvMemberRemoved      = "team.member_removed"
	EvStateCreated       = "work_state.created"
	EvStateUpdated       = "work_state.updated"
	EvStateDeleted       = "work_state.deleted"
	EvViewCreated        = "saved_view.created"
	EvViewUpdated        = "saved_view.updated"
	EvViewDeleted        = "saved_view.deleted"
	EvUserCreated        = "user.created"
	EvUserUpdated        = "user.updated"
	EvInstance           = "instance.action"
	EvInstanceStatus     = "instance.status"
)

type Event struct {
	Seq          int64  `json:"seq"`
	At           int64  `json:"at"`
	ActorID      int64  `json:"actorId,omitempty"`
	AgentTokenID int64  `json:"agentTokenId,omitempty"`
	Kind         string `json:"kind"`
	Entity       string `json:"entity"`
	EntityID     int64  `json:"entityId,omitempty"`
	ItemID       int64  `json:"itemId,omitempty"`
	TeamID       int64  `json:"teamId,omitempty"`
	Field        string `json:"field,omitempty"`
	OldValue     string `json:"oldValue,omitempty"`
	NewValue     string `json:"newValue,omitempty"`

	ActorName      string `json:"actorName,omitempty"`
	AgentName      string `json:"agentName,omitempty"`
	ItemIdentifier string `json:"itemIdentifier,omitempty"`
	TeamShortCode  string `json:"teamShortCode,omitempty"`

	ItemVersion      int64  `json:"-"`
	BucketIdentifier string `json:"-"`
}

func (e Event) LiveOnly() bool {
	return e.Kind == EvPullRequestChanged || e.Kind == EvItemReordered
}

func AppendEvent(ctx context.Context, q Q, e Event) (int64, error) {
	var seq int64
	err := q.QueryRowContext(ctx, `
		INSERT INTO events (at, actor_id, agent_token_id, kind, entity, entity_id,
		                    item_id, team_id, field, old_value, new_value)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING seq`,
		e.At, null(e.ActorID), null(e.AgentTokenID), e.Kind, e.Entity, null(e.EntityID),
		null(e.ItemID), null(e.TeamID), null(e.Field), null(e.OldValue), null(e.NewValue)).Scan(&seq)
	return seq, err
}

type EventFilter struct {
	ItemID    int64
	TeamID    int64
	ActorID   int64
	Field     string
	AgentOnly bool
	InAnyTeam bool
	After     *int64
}

const eventColumns = `e.seq, e.at, e.actor_id, e.agent_token_id, e.kind, e.entity, e.entity_id,
	e.item_id, e.team_id, e.field, e.old_value, e.new_value,
	u.username, a.name, i.number, ot.short_code, t.short_code`

const eventJoins = `
	FROM events e
	LEFT JOIN users u ON u.id = e.actor_id
	LEFT JOIN agent_tokens a ON a.id = e.agent_token_id
	LEFT JOIN items i ON i.id = e.item_id
	LEFT JOIN teams ot ON ot.id = i.origin_team_id
	LEFT JOIN teams t ON t.id = e.team_id`

func CountItemEvents(ctx context.Context, q Q, itemID, fromSeq int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT count(*) FROM events WHERE item_id = ? AND seq >= ?`, itemID, fromSeq).Scan(&n)
	return n, err
}

func ListEvents(ctx context.Context, q Q, f EventFilter, beforeSeq int64, limit int) ([]Event, error) {
	var where []string
	var args []any
	if beforeSeq > 0 {
		where = append(where, "e.seq < ?")
		args = append(args, beforeSeq)
	}
	direction := "DESC"
	if f.After != nil {
		where, args, direction = append(where, "e.seq > ?"), append(args, *f.After), "ASC"
	}
	if f.ItemID != 0 {
		where = append(where, "e.item_id = ?")
		args = append(args, f.ItemID)
	}
	if f.TeamID != 0 {
		where = append(where, "e.team_id = ?")
		args = append(args, f.TeamID)
	}
	if f.ActorID != 0 {
		where = append(where, "e.actor_id = ?")
		args = append(args, f.ActorID)
	}
	if f.Field != "" {
		where = append(where, "e.field = ?")
		args = append(args, f.Field)
	}
	if f.AgentOnly {
		where = append(where, "e.agent_token_id IS NOT NULL")
	}
	if f.InAnyTeam {
		where = append(where, "e.team_id IS NOT NULL")
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}
	args = append(args, limit)

	rows, err := q.QueryContext(ctx,
		`SELECT `+eventColumns+eventJoins+clause+` ORDER BY e.seq `+direction+` LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Event
	for rows.Next() {
		var e Event
		var actorID, tokenID, entityID, itemID, teamID, number sql.NullInt64
		var actorName, agentName, originCode, teamCode, field, oldV, newV sql.NullString
		if err := rows.Scan(&e.Seq, &e.At, &actorID, &tokenID, &e.Kind, &e.Entity, &entityID,
			&itemID, &teamID, &field, &oldV, &newV,
			&actorName, &agentName, &number, &originCode, &teamCode); err != nil {
			return nil, err
		}
		e.ActorID, e.AgentTokenID = num(actorID), num(tokenID)
		e.EntityID, e.ItemID, e.TeamID = num(entityID), num(itemID), num(teamID)
		e.Field, e.OldValue, e.NewValue = text(field), text(oldV), text(newV)
		e.ActorName, e.AgentName, e.TeamShortCode = text(actorName), text(agentName), text(teamCode)
		if originCode.Valid && number.Valid {
			e.ItemIdentifier = Identifier(originCode.String, number.Int64)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func LatestSeq(ctx context.Context, q Q) (int64, error) {
	var seq sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT max(seq) FROM events`).Scan(&seq)
	return num(seq), err
}

func EventsAfter(ctx context.Context, q Q, afterSeq int64, limit int) ([]Event, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT e.seq, e.kind, e.field, e.item_id, e.team_id, i.number, ot.short_code, b.number, bt.short_code
		FROM events e
		LEFT JOIN items i ON i.id = e.item_id
		LEFT JOIN teams ot ON ot.id = i.origin_team_id
		LEFT JOIN items b ON b.id = CASE i.kind WHEN 'bucket' THEN i.id ELSE i.bucket_id END
		LEFT JOIN teams bt ON bt.id = b.origin_team_id
		WHERE e.seq > ? ORDER BY e.seq LIMIT ?`, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var itemID, teamID, number, bucketNumber sql.NullInt64
		var field, originCode, bucketCode sql.NullString
		if err := rows.Scan(&e.Seq, &e.Kind, &field, &itemID, &teamID,
			&number, &originCode, &bucketNumber, &bucketCode); err != nil {
			return nil, err
		}
		e.Field, e.ItemID, e.TeamID = text(field), num(itemID), num(teamID)
		if originCode.Valid && number.Valid {
			e.ItemIdentifier = Identifier(originCode.String, number.Int64)
		}
		if bucketCode.Valid && bucketNumber.Valid {
			e.BucketIdentifier = Identifier(bucketCode.String, bucketNumber.Int64)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
