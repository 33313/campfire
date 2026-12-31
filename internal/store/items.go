package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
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

func ValidIcon(icon string) bool { return slices.Contains(BucketIcons, icon) }

func ValidColour(colour string) bool { return slices.Contains(BucketColours, colour) }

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
	i.reporter_id, coalesce(i.assignee_id, 0), i.priority, coalesce(i.icon, ''), coalesce(i.color, ''),
	coalesce(i.bucket_id, 0), i.state_id, coalesce(i.planned_end, ''), coalesce(i.actual_start, 0),
	coalesce(i.actual_end, 0), coalesce(i.reject_reason, ''), coalesce(i.reject_note, ''), i.rank, i.version,
	i.created_at, i.updated_at, ot.short_code || '-' || i.number, t.short_code, s.name, coalesce(s.role, ''),
	s.rank_epoch, rep.username, coalesce(asg.username, ''), coalesce(bt.short_code || '-' || b.number, ''),
	coalesce(b.title, ''), coalesce(b.icon, ''), coalesce(b.color, ''), `

const itemLabels = `(SELECT json_group_array(l.name ORDER BY l.name_folded)
	FROM item_labels il JOIN labels l ON l.id = il.label_id WHERE il.item_id = i.id)`

const filterJoins = `
	FROM items i
	JOIN teams ot ON ot.id = i.origin_team_id
	JOIN work_states s ON s.id = i.state_id`

const itemJoins = filterJoins + `
	JOIN teams t ON t.id = i.team_id
	JOIN users rep ON rep.id = i.reporter_id
	LEFT JOIN users asg ON asg.id = i.assignee_id
	LEFT JOIN items b ON b.id = i.bucket_id
	LEFT JOIN teams bt ON bt.id = b.origin_team_id`

func scanItem(row scanner) (Item, error) {
	var it Item
	err := row.Scan(&it.ID, &it.Kind, &it.OriginTeamID, &it.Number, &it.TeamID, &it.Title,
		&it.Description, &it.ReporterID, &it.AssigneeID, &it.Priority, &it.Icon, &it.Color, &it.BucketID, &it.StateID,
		&it.PlannedEnd, &it.ActualStart, &it.ActualEnd, &it.RejectReason, &it.RejectNote, &it.Rank, &it.Version,
		&it.CreatedAt, &it.UpdatedAt, &it.Identifier, &it.TeamShortCode, &it.StateName, &it.StateRole,
		&it.rankEpoch, &it.ReporterName, &it.AssigneeName, &it.BucketIdentifier, &it.BucketTitle,
		&it.BucketIcon, &it.BucketColor, (*jsonArray[string])(&it.Labels))
	if it.BucketIdentifier != "" && it.BucketIcon == "" {
		it.BucketIcon = DefaultBucketIcon
	}
	return it, rowError(err)
}

func CreateItem(ctx context.Context, q Q, it Item) (ItemRef, error) {
	var code string
	err := q.QueryRowContext(ctx, `UPDATE teams SET next_number = next_number + 1
		WHERE id = ? RETURNING short_code, next_number - 1`, it.OriginTeamID).Scan(&code, &it.Number)
	if err != nil {
		return ItemRef{}, rowError(err)
	}
	it.Identifier = Identifier(code, it.Number)
	if it.Rank == "" {
		if it.Rank, err = RankAtEnd(ctx, q, it.StateID); err != nil {
			return ItemRef{}, err
		}
	}
	it.ID, err = insertedID(q.ExecContext(ctx, `
		INSERT INTO items (kind, origin_team_id, number, team_id, title, description,
		                   reporter_id, assignee_id, priority, icon, color, bucket_id, state_id,
		                   planned_end, actual_start, actual_end, reject_reason, reject_note,
		                   rank, version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		it.Kind, it.OriginTeamID, it.Number, it.TeamID, it.Title, it.Description,
		it.ReporterID, null(it.AssigneeID), it.Priority, null(it.Icon), null(it.Color), null(it.BucketID),
		it.StateID, null(it.PlannedEnd), null(it.ActualStart), null(it.ActualEnd),
		null(it.RejectReason), null(it.RejectNote), it.Rank, it.CreatedAt, it.UpdatedAt))
	return it.Ref(), err
}

