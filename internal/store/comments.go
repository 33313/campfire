package store

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
)

type Comment struct {
	ID         int64  `json:"id"`
	ItemID     int64  `json:"itemId"`
	AuthorID   int64  `json:"authorId"`
	AuthorName string `json:"authorName"`
	Body       string `json:"body"`
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
}

func CreateComment(ctx context.Context, q Q, c Comment) (int64, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO comments (item_id, author_id, body, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`, c.ItemID, c.AuthorID, c.Body, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func CommentByID(ctx context.Context, q Q, id int64) (Comment, error) {
	var c Comment
	err := q.QueryRowContext(ctx, `
		SELECT c.id, c.item_id, c.author_id, u.username, c.body, c.created_at, c.updated_at
		FROM comments c JOIN users u ON u.id = c.author_id WHERE c.id = ?`, id).
		Scan(&c.ID, &c.ItemID, &c.AuthorID, &c.AuthorName, &c.Body, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Comment{}, ErrNotFound
	}
	return c, err
}

func UpdateComment(ctx context.Context, q Q, id int64, body string, now int64) error {
	_, err := q.ExecContext(ctx,
		`UPDATE comments SET body = ?, updated_at = ? WHERE id = ?`, body, now, id)
	return err
}

func DeleteComment(ctx context.Context, q Q, id int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, id)
	return err
}

func CountComments(ctx context.Context, q Q, itemID, fromID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT count(*) FROM comments WHERE item_id = ? AND id >= ?`, itemID, fromID).Scan(&n)
	return n, err
}

func ListComments(ctx context.Context, q Q, itemID, afterID int64, limit int) ([]Comment, error) {
	return selectComments(ctx, q, `c.item_id = ? AND c.id > ? ORDER BY c.id LIMIT ?`, itemID, afterID, limit)
}

func NewestComments(ctx context.Context, q Q, itemID, beforeID int64, limit int) ([]Comment, error) {
	if beforeID == 0 {
		beforeID = math.MaxInt64
	}
	out, err := selectComments(ctx, q, `c.item_id = ? AND c.id < ? ORDER BY c.id DESC LIMIT ?`, itemID, beforeID, limit)
	slices.Reverse(out)
	return out, err
}

func selectComments(ctx context.Context, q Q, which string, args ...any) ([]Comment, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT c.id, c.item_id, c.author_id, u.username, c.body, c.created_at, c.updated_at
		FROM comments c JOIN users u ON u.id = c.author_id WHERE `+which, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Comment
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.ItemID, &c.AuthorID, &c.AuthorName, &c.Body,
			&c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
