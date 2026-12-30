package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	KindTicket = "ticket"
	KindBucket = "bucket"
)

const (
	ReasonCancelled = "cancelled"
	ReasonDuplicate = "duplicate"
)

var BucketIcons = []string{
	"flag", "bookmark", "milestone", "target", "rocket", "hourglass", "chart", "inbox", "archive", "trophy",
	"lens", "bolt", "star", "sparkle", "bell", "heart", "chat", "bulb", "coin", "key", "lock",
	"check", "bug", "wrench", "pen", "page", "code", "terminal", "database", "beaker", "box", "layers",
	"flame", "tent", "mountain", "leaf", "sun", "moon", "globe", "map", "anchor", "home",
}

var BucketIconGroups = []string{"planning", "signals", "work", "places"}

const DefaultBucketIcon = "bookmark"

var BucketColours = []string{
	"amber", "straw", "olive", "moss", "sage", "teal", "sky", "steel",
	"dusk", "plum", "mauve", "rose", "rust", "sand", "stone", "slate",
}

func valid(set []string, v string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}

func ValidIcon(icon string) bool { return valid(BucketIcons, icon) }

func ValidColour(colour string) bool { return valid(BucketColours, colour) }

func Identifier(shortCode string, number int64) string {
	return shortCode + "-" + strconv.FormatInt(number, 10)
}

func ParseIdentifier(s string) (shortCode string, number int64, ok bool) {
	i := strings.LastIndex(s, "-")
	if i <= 0 || i == len(s)-1 {
		return "", 0, false
	}
	n, err := strconv.ParseInt(s[i+1:], 10, 64)
	if err != nil || n <= 0 {
		return "", 0, false
	}
	return s[:i], n, true
}