func IdentifiersOf(ctx context.Context, q Q, id int64) (item, bucket string, err error) {
	err = q.QueryRowContext(ctx, `
		SELECT ot.short_code || '-' || i.number, coalesce(bt.short_code || '-' || b.number, '') FROM items i
		JOIN teams ot ON ot.id = i.origin_team_id
		LEFT JOIN items b ON b.id = CASE i.kind WHEN 'bucket' THEN i.id ELSE i.bucket_id END
		LEFT JOIN teams bt ON bt.id = b.origin_team_id
		WHERE i.id = ?`, id).Scan(&item, &bucket)
	return item, bucket, rowError(err)
}

func ItemWithLabels(ctx context.Context, q Q, id int64) (Item, error) {
	return scanItem(q.QueryRowContext(ctx, `SELECT `+itemColumns+itemLabels+itemJoins+` WHERE i.id = ?`, id))
}

func ItemByID(ctx context.Context, q Q, id int64) (Item, error) {
	return scanItem(q.QueryRowContext(ctx, `SELECT `+itemColumns+`NULL`+itemJoins+` WHERE i.id = ?`, id))
}

type ItemRef struct {
	ID, TeamID       int64
	Kind, Identifier string
}

func (it *Item) Ref() ItemRef {
	return ItemRef{ID: it.ID, TeamID: it.TeamID, Kind: it.Kind, Identifier: it.Identifier}
}

const itemRefQuery = `SELECT i.id, i.team_id, i.kind, ot.short_code || '-' || i.number
	FROM items i JOIN teams ot ON ot.id = i.origin_team_id`

func scanItemRef(row scanner) (ItemRef, error) {
	var ref ItemRef
	err := row.Scan(&ref.ID, &ref.TeamID, &ref.Kind, &ref.Identifier)
	return ref, rowError(err)
}

func ItemRefByID(ctx context.Context, q Q, id int64) (ItemRef, error) {
	return scanItemRef(q.QueryRowContext(ctx, itemRefQuery+` WHERE i.id = ?`, id))
}

func ItemByIdentifier(ctx context.Context, q Q, identifier string) (ItemRef, error) {
	code, number, ok := ParseIdentifier(identifier)
	if !ok {
		return ItemRef{}, ErrNotFound
	}
	return scanItemRef(q.QueryRowContext(ctx, itemRefQuery+`
		WHERE ot.short_code_folded = ? AND i.number = ?`, Fold(code), number))
}

var ErrConflict = errors.New("the item changed while you were editing it")

func UpdateItem(ctx context.Context, q Q, it *Item) error {
	err := requireCurrentVersion(q.ExecContext(ctx, `
		UPDATE items SET title = ?, description = ?, assignee_id = ?, priority = ?, icon = ?,
		                 color = ?, bucket_id = ?, state_id = ?, planned_end = ?, actual_start = ?,
		                 actual_end = ?, reject_reason = ?, reject_note = ?, rank = ?,
		                 team_id = ?, version = version + 1, updated_at = ?
		WHERE id = ? AND version = ?`,
		it.Title, it.Description, null(it.AssigneeID), it.Priority, null(it.Icon),
		null(it.Color), null(it.BucketID), it.StateID, null(it.PlannedEnd), null(it.ActualStart),
		null(it.ActualEnd), null(it.RejectReason), null(it.RejectNote), it.Rank,
		it.TeamID, it.UpdatedAt, it.ID, it.Version))
	if err != nil {
		return err
	}
	it.Version++
	return nil
}

