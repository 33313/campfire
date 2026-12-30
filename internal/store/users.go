package store

import (
	"context"
	"database/sql"
	"errors"
)

var ErrNotFound = errors.New("not found")

type User struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	Email        string `json:"email,omitempty"`
	TOTPSecret   string `json:"-"`
	Avatar       string `json:"avatar,omitempty"`
	Bio          string `json:"bio,omitempty"`
	IsAdmin      bool   `json:"isAdmin"`
	CreatedAt    int64  `json:"createdAt"`
	LastLoginAt  int64  `json:"-"`
	Deactivated  bool   `json:"-"`
}

const userColumns = `id, username, password_hash, email, totp_secret, avatar, bio, is_admin, created_at, last_login_at, deactivated_at IS NOT NULL`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	var email, secret, avatar, bio sql.NullString
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &email, &secret, &avatar, &bio,
		&u.IsAdmin, &u.CreatedAt, &u.LastLoginAt, &u.Deactivated)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	u.Email, u.TOTPSecret, u.Avatar, u.Bio = text(email), text(secret), text(avatar), text(bio)
	return u, nil
}

func CreateUser(ctx context.Context, q Q, u User) (int64, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO users (username, username_folded, password_hash, email, email_folded,
		                   totp_secret, avatar, is_admin, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.Username, Fold(u.Username), u.PasswordHash,
		null(u.Email), null(Fold(u.Email)), null(u.TOTPSecret), null(u.Avatar),
		u.IsAdmin, u.CreatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UserByID(ctx context.Context, q Q, id int64) (User, error) {
	return scanUser(q.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id))
}

func UserByUsername(ctx context.Context, q Q, username string) (User, error) {
	return scanUser(q.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE username_folded = ?`, Fold(username)))
}

func ListUsers(ctx context.Context, q Q, afterID int64, limit int) ([]User, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE id > ? ORDER BY id LIMIT ?`, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

type TeamBadge struct {
	ShortCode string `json:"shortCode"`
	Role      string `json:"role"`
}

func MembershipBadges(ctx context.Context, q Q) (map[int64][]TeamBadge, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT m.user_id, t.short_code, m.role
		FROM team_members m JOIN teams t ON t.id = m.team_id
		WHERE t.archived_at IS NULL
		ORDER BY t.short_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]TeamBadge{}
	for rows.Next() {
		var userID int64
		var b TeamBadge
		if err := rows.Scan(&userID, &b.ShortCode, &b.Role); err != nil {
			return nil, err
		}
		out[userID] = append(out[userID], b)
	}
	return out, rows.Err()
}

func RecordLogin(ctx context.Context, q Q, userID, now int64) error {
	_, err := q.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE id = ?`, now, userID)
	return err
}

func LastSeen(ctx context.Context, q Q) (map[int64]int64, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT user_id, max(last_used_at) FROM sessions GROUP BY user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var userID, at int64
		if err := rows.Scan(&userID, &at); err != nil {
			return nil, err
		}
		out[userID] = at
	}
	return out, rows.Err()
}

func CountUsers(ctx context.Context, q Q) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

func SetPassword(ctx context.Context, q Q, userID int64, hash string) error {
	if _, err := q.ExecContext(ctx,
		`UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID); err != nil {
		return err
	}
	return DeleteResetLinks(ctx, q, userID)
}

func SetTOTPSecret(ctx context.Context, q Q, userID int64, secret string) error {
	if _, err := q.ExecContext(ctx,
		`UPDATE users SET totp_secret = ?, totp_step = 0 WHERE id = ?`, null(secret), userID); err != nil {
		return err
	}
	return SetRecoveryCodes(ctx, q, userID, nil)
}

func UseTOTPStep(ctx context.Context, q Q, userID, step int64) error {
	res, err := q.ExecContext(ctx,
		`UPDATE users SET totp_step = ?1 WHERE id = ?2 AND totp_step < ?1`, step, userID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func SetProfile(ctx context.Context, q Q, userID int64, email, avatar, bio string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE users SET email = ?, email_folded = ?, avatar = ?, bio = ? WHERE id = ?`,
		null(email), null(Fold(email)), null(avatar), null(bio), userID)
	return err
}

func SetAdmin(ctx context.Context, q Q, userID int64, isAdmin bool) error {
	_, err := q.ExecContext(ctx, `UPDATE users SET is_admin = ? WHERE id = ?`, isAdmin, userID)
	return err
}

func SetDeactivated(ctx context.Context, q Q, userID, at int64) error {
	_, err := q.ExecContext(ctx, `UPDATE users SET deactivated_at = ? WHERE id = ?`, null(at), userID)
	return err
}

func IsActive(ctx context.Context, q Q, userID int64) (bool, error) {
	var active bool
	err := q.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND deactivated_at IS NULL)`, userID).Scan(&active)
	return active, err
}

func CountActiveAdmins(ctx context.Context, q Q) (int, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT count(*) FROM users WHERE is_admin = 1 AND deactivated_at IS NULL`).Scan(&n)
	return n, err
}