type Item struct {
	ID           int64  `json:"id"`
	Kind         string `json:"kind"`
	Identifier   string `json:"identifier"`
	OriginTeamID int64  `json:"originTeamId"`
	Number       int64  `json:"number"`
	TeamID       int64  `json:"teamId"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	ReporterID   int64  `json:"reporterId"`
	AssigneeID   int64  `json:"assigneeId,omitempty"`
	Priority     int64  `json:"priority"`
	Icon         string `json:"icon,omitempty"`
	Color        string `json:"color,omitempty"`
	BucketID     int64  `json:"bucketId,omitempty"`
	StateID      int64  `json:"stateId"`
	PlannedEnd   string `json:"plannedEnd,omitempty"`
	ActualStart  int64  `json:"actualStart,omitempty"`
	ActualEnd    int64  `json:"actualEnd,omitempty"`
	RejectReason string `json:"rejectReason,omitempty"`
	RejectNote   string `json:"rejectNote,omitempty"`
	Rank         string `json:"rank"`
	Version      int64  `json:"version"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`

	TeamShortCode    string   `json:"teamShortCode,omitempty"`
	StateName        string   `json:"stateName,omitempty"`
	StateRole        string   `json:"stateRole,omitempty"`
	ReporterName     string   `json:"reporterName,omitempty"`
	AssigneeName     string   `json:"assigneeName,omitempty"`
	BucketIdentifier string   `json:"bucketIdentifier,omitempty"`
	BucketTitle      string   `json:"bucketTitle,omitempty"`
	BucketIcon       string   `json:"bucketIcon,omitempty"`
	BucketColor      string   `json:"bucketColor,omitempty"`
	Labels           []string `json:"labels,omitempty"`

	rankEpoch int64
}

const itemColumns = `i.id, i.kind, i.origin_team_id, i.number, i.team_id, i.title, i.description,
	i.reporter_id, i.assignee_id, i.priority, i.icon, i.color, i.bucket_id, i.state_id, i.planned_end,
	i.actual_start, i.actual_end, i.reject_reason, i.reject_note, i.rank, i.version,
	i.created_at, i.updated_at,
	ot.short_code, t.short_code, s.name, s.role, s.rank_epoch, rep.username, asg.username,
	b.number, bt.short_code, b.title, b.icon, b.color`

const itemJoins = `
	FROM items i
	JOIN teams ot ON ot.id = i.origin_team_id
	JOIN teams t ON t.id = i.team_id
	JOIN work_states s ON s.id = i.state_id
	JOIN users rep ON rep.id = i.reporter_id
	LEFT JOIN users asg ON asg.id = i.assignee_id
	LEFT JOIN items b ON b.id = i.bucket_id
	LEFT JOIN teams bt ON bt.id = b.origin_team_id`

func scanItem(row scanner) (Item, error) {
	var it Item
	var assignee, bucket, actualStart, actualEnd, bucketNumber sql.NullInt64
	var icon, colour, plannedEnd, reason, note sql.NullString
	var originCode, stateRole, assigneeName sql.NullString
	var bucketCode, bucketTitle, bucketIcon, bucketColour sql.NullString
	err := row.Scan(&it.ID, &it.Kind, &it.OriginTeamID, &it.Number, &it.TeamID, &it.Title,
		&it.Description, &it.ReporterID, &assignee, &it.Priority, &icon, &colour, &bucket, &it.StateID,
		&plannedEnd, &actualStart, &actualEnd, &reason, &note, &it.Rank, &it.Version,
		&it.CreatedAt, &it.UpdatedAt,
		&originCode, &it.TeamShortCode, &it.StateName, &stateRole, &it.rankEpoch, &it.ReporterName, &assigneeName,
		&bucketNumber, &bucketCode, &bucketTitle, &bucketIcon, &bucketColour)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, err
	}
	it.AssigneeID, it.BucketID = num(assignee), num(bucket)
	it.ActualStart, it.ActualEnd = num(actualStart), num(actualEnd)
	it.Icon, it.Color, it.PlannedEnd = text(icon), text(colour), text(plannedEnd)
	it.RejectReason, it.RejectNote = text(reason), text(note)
	it.StateRole, it.AssigneeName = text(stateRole), text(assigneeName)
	it.Identifier = Identifier(text(originCode), it.Number)
	if bucketCode.Valid && bucketNumber.Valid {
		it.BucketIdentifier = Identifier(bucketCode.String, bucketNumber.Int64)
		it.BucketTitle, it.BucketIcon = text(bucketTitle), text(bucketIcon)
		it.BucketColor = text(bucketColour)
		if it.BucketIcon == "" {
			it.BucketIcon = DefaultBucketIcon
		}
	}
	return it, nil
}

func CreateItem(ctx context.Context, q Q, it Item) (Item, error) {
	number, err := NextItemNumber(ctx, q, it.OriginTeamID)
	if err != nil {
		return Item{}, err
	}
	it.Number = number
	if it.Rank == "" {
		if it.Rank, err = RankAtEnd(ctx, q, it.StateID); err != nil {
			return Item{}, err
		}
	}
	res, err := q.ExecContext(ctx, `
		INSERT INTO items (kind, origin_team_id, number, team_id, title, description,
		                   reporter_id, assignee_id, priority, icon, color, bucket_id, state_id,
		                   planned_end, actual_start, actual_end, reject_reason, reject_note,
		                   rank, version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		it.Kind, it.OriginTeamID, it.Number, it.TeamID, it.Title, it.Description,
		it.ReporterID, null(it.AssigneeID), it.Priority, null(it.Icon), null(it.Color), null(it.BucketID),
		it.StateID, null(it.PlannedEnd), null(it.ActualStart), null(it.ActualEnd),
		null(it.RejectReason), null(it.RejectNote), it.Rank, it.CreatedAt, it.UpdatedAt)
	if err != nil {
		return Item{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Item{}, err
	}
	return ItemByID(ctx, q, id)
}

func IdentifiersOf(ctx context.Context, q Q, id int64) (item, bucket string, err error) {
	var code string
	var number int64
	var bucketCode sql.NullString
	var bucketNumber sql.NullInt64
	err = q.QueryRowContext(ctx, `
		SELECT ot.short_code, i.number, bt.short_code, b.number FROM items i
		JOIN teams ot ON ot.id = i.origin_team_id
		LEFT JOIN items b ON b.id = CASE i.kind WHEN 'bucket' THEN i.id ELSE i.bucket_id END
		LEFT JOIN teams bt ON bt.id = b.origin_team_id
		WHERE i.id = ?`, id).Scan(&code, &number, &bucketCode, &bucketNumber)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	if bucketCode.Valid {
		bucket = Identifier(bucketCode.String, bucketNumber.Int64)
	}
	return Identifier(code, number), bucket, nil
}

func ItemByID(ctx context.Context, q Q, id int64) (Item, error) {
	return scanItem(q.QueryRowContext(ctx, `SELECT `+itemColumns+itemJoins+` WHERE i.id = ?`, id))
}

func ItemByIdentifier(ctx context.Context, q Q, identifier string) (Item, error) {
	code, number, ok := ParseIdentifier(identifier)
	if !ok {
		return Item{}, ErrNotFound
	}
	return scanItem(q.QueryRowContext(ctx, `SELECT `+itemColumns+itemJoins+`
		WHERE ot.short_code_folded = ? AND i.number = ?`, Fold(code), number))
}

var ErrConflict = errors.New("the item changed while you were editing it")

func UpdateItem(ctx context.Context, q Q, it *Item) error {
	res, err := q.ExecContext(ctx, `
		UPDATE items SET title = ?, description = ?, assignee_id = ?, priority = ?, icon = ?,
		                 color = ?, bucket_id = ?, state_id = ?, planned_end = ?, actual_start = ?,
		                 actual_end = ?, reject_reason = ?, reject_note = ?, rank = ?,
		                 team_id = ?, version = version + 1, updated_at = ?
		WHERE id = ? AND version = ?`,
		it.Title, it.Description, null(it.AssigneeID), it.Priority, null(it.Icon),
		null(it.Color), null(it.BucketID), it.StateID, null(it.PlannedEnd), null(it.ActualStart),
		null(it.ActualEnd), null(it.RejectReason), null(it.RejectNote), it.Rank,
		it.TeamID, it.UpdatedAt, it.ID, it.Version)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrConflict
	}
	it.Version++
	return nil
}

