package store

import (
	"context"
	"database/sql"
	"errors"
)

type Session struct {
	ID         int64
	UserID     int64
	CreatedAt  int64
	LastUsedAt int64
	ExpiresAt  int64
}

func CreateSession(ctx context.Context, q Q, userID int64, tokenHash string, now, expires int64) (int64, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO sessions (token_hash, user_id, created_at, last_used_at, expires_at)
		VALUES (?, ?, ?, ?, ?)`, tokenHash, userID, now, now, expires)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func SessionByToken(ctx context.Context, q Q, tokenHash string, now int64) (Session, error) {
	var s Session
	err := q.QueryRowContext(ctx, `
		SELECT id, user_id, created_at, last_used_at, expires_at
		FROM sessions WHERE token_hash = ? AND expires_at > ?`, tokenHash, now).
		Scan(&s.ID, &s.UserID, &s.CreatedAt, &s.LastUsedAt, &s.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	return s, err
}

func TouchSession(ctx context.Context, q Q, id, now, expires int64) error {
	_, err := q.ExecContext(ctx,
		`UPDATE sessions SET last_used_at = ?, expires_at = ? WHERE id = ?`, now, expires, id)
	return err
}

func DeleteSession(ctx context.Context, q Q, id int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	return err
}

func DeleteUserSessions(ctx context.Context, q Q, userID int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

func DeleteOtherUserSessions(ctx context.Context, q Q, userID, keepID int64) error {
	_, err := q.ExecContext(ctx,
		`DELETE FROM sessions WHERE user_id = ? AND id <> ?`, userID, keepID)
	return err
}

func EndAllAccess(ctx context.Context, q Q, now int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM sessions; DELETE FROM one_time_links;
		UPDATE agent_tokens SET revoked_at=? WHERE revoked_at IS NULL`, now)
	return err
}

func ReapExpiredSessions(ctx context.Context, q Q, now int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now)
	return err
}

type AgentToken struct {
	ID         int64  `json:"id"`
	UserID     int64  `json:"userId"`
	Name       string `json:"name"`
	CreatedAt  int64  `json:"createdAt"`
	LastUsedAt int64  `json:"lastUsedAt,omitempty"`
	RevokedAt  int64  `json:"revokedAt,omitempty"`
}

func CreateAgentToken(ctx context.Context, q Q, userID int64, name, tokenHash string, now int64) (int64, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO agent_tokens (token_hash, user_id, name, created_at)
		VALUES (?, ?, ?, ?)`, tokenHash, userID, name, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func AgentTokenByHash(ctx context.Context, q Q, tokenHash string) (AgentToken, error) {
	var t AgentToken
	var lastUsed, revoked sql.NullInt64
	err := q.QueryRowContext(ctx, `
		SELECT id, user_id, name, created_at, last_used_at, revoked_at
		FROM agent_tokens WHERE token_hash = ? AND revoked_at IS NULL`, tokenHash).
		Scan(&t.ID, &t.UserID, &t.Name, &t.CreatedAt, &lastUsed, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return AgentToken{}, ErrNotFound
	}
	t.LastUsedAt, t.RevokedAt = num(lastUsed), num(revoked)
	return t, err
}

func AgentTokenByID(ctx context.Context, q Q, id int64) (AgentToken, error) {
	var t AgentToken
	var lastUsed, revoked sql.NullInt64
	err := q.QueryRowContext(ctx, `
		SELECT id, user_id, name, created_at, last_used_at, revoked_at
		FROM agent_tokens WHERE id = ?`, id).
		Scan(&t.ID, &t.UserID, &t.Name, &t.CreatedAt, &lastUsed, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return AgentToken{}, ErrNotFound
	}
	t.LastUsedAt, t.RevokedAt = num(lastUsed), num(revoked)
	return t, err
}

func TouchAgentToken(ctx context.Context, q Q, id, now int64) error {
	_, err := q.ExecContext(ctx, `UPDATE agent_tokens SET last_used_at = ? WHERE id = ?`, now, id)
	return err
}

func RevokeAgentToken(ctx context.Context, q Q, id, now int64) error {
	_, err := q.ExecContext(ctx,
		`UPDATE agent_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now, id)
	return err
}

