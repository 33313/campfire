package store

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("not found")

type User struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	Contact      string `json:"contact,omitempty"`
	TOTPSecret   string `json:"-"`
	Avatar       string `json:"avatar,omitempty"`
	Bio          string `json:"bio,omitempty"`
	IsAdmin      bool   `json:"isAdmin"`
	CreatedAt    int64  `json:"createdAt"`
	LastLoginAt  int64  `json:"-"`
	Deactivated  bool   `json:"-"`
}

const userColumns = `id, username, password_hash, coalesce(contact, ''), coalesce(totp_secret, ''),
	coalesce(avatar, ''), coalesce(bio, ''), is_admin, created_at, last_login_at, deactivated_at IS NOT NULL`

func scanUser(row scanner) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Contact, &u.TOTPSecret, &u.Avatar, &u.Bio,
		&u.IsAdmin, &u.CreatedAt, &u.LastLoginAt, &u.Deactivated)
	return u, rowError(err)
}

func CreateUser(ctx context.Context, q Q, u User) (int64, error) {
	return insertedID(q.ExecContext(ctx, `
		INSERT INTO users (username, username_folded, password_hash, contact,
		                   totp_secret, avatar, is_admin, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		u.Username, Fold(u.Username), u.PasswordHash,
		null(u.Contact), null(u.TOTPSecret), null(u.Avatar), u.IsAdmin, u.CreatedAt))
}

func UserByID(ctx context.Context, q Q, id int64) (User, error) {
	return scanUser(q.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id))
}

func UserByUsername(ctx context.Context, q Q, username string) (User, error) {
	return scanUser(q.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE username_folded = ?`, Fold(username)))
}

type TeamBadge struct {
	ShortCode string `json:"shortCode"`
	Role      string `json:"role"`
}

type DirectoryUser struct {
	User
	Teams       []TeamBadge
	LastSeenAt  int64
	TOTPEnabled bool
}

const directoryQuery = `SELECT id, username, coalesce(contact,''), coalesce(avatar,''), coalesce(bio,''),
 is_admin, deactivated_at IS NOT NULL, coalesce(totp_secret,'') <> '', last_login_at,
 coalesce((SELECT max(last_used_at) FROM sessions WHERE user_id = users.id), 0),
 (SELECT json_group_array(json_object('shortCode', t.short_code, 'role', m.role) ORDER BY t.short_code)
  FROM team_members m JOIN teams t ON t.id = m.team_id
  WHERE m.user_id = users.id AND t.archived_at IS NULL)
 FROM users`

func scanDirectoryUser(row scanner) (DirectoryUser, error) {
	var u DirectoryUser
	err := row.Scan(&u.ID, &u.Username, &u.Contact, &u.Avatar, &u.Bio, &u.IsAdmin, &u.Deactivated,
		&u.TOTPEnabled, &u.LastLoginAt, &u.LastSeenAt, (*jsonArray[TeamBadge])(&u.Teams))
	return u, rowError(err)
}

func ListUsers(ctx context.Context, q Q, afterID int64, limit int) ([]DirectoryUser, error) {
	return queryList(ctx, q, scanDirectoryUser, directoryQuery+` WHERE id > ? ORDER BY id LIMIT ?`, afterID, limit)
}

func ProfileByUsername(ctx context.Context, q Q, username string) (DirectoryUser, error) {
	return scanDirectoryUser(q.QueryRowContext(ctx, directoryQuery+` WHERE username_folded = ?`, Fold(username)))
}

func RecordLogin(ctx context.Context, q Q, userID, now int64) error {
	_, err := q.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE id = ?`, now, userID)
	return err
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
	return requireExisting(q.ExecContext(ctx,
		`UPDATE users SET totp_step = ?1 WHERE id = ?2 AND totp_step < ?1`, step, userID))
}

func SetProfile(ctx context.Context, q Q, userID int64, contact, avatar, bio string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE users SET contact = ?, avatar = ?, bio = ? WHERE id = ?`,
		null(contact), null(avatar), null(bio), userID)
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