func SetDescription(ctx context.Context, q Q, id int64, description string) error {
	_, err := q.ExecContext(ctx, `UPDATE items SET description=? WHERE id=?`, description, id)
	return err
}

func DeleteItem(ctx context.Context, q Q, id int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM items WHERE id = ?`, id)
	return err
}

func BucketsTitled(ctx context.Context, q Q, title string) (ids []int64, identifiers []string, err error) {
	rows, err := q.QueryContext(ctx, `
		SELECT i.id, ot.short_code || '-' || i.number, i.title FROM items i
		JOIN teams ot ON ot.id = i.origin_team_id
		WHERE i.kind = 'bucket'`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var identifier, found string
		if err := rows.Scan(&id, &identifier, &found); err != nil {
			return nil, nil, err
		}
		if Fold(found) == Fold(title) {
			ids, identifiers = append(ids, id), append(identifiers, identifier)
		}
	}
	return ids, identifiers, rows.Err()
}

func ParticipatingBuckets(ctx context.Context, q Q, teamID int64) ([]int64, error) {
	return idsOf(ctx, q, `
		SELECT id FROM items WHERE kind = 'bucket' AND team_id = ?
		UNION
		SELECT DISTINCT t.bucket_id FROM items t
		WHERE t.team_id = ? AND t.bucket_id IS NOT NULL`, teamID, teamID)
}

func BucketImpact(ctx context.Context, q Q, bucketID int64) (items, teams int, err error) {
	err = q.QueryRowContext(ctx,
		`SELECT count(*), count(DISTINCT team_id) FROM items WHERE bucket_id = ?`, bucketID).
		Scan(&items, &teams)
	return
}

func shortRank(ctx context.Context, q Q, stateID int64, place func() (string, error)) (string, error) {
	rank, err := place()
	if err != nil || len(rank) <= MaxRank {
		return rank, err
	}
	if err := respaceRanks(ctx, q, stateID); err != nil {
		return "", err
	}
	return place()
}

func respaceRanks(ctx context.Context, q Q, stateID int64) error {
	ids, err := idsOf(ctx, q, `SELECT id FROM items WHERE state_id = ? ORDER BY rank, id`, stateID)
	if err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `UPDATE items SET rank = '-' || rank WHERE state_id = ?`, stateID); err != nil {
		return err
	}
	for i, id := range ids {
		if _, err := q.ExecContext(ctx, `UPDATE items SET rank = ? WHERE id = ?`, rankAt(rankMiddle+i), id); err != nil {
			return err
		}
	}
	_, err = q.ExecContext(ctx, `UPDATE work_states SET rank_epoch = rank_epoch + 1 WHERE id = ?`, stateID)
	return err
}

func respaceEveryState(ctx context.Context, q Q) error {
	states, err := idsOf(ctx, q, `SELECT id FROM work_states`)
	if err != nil {
		return err
	}
	for _, id := range states {
		if err := respaceRanks(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

func idsOf(ctx context.Context, q Q, query string, args ...any) ([]int64, error) {
	return queryList(ctx, q, func(row scanner) (int64, error) {
		var id int64
		err := row.Scan(&id)
		return id, err
	}, query, args...)
}

func RankAtEnd(ctx context.Context, q Q, stateID int64) (string, error) {
	return shortRank(ctx, q, stateID, func() (string, error) {
		var last sql.NullString
		if err := q.QueryRowContext(ctx,
			`SELECT max(rank) FROM items WHERE state_id = ?`, stateID).Scan(&last); err != nil {
			return "", err
		}
		return RankBetween(text(last), "")
	})
}

func RankBetweenItems(ctx context.Context, q Q, stateID, afterID, beforeID int64) (string, error) {
	if afterID == 0 && beforeID == 0 {
		return RankAtEnd(ctx, q, stateID)
	}
	return shortRank(ctx, q, stateID, func() (string, error) {
		return rankBetweenItems(ctx, q, stateID, afterID, beforeID)
	})
}

func rankBetweenItems(ctx context.Context, q Q, stateID, afterID, beforeID int64) (string, error) {
	rankOf := func(id int64) (string, error) {
		if id == 0 {
			return "", nil
		}
		var r string
		var state int64
		err := q.QueryRowContext(ctx, `SELECT rank, state_id FROM items WHERE id = ?`, id).Scan(&r, &state)
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		if err != nil {
			return "", err
		}
		if state != stateID {
			return "", fmt.Errorf("neighbour %d is not in that column", id)
		}
		return r, nil
	}
	lo, err := rankOf(afterID)
	if err != nil {
		return "", err
	}
	hi, err := rankOf(beforeID)
	if err != nil {
		return "", err
	}
	return RankBetween(lo, hi)
}

func RankAfterExisting(ctx context.Context, q Q, stateID, afterID int64) (string, error) {
	return shortRank(ctx, q, stateID, func() (string, error) {
		return rankAfterExisting(ctx, q, stateID, afterID)
	})
}

func rankAfterExisting(ctx context.Context, q Q, stateID, afterID int64) (string, error) {
	lo := ""
	if afterID != 0 {
		if err := q.QueryRowContext(ctx,
			`SELECT rank FROM items WHERE id = ?`, afterID).Scan(&lo); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return "", ErrNotFound
			}
			return "", err
		}
	}
	var hi sql.NullString
	if err := q.QueryRowContext(ctx,
		`SELECT min(rank) FROM items WHERE state_id = ? AND rank > ?`, stateID, lo).Scan(&hi); err != nil {
		return "", err
	}
	return RankBetween(lo, text(hi))
}

type ItemFilter struct {
	IDs              []int64
	Kind             string
	TeamIDs          []int64
	StateIDs         []int64
	BucketIDs        []int64
	Text             string
	Where            string
	WhereArgs        []any
	EndedSince       int64
	BucketsDoneSince int64
	ThroughID        int64
	NoDescriptions   bool
}

func (f ItemFilter) columns() string {
	if f.NoDescriptions {
		return strings.Replace(itemColumns, "i.description", "''", 1)
	}
	return itemColumns
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func (f ItemFilter) where() (string, []any) {
	var w []string
	var args []any
	add := func(col string, vals []int64) {
		if len(vals) == 0 {
			return
		}
		w = append(w, col+" IN ("+placeholders(len(vals))+")")
		for _, v := range vals {
			args = append(args, v)
		}
	}
	if f.Kind != "" {
		w = append(w, "i.kind = ?")
		args = append(args, f.Kind)
	}
	add("i.id", f.IDs)
	add("i.team_id", f.TeamIDs)
	add("i.state_id", f.StateIDs)
	add("i.bucket_id", f.BucketIDs)
	if f.EndedSince > 0 {
		w = append(w, "(i.actual_end IS NULL OR i.actual_end >= ?)")
		args = append(args, f.EndedSince)
	}
	if f.BucketsDoneSince > 0 {
		w = append(w, "(i.kind <> ? OR COALESCE(s.role, '') NOT IN (?, ?)"+
			" OR (s.role = ? AND (i.actual_end IS NULL OR i.actual_end >= ?)))")
		args = append(args, KindBucket, RoleRejected, RoleFinal, RoleFinal, f.BucketsDoneSince)
	}
	if f.ThroughID != 0 {
		w = append(w, "i.rank <= (SELECT last.rank FROM items last WHERE last.id = ? AND last.state_id = i.state_id)")
		args = append(args, f.ThroughID)
	}
	if f.Text != "" {
		w = append(w, suggestionScore+" > 0")
		args = append(args, f.Text)
	}
	if f.Where != "" {
		w = append(w, f.Where)
		args = append(args, f.WhereArgs...)
	}
	if len(w) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(w, " AND "), args
}

var ErrStaleCursor = errors.New("this page of the list has expired; load the list again")

func rankCursor(it Item) string { return strconv.FormatInt(it.rankEpoch, 10) + "." + it.Rank }

func parseRankCursor(cursor string) (epoch int64, rank string, err error) {
	head, rank, ok := strings.Cut(cursor, ".")
	if epoch, err = strconv.ParseInt(head, 10, 64); !ok || err != nil {
		return 0, "", ErrStaleCursor
	}
	return epoch, rank, nil
}

func ListItems(ctx context.Context, q Q, f ItemFilter, cursor string, limit int) (items []Item, next string, err error) {
	clause, args := f.where()
	byRank := len(f.StateIDs) == 1
	continuing := byRank && cursor != ""
	var epoch int64
	if continuing {
		if epoch, cursor, err = parseRankCursor(cursor); err != nil {
			return nil, "", err
		}
	}

	order := " ORDER BY i.rank, i.id LIMIT ?"
	if !byRank {
		order = " ORDER BY i.id DESC LIMIT ?"
	}
	if cursor != "" {
		cond := " AND i.rank > ?"
		if !byRank {
			cond = " AND i.id < ?"
		}
		if clause == "" {
			cond = strings.Replace(cond, " AND ", " WHERE ", 1)
		}
		clause += cond
		args = append(args, cursor)
	}
	args = append(args, limit)

	items, err = queryList(ctx, q, scanItem, `SELECT `+f.columns()+itemJoins+clause+order, args...)
	if err != nil {
		return nil, "", err
	}
	if continuing {
		var now int64
		if err := q.QueryRowContext(ctx,
			`SELECT rank_epoch FROM work_states WHERE id = ?`, f.StateIDs[0]).Scan(&now); err != nil {
			return nil, "", err
		}
		if now != epoch {
			return nil, "", ErrStaleCursor
		}
	}
	if len(items) == limit && limit > 0 {
		last := items[len(items)-1]
		if byRank {
			next = rankCursor(last)
		} else {
			next = strconv.FormatInt(last.ID, 10)
		}
	}
	return items, next, nil
}

type StateName struct {
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
}

func StateNames(ctx context.Context, q Q, f ItemFilter) ([]StateName, error) {
	clause, args := f.where()
	return queryList(ctx, q, func(row scanner) (StateName, error) {
		var n StateName
		err := row.Scan(&n.Name, &n.Role)
		return n, err
	}, `SELECT min(s.name), COALESCE(max(s.role), '')`+itemJoins+clause+`
		GROUP BY s.name_folded ORDER BY s.name_folded`, args...)
}

func CountItems(ctx context.Context, q Q, f ItemFilter) (int, error) {
	clause, args := f.where()
	var n int
	err := q.QueryRowContext(ctx, `SELECT count(*)`+itemJoins+clause, args...).Scan(&n)
	return n, err
}

type Progress struct {
	Done     int `json:"done"`
	Accepted int `json:"accepted"`
	Total    int `json:"total"`
}

func BucketProgress(ctx context.Context, q Q, buckets []Item) (map[int64]Progress, error) {
	if len(buckets) == 0 {
		return nil, nil
	}
	args := []any{RoleFinal, RoleRejected, RoleDefault, RoleFinal, RoleRejected}
	for _, b := range buckets {
		args = append(args, b.ID)
	}
	rows, err := q.QueryContext(ctx, `SELECT i.bucket_id,
 count(*) FILTER (WHERE s.role IN (?,?)),
 count(*) FILTER (WHERE s.role IS NULL OR s.role NOT IN (?,?,?)),
 count(*) FROM items i JOIN work_states s ON s.id=i.state_id
 WHERE i.bucket_id IN (`+placeholders(len(buckets))+`) GROUP BY i.bucket_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := make(map[int64]Progress, len(buckets))
	for rows.Next() {
		var id int64
		var p Progress
		if err := rows.Scan(&id, &p.Done, &p.Accepted, &p.Total); err != nil {
			return nil, err
		}
		counts[id] = p
	}
	return counts, rows.Err()
}