func RevokeUserAgentTokens(ctx context.Context, q Q, userID, now int64) error {
	_, err := q.ExecContext(ctx,
		`UPDATE agent_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, now, userID)
	return err
}

func ListAgentTokens(ctx context.Context, q Q, userID int64) ([]AgentToken, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, user_id, name, created_at, last_used_at, revoked_at
		FROM agent_tokens WHERE (? = 0 OR user_id = ?) AND revoked_at IS NULL ORDER BY id`,
		userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AgentToken
	for rows.Next() {
		var t AgentToken
		var lastUsed, revoked sql.NullInt64
		if err := rows.Scan(&t.ID, &t.UserID, &t.Name, &t.CreatedAt, &lastUsed, &revoked); err != nil {
			return nil, err
		}
		t.LastUsedAt, t.RevokedAt = num(lastUsed), num(revoked)
		out = append(out, t)
	}
	return out, rows.Err()
}

type OneTimeLink struct {
	ID        int64
	Kind      string
	UserID    int64
	CreatedBy int64
	CreatedAt int64
	ExpiresAt int64
	UsedAt    int64
}

func CreateOneTimeLink(ctx context.Context, q Q, l OneTimeLink, tokenHash string) (int64, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO one_time_links (token_hash, kind, user_id, created_by, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		tokenHash, l.Kind, null(l.UserID), l.CreatedBy, l.CreatedAt, l.ExpiresAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func OneTimeLinkByToken(ctx context.Context, q Q, tokenHash string, now int64) (OneTimeLink, error) {
	var l OneTimeLink
	var userID, usedAt sql.NullInt64
	err := q.QueryRowContext(ctx, `
		SELECT id, kind, user_id, created_by, created_at, expires_at, used_at
		FROM one_time_links
		WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?`, tokenHash, now).
		Scan(&l.ID, &l.Kind, &userID, &l.CreatedBy, &l.CreatedAt, &l.ExpiresAt, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return OneTimeLink{}, ErrNotFound
	}
	l.UserID, l.UsedAt = num(userID), num(usedAt)
	return l, err
}

func UseOneTimeLink(ctx context.Context, q Q, id, now int64) error {
	res, err := q.ExecContext(ctx,
		`UPDATE one_time_links SET used_at = ? WHERE id = ? AND used_at IS NULL`, now, id)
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

func DeleteResetLinks(ctx context.Context, q Q, userID int64) error {
	_, err := q.ExecContext(ctx,
		`DELETE FROM one_time_links WHERE kind = 'reset' AND user_id = ?`, userID)
	return err
}

func DeleteLinksByOrFor(ctx context.Context, q Q, userID int64) error {
	_, err := q.ExecContext(ctx,
		`DELETE FROM one_time_links WHERE created_by = ?1 OR user_id = ?1`, userID)
	return err
}

func SetRecoveryCodes(ctx context.Context, q Q, userID int64, hashes []string) error {
	if _, err := q.ExecContext(ctx,
		`DELETE FROM recovery_codes WHERE user_id = ?`, userID); err != nil {
		return err
	}
	for _, hash := range hashes {
		if _, err := q.ExecContext(ctx,
			`INSERT INTO recovery_codes (user_id, code_hash) VALUES (?, ?)`, userID, hash); err != nil {
			return err
		}
	}
	return nil
}

func UseRecoveryCode(ctx context.Context, q Q, userID int64, hash string) error {
	res, err := q.ExecContext(ctx,
		`DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?`, userID, hash)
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

func CountRecoveryCodes(ctx context.Context, q Q, userID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT count(*) FROM recovery_codes WHERE user_id = ?`, userID).Scan(&n)
	return n, err
}

func ReapOneTimeLinks(ctx context.Context, q Q, now int64) error {
	_, err := q.ExecContext(ctx,
		`DELETE FROM one_time_links WHERE expires_at <= ? OR used_at IS NOT NULL`, now)
	return err
}

func CountAttempt(ctx context.Context, q Q, bucket string, now int64) (int, error) {
	var count int
	err := q.QueryRowContext(ctx, `
		INSERT INTO rate_limits (bucket, window_start, count) VALUES (?, ?, 1)
		ON CONFLICT (bucket) DO UPDATE SET count = count + 1
		RETURNING count`, bucket, now).Scan(&count)
	return count, err
}

func ReapAttempts(ctx context.Context, q Q, startedBy int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM rate_limits WHERE window_start <= ?`, startedBy)
	return err
}

func ClearAttempts(ctx context.Context, q Q, bucket string) error {
	_, err := q.ExecContext(ctx, `DELETE FROM rate_limits WHERE bucket = ?`, bucket)
	return err
}

func SignInBucket(where, foldedName string) string { return "signin " + where + " " + foldedName }

func ClearSignInAttempts(ctx context.Context, q Q, username string) error {
	_, err := q.ExecContext(ctx, `DELETE FROM rate_limits
		WHERE bucket LIKE 'signin %' AND substr(bucket, -length(?1)) = ?1`, " "+Fold(username))
	return err
}