func SetDescription(ctx context.Context, q Q, id int64, description string) error {
	_, err := q.ExecContext(ctx, `UPDATE items SET description=? WHERE id=?`, description, id)
	return err
}

func EmptyBucket(ctx context.Context, q Q, bucketID, now int64) ([]ItemRef, error) {
	tickets, err := queryList(ctx, q, scanItemRef, `UPDATE items SET bucket_id = NULL, updated_at = ?, version = version + 1
		WHERE bucket_id = ?
		RETURNING id, team_id, kind, (SELECT short_code FROM teams WHERE id = items.origin_team_id) || '-' || number`, now, bucketID)
	slices.SortFunc(tickets, func(a, b ItemRef) int { return cmp.Compare(b.ID, a.ID) })
	return tickets, err
}

func DeleteItem(ctx context.Context, q Q, id int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM items WHERE id = ?`, id)
	return err
}

func BucketsTitled(ctx context.Context, q Q, title string) (ids []int64, identifiers []string, err error) {
	rows, err := q.QueryContext(ctx, `
		SELECT i.id, ot.short_code || '-' || i.number FROM items i
		JOIN teams ot ON ot.id = i.origin_team_id
		WHERE i.kind = 'bucket' AND campfire_fold(i.title) = ?`, Fold(title))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var identifier string
		if err := rows.Scan(&id, &identifier); err != nil {
			return nil, nil, err
		}
		ids, identifiers = append(ids, id), append(identifiers, identifier)
	}
	return ids, identifiers, rows.Err()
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
	ParticipatingTeamID *int64
	Kind                string
	TeamID              *int64
	StateID             *int64
	BucketID            *int64
	Text                string
	Where               string
	WhereArgs           []any
	EndedSince          int64
	BucketsDoneSince    int64
	ThroughID           int64
	NoDescriptions      bool
	WithLabels          bool
}

func (f ItemFilter) columns() string {
	cols := itemColumns
	if f.NoDescriptions {
		cols = strings.Replace(cols, "i.description", "''", 1)
	}
	if f.WithLabels {
		return cols + itemLabels
	}
	return cols + "NULL"
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func (f ItemFilter) where() (string, []any) {
	var w []string
	var args []any
	add := func(col string, id *int64) {
		if id != nil {
			w = append(w, col+" = ?")
			args = append(args, *id)
		}
	}
	if f.Kind != "" {
		w = append(w, "i.kind = ?")
		args = append(args, f.Kind)
	}
	add("i.team_id", f.TeamID)
	add("i.state_id", f.StateID)
	add("i.bucket_id", f.BucketID)
	if team := f.ParticipatingTeamID; team != nil {
		w = append(w, `i.id IN (
			SELECT id FROM items WHERE kind = 'bucket' AND team_id = ?
			UNION ALL
			SELECT bucket_id FROM items WHERE team_id = ? AND bucket_id IS NOT NULL)`)
		args = append(args, *team, *team)
	}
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
		args = append(args, foldText(f.Text))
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
	byRank := f.StateID != nil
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
			`SELECT rank_epoch FROM work_states WHERE id = ?`, *f.StateID).Scan(&now); err != nil {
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
	}, `SELECT min(s.name), COALESCE(max(s.role), '')`+filterJoins+clause+`
		GROUP BY s.name_folded ORDER BY s.name_folded`, args...)
}

func CountItems(ctx context.Context, q Q, f ItemFilter) (int, error) {
	clause, args := f.where()
	from := filterJoins
	if f.Where == "" && f.Text == "" && f.BucketsDoneSince == 0 {
		from = " FROM items i"
	}
	var n int
	err := q.QueryRowContext(ctx, `SELECT count(*)`+from+clause, args...).Scan(&n)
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
		count(*) FILTER (WHERE s.role IN (?, ?)),
		count(*) FILTER (WHERE s.role IS NULL OR s.role NOT IN (?, ?, ?)),
		count(*) FROM items i JOIN work_states s ON s.id = i.state_id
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
