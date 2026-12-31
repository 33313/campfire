package store

import "context"

type Credential struct {
	ID, UserID, LastUsedAt int64
	Username               string
	IsAdmin                bool
}

func scanCredential(row scanner) (Credential, error) {
	var c Credential
	err := row.Scan(&c.ID, &c.UserID, &c.LastUsedAt, &c.Username, &c.IsAdmin)
	return c, rowError(err)
}

func CreateSession(ctx context.Context, q Q, userID int64, tokenHash string, now, expires int64) (int64, error) {
	return insertedID(q.ExecContext(ctx, `
		INSERT INTO sessions (token_hash, user_id, created_at, last_used_at, expires_at)
		VALUES (?, ?, ?, ?, ?)`, tokenHash, userID, now, now, expires))
}

func SessionByToken(ctx context.Context, q Q, tokenHash string, now int64) (Credential, error) {
	return scanCredential(q.QueryRowContext(ctx, `
		SELECT s.id, s.user_id, s.last_used_at, u.username, u.is_admin
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, tokenHash, now))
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
	return insertedID(q.ExecContext(ctx, `
		INSERT INTO agent_tokens (token_hash, user_id, name, created_at)
		VALUES (?, ?, ?, ?)`, tokenHash, userID, name, now))
}

const tokenQuery = `SELECT id, user_id, name, created_at, coalesce(last_used_at, 0), coalesce(revoked_at, 0)
	FROM agent_tokens`

func scanToken(row scanner) (AgentToken, error) {
	var t AgentToken
	err := row.Scan(&t.ID, &t.UserID, &t.Name, &t.CreatedAt, &t.LastUsedAt, &t.RevokedAt)
	return t, rowError(err)
}

func AgentTokenByHash(ctx context.Context, q Q, tokenHash string) (Credential, error) {
	return scanCredential(q.QueryRowContext(ctx, `
		SELECT t.id, t.user_id, coalesce(t.last_used_at, 0), u.username, u.is_admin
		FROM agent_tokens t JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = ? AND t.revoked_at IS NULL`, tokenHash))
}

func AgentTokenByID(ctx context.Context, q Q, id int64) (AgentToken, error) {
	return scanToken(q.QueryRowContext(ctx, tokenQuery+` WHERE id = ?`, id))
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
	return queryList(ctx, q, scanToken, tokenQuery+`
		WHERE (? = 0 OR user_id = ?) AND revoked_at IS NULL ORDER BY id`, userID, userID)
}

type OneTimeLink struct {
	ID        int64
	Kind      string
	UserID    int64
	CreatedBy int64
	CreatedAt int64
	ExpiresAt int64
}

func CreateOneTimeLink(ctx context.Context, q Q, l OneTimeLink, tokenHash string) (int64, error) {
	return insertedID(q.ExecContext(ctx, `
		INSERT INTO one_time_links (token_hash, kind, user_id, created_by, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		tokenHash, l.Kind, null(l.UserID), l.CreatedBy, l.CreatedAt, l.ExpiresAt))
}

func OneTimeLinkByToken(ctx context.Context, q Q, tokenHash string, now int64) (OneTimeLink, error) {
	var l OneTimeLink
	err := q.QueryRowContext(ctx, `
		SELECT id, kind, coalesce(user_id, 0), created_by, created_at, expires_at
		FROM one_time_links
		WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?`, tokenHash, now).
		Scan(&l.ID, &l.Kind, &l.UserID, &l.CreatedBy, &l.CreatedAt, &l.ExpiresAt)
	return l, rowError(err)
}

func UseOneTimeLink(ctx context.Context, q Q, id, now int64) error {
	return requireExisting(q.ExecContext(ctx,
		`UPDATE one_time_links SET used_at = ? WHERE id = ? AND used_at IS NULL`, now, id))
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
	return requireExisting(q.ExecContext(ctx,
		`DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?`, userID, hash))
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
