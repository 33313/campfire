package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type MediaRef struct {
	Identifier string `json:"identifier"`
	CommentID  int64  `json:"commentId,omitempty"`
}

type Medium struct {
	ID          int64      `json:"id"`
	ItemID      int64      `json:"itemId"`
	UploaderID  int64      `json:"uploaderId"`
	Uploader    string     `json:"uploader"`
	Name        string     `json:"name"`
	ContentType string     `json:"contentType"`
	Size        int64      `json:"size"`
	Status      string     `json:"status"`
	CreatedAt   int64      `json:"createdAt"`
	URL         string     `json:"url"`
	References  []MediaRef `json:"references"`
}

func MediaByID(ctx context.Context, q Q, id int64) (Medium, error) {
	var m Medium
	var legacy bool
	var owner string
	err := q.QueryRowContext(ctx, `SELECT m.id, coalesce(m.item_id,0), m.uploader_id, u.username,
		m.filename, m.content_type, m.size, m.status, m.created_at, m.legacy, coalesce(m.owner,'')
		FROM media m JOIN users u ON u.id=m.uploader_id WHERE m.id=? AND m.status!='deleted'`, id).
		Scan(&m.ID, &m.ItemID, &m.UploaderID, &m.Uploader, &m.Name, &m.ContentType, &m.Size, &m.Status, &m.CreatedAt, &legacy, &owner)
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	if err != nil {
		return m, err
	}
	if legacy {
		m.URL = fmt.Sprintf("/api/images/%d", id)
	} else if owner != "" {
		m.URL = "/" + owner + "/media/" + m.Name
	}
	m.References = []MediaRef{}
	rows, err := q.QueryContext(ctx, `SELECT t.short_code, i.number, r.comment_id FROM media_refs r
		JOIN items i ON i.id=r.item_id JOIN teams t ON t.id=i.origin_team_id WHERE r.media_id=? ORDER BY r.item_id,r.comment_id`, id)
	if err != nil {
		return m, err
	}
	defer rows.Close()
	for rows.Next() {
		var ref MediaRef
		var number int64
		var code string
		if err := rows.Scan(&code, &number, &ref.CommentID); err != nil {
			return m, err
		}
		ref.Identifier = Identifier(code, number)
		m.References = append(m.References, ref)
	}
	return m, rows.Err()
}

func MediaID(ctx context.Context, q Q, identifier, name string) (int64, error) {
	code, number, ok := ParseIdentifier(identifier)
	if !ok {
		return 0, ErrNotFound
	}
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM media WHERE owner=? AND filename=?`, identifier, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = q.QueryRowContext(ctx, `SELECT m.id FROM items i JOIN teams t ON t.id=i.origin_team_id
			JOIN legacy_media_items l ON l.item_id=i.id JOIN media m ON m.id=l.media_id
			WHERE t.short_code_folded=? AND i.number=? AND m.filename=?`, Fold(code), number, name).Scan(&id)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

var mediaPath = regexp.MustCompile(`/api/images/([0-9]+)\b|/([a-zA-Z][a-zA-Z0-9]*-[0-9]+)/media/([a-zA-Z0-9._-]+)`)

func SyncMedia(ctx context.Context, q Q, item, comment int64, body string) ([]int64, error) {
	paths := mediaPath.FindAllStringSubmatch(body, -1)
	rows, err := q.QueryContext(ctx, `DELETE FROM media_refs WHERE item_id=? AND comment_id=? RETURNING media_id`, item, comment)
	if err != nil {
		return nil, err
	}
	old := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		old[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, path := range paths {
		var id int64
		if path[1] != "" {
			n, err := strconv.ParseInt(path[1], 10, 64)
			if err != nil {
				continue
			}
			err = q.QueryRowContext(ctx, `SELECT id FROM media WHERE id=? AND legacy=1`, n).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if _, err := q.ExecContext(ctx, `INSERT OR IGNORE INTO legacy_media_items
				SELECT ?,m.id FROM media m WHERE m.id=? AND NOT EXISTS
				(SELECT 1 FROM media owned WHERE owned.item_id=? AND owned.filename=m.filename)`, item, id, item); err != nil {
				return nil, err
			}
		} else {
			id, err = MediaID(ctx, q, path[2], strings.TrimRight(path[3], "."))
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
		}
		delete(old, id)
		if _, err := q.ExecContext(ctx, `INSERT OR IGNORE INTO media_refs VALUES (?,?,?)`, item, comment, id); err != nil {
			return nil, err
		}
	}
	var removed []int64
	for id := range old {
		removed = append(removed, id)
	}
	return removed, nil
}

func indexMedia(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT id,0,description FROM items WHERE instr(description,'/media/') OR instr(description,'/api/images/')
		UNION ALL SELECT item_id,id,body FROM comments WHERE instr(body,'/media/') OR instr(body,'/api/images/')`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item, comment int64
		var body string
		if err := rows.Scan(&item, &comment, &body); err != nil {
			return err
		}
		if _, err := SyncMedia(context.Background(), tx, item, comment, body); err != nil {
			return err
		}
	}
	return rows.Err()
}
