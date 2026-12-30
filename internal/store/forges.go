package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

type Forge struct {
	ID            int64  `json:"id"`
	Kind          string `json:"kind"`
	Mode          string `json:"mode"`
	URL           string `json:"url"`
	Account       string `json:"account"`
	Token         string `json:"-"`
	WebhookSecret string `json:"-"`
	CreatedBy     int64  `json:"createdBy"`
	CreatedAt     int64  `json:"createdAt"`
	SyncedAt      int64  `json:"syncedAt,omitempty"`
	SyncError     string `json:"syncError,omitempty"`
	PollMinutes   int64  `json:"pollMinutes"`
}

func CreateForge(ctx context.Context, q Q, f Forge) (int64, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO forges (kind, mode, url, account, token, webhook_secret, poll_minutes, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.Kind, f.Mode, f.URL, f.Account, f.Token, f.WebhookSecret, f.PollMinutes, f.CreatedBy, f.CreatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func SetForgeToken(ctx context.Context, q Q, id int64, account, token string) error {
	res, err := q.ExecContext(ctx, `UPDATE forges SET account = ?, token = ? WHERE id = ?`, account, token, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	_, err = q.ExecContext(ctx, `UPDATE forge_repos SET all_read_at = 0, denied_at = 0 WHERE forge_id = ?`, id)
	return err
}

type ForgeRepo struct {
	Repo      string
	ReadTo    int64
	ETag      string
	AllReadAt int64
	DeniedAt  int64
}

func ForgeRepos(ctx context.Context, q Q, forgeID int64) (map[string]ForgeRepo, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT repo, read_to, etag, all_read_at, denied_at FROM forge_repos WHERE forge_id = ?`, forgeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]ForgeRepo{}
	for rows.Next() {
		var r ForgeRepo
		if err := rows.Scan(&r.Repo, &r.ReadTo, &r.ETag, &r.AllReadAt, &r.DeniedAt); err != nil {
			return nil, err
		}
		out[r.Repo] = r
	}
	return out, rows.Err()
}

func SaveForgeRepo(ctx context.Context, q Q, forgeID int64, r ForgeRepo) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO forge_repos (forge_id, repo, read_to, etag, all_read_at, denied_at)
		SELECT id, ?, ?, ?, ?, ? FROM forges WHERE id = ?
		ON CONFLICT (forge_id, repo) DO UPDATE SET read_to = excluded.read_to, etag = excluded.etag,
		  all_read_at = excluded.all_read_at, denied_at = excluded.denied_at`,
		r.Repo, r.ReadTo, r.ETag, r.AllReadAt, r.DeniedAt, forgeID)
	return err
}

func SetForgeSecret(ctx context.Context, q Q, id int64, secret string) error {
	res, err := q.ExecContext(ctx, `UPDATE forges SET webhook_secret = ? WHERE id = ? AND mode = 'webhook'`, secret, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

const forgeColumns = `id, kind, mode, url, account, token, webhook_secret, poll_minutes, created_by, created_at, synced_at, sync_error`

func scanForge(row interface{ Scan(...any) error }) (Forge, error) {
	var f Forge
	var synced sql.NullInt64
	var syncErr sql.NullString
	err := row.Scan(&f.ID, &f.Kind, &f.Mode, &f.URL, &f.Account, &f.Token, &f.WebhookSecret, &f.PollMinutes,
		&f.CreatedBy, &f.CreatedAt, &synced, &syncErr)
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrNotFound
	}
	f.SyncedAt, f.SyncError = num(synced), text(syncErr)
	return f, err
}

func LoadForge(ctx context.Context, q Q, id int64) (Forge, error) {
	return scanForge(q.QueryRowContext(ctx, `SELECT `+forgeColumns+` FROM forges WHERE id = ?`, id))
}

func ListForges(ctx context.Context, q Q) ([]Forge, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+forgeColumns+` FROM forges ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Forge
	for rows.Next() {
		f, err := scanForge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func DeleteForge(ctx context.Context, q Q, id int64) (string, error) {
	var url string
	err := q.QueryRowContext(ctx, `DELETE FROM forges WHERE id = ? RETURNING url`, id).Scan(&url)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return url, err
}

func MarkSynced(ctx context.Context, q Q, id, at int64, syncErr string) error {
	_, err := q.ExecContext(ctx, `UPDATE forges SET synced_at = ?, sync_error = ? WHERE id = ?`,
		at, null(syncErr), id)
	return err
}

type PullRequest struct {
	ID        int64  `json:"id"`
	Remote    string `json:"-"`
	Repo      string `json:"repo"`
	Number    int64  `json:"number"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	State     string `json:"state"`
	Author    string `json:"author"`
	UpdatedAt int64  `json:"updatedAt"`
	Manual    bool   `json:"manual,omitempty"`
}

func (p PullRequest) Ref() string { return p.Repo + "#" + strconv.FormatInt(p.Number, 10) }

func PullRequestByRemote(ctx context.Context, q Q, remote string) (id, updatedAt int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT id, updated_at FROM pull_requests WHERE remote = ?`, remote).Scan(&id, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	return id, updatedAt, err
}

func UpsertPullRequest(ctx context.Context, q Q, p PullRequest) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `
		INSERT INTO pull_requests (remote, repo, number, title, url, state, author, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (remote) DO UPDATE SET
		  repo = excluded.repo, number = excluded.number,
		  title = excluded.title, url = excluded.url, state = excluded.state,
		  author = excluded.author, updated_at = excluded.updated_at
		WHERE excluded.updated_at >= pull_requests.updated_at
		RETURNING id`,
		p.Remote, p.Repo, p.Number, p.Title, p.URL, p.State, p.Author, p.UpdatedAt).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func PullRequestItems(ctx context.Context, q Q, prID int64) (map[int64]int64, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT i.id, i.team_id FROM item_pull_requests ip JOIN items i ON i.id = ip.item_id
		WHERE ip.pull_request_id = ?`, prID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var id, team int64
		if err := rows.Scan(&id, &team); err != nil {
			return nil, err
		}
		out[id] = team
	}
	return out, rows.Err()
}

func LinkPullRequest(ctx context.Context, q Q, itemID, prID int64) error {
	_, err := q.ExecContext(ctx,
		`INSERT OR IGNORE INTO item_pull_requests (item_id, pull_request_id) VALUES (?, ?)`, itemID, prID)
	return err
}

func UnlinkPullRequest(ctx context.Context, q Q, itemID, prID int64) error {
	_, err := q.ExecContext(ctx,
		`DELETE FROM item_pull_requests WHERE item_id = ? AND pull_request_id = ?`, itemID, prID)
	return err
}

func DeletePullRequestIfUnlinked(ctx context.Context, q Q, prID int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM pull_requests WHERE id = ?
		AND NOT EXISTS (SELECT 1 FROM item_pull_requests WHERE pull_request_id = ?)`, prID, prID)
	return err
}

func ItemPullRequests(ctx context.Context, q Q, itemID int64) ([]PullRequest, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT p.id, p.repo, p.number, p.title, p.url, p.state, p.author, p.updated_at, 0
		FROM item_pull_requests ip JOIN pull_requests p ON p.id = ip.pull_request_id
		WHERE ip.item_id = ? AND NOT EXISTS (SELECT 1 FROM manual_pull_requests m WHERE m.item_id = ? AND m.url = p.url)
		UNION ALL
		SELECT id, repo, number, title, url, state, author, updated_at, 1
		FROM manual_pull_requests WHERE item_id = ? ORDER BY updated_at DESC`, itemID, itemID, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PullRequest
	for rows.Next() {
		var p PullRequest
		if err := rows.Scan(&p.ID, &p.Repo, &p.Number, &p.Title, &p.URL, &p.State, &p.Author, &p.UpdatedAt, &p.Manual); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
