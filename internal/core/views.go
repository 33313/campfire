package core

import (
	"context"
	"strings"

	"github.com/33313/campfire/internal/store"
)

type Column struct {
	State  store.WorkState `json:"state"`
	Items  []store.Item    `json:"items"`
	Count  int             `json:"count"`
	Cursor string          `json:"cursor,omitempty"`
}

type Board struct {
	Team    store.Team `json:"team"`
	Columns []Column   `json:"columns"`
}

type Filter struct {
	Query           string  `json:"query,omitempty"`
	ViewIDs         []int64 `json:"viewIds,omitempty"`
	TZ              string  `json:"tz,omitempty"`
	HideDoneBuckets bool    `json:"-"`
}

const DoneFor = 3 * 24 * 60 * 60 * 1_000_000

func (s *Service) SuggestItems(ctx context.Context, a Actor, query string, teamID int64) ([]store.Item, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" || len(query) > 1024 {
		return []store.Item{}, nil
	}
	f := store.ItemFilter{BucketsDoneSince: s.Clock() - DoneFor}
	if teamID != 0 {
		f.TeamIDs = []int64{teamID}
	}
	return list(store.SuggestItems(ctx, s.DB.R, f, query, 6))
}

func (s *Service) Board(ctx context.Context, a Actor, teamID int64, f Filter, allDone bool, perColumn int) (*Board, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	team, err := store.TeamByID(ctx, s.DB.R, teamID)
	if err != nil {
		return nil, mapErr(err)
	}
	states, err := store.ListWorkStates(ctx, s.DB.R, teamID)
	if err != nil {
		return nil, mapErr(err)
	}
	sf, err := s.storeFilter(ctx, a, f)
	if err != nil {
		return nil, err
	}
	b := &Board{Team: team}
	for _, st := range states {
		if st.Role == store.RoleDefault || st.Role == store.RoleRejected {
			continue
		}
		var endedSince int64
		if st.Role == store.RoleFinal && !allDone {
			endedSince = s.Clock() - DoneFor
		}
		col, err := s.column(ctx, teamID, st, sf, endedSince, "", perColumn)
		if err != nil {
			return nil, err
		}
		b.Columns = append(b.Columns, col)
	}
	return b, nil
}

func (s *Service) Backlog(ctx context.Context, a Actor, teamID int64, f Filter, cursor string, limit int) (*Column, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	st, err := store.WorkStateByRole(ctx, s.DB.R, teamID, store.RoleDefault)
	if err != nil {
		return nil, mapErr(err)
	}
	sf, err := s.storeFilter(ctx, a, f)
	if err != nil {
		return nil, err
	}
	col, err := s.column(ctx, teamID, st, sf, 0, cursor, limit)
	return &col, err
}

func (s *Service) column(ctx context.Context, teamID int64, st store.WorkState, sf store.ItemFilter, endedSince int64, cursor string, limit int) (Column, error) {
	sf.TeamIDs = []int64{teamID}
	sf.EndedSince = endedSince
	sf.StateIDs = []int64{st.ID}
	items, next, err := store.ListItems(ctx, s.DB.R, sf, cursor, clampLimit(limit))
	if err != nil {
		return Column{}, mapErr(err)
	}
	if err := store.LoadLabels(ctx, s.DB.R, items); err != nil {
		return Column{}, mapErr(err)
	}
	count, err := store.CountItems(ctx, s.DB.R, sf)
	if err != nil {
		return Column{}, mapErr(err)
	}
	if items == nil {
		items = []store.Item{}
	}
	return Column{State: st, Items: items, Count: count, Cursor: next}, nil
}

type Page struct {
	Items  []store.Item `json:"items"`
	Cursor string       `json:"cursor,omitempty"`
	Total  int          `json:"total"`
}

func (s *Service) ListItems(ctx context.Context, a Actor, f Filter, cursor string, limit int) (*Page, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	sf, err := s.storeFilter(ctx, a, f)
	if err != nil {
		return nil, err
	}
	items, next, err := store.ListItems(ctx, s.DB.R, sf, cursor, clampLimit(limit))
	if err != nil {
		return nil, mapErr(err)
	}
	if err := store.LoadLabels(ctx, s.DB.R, items); err != nil {
		return nil, mapErr(err)
	}
	total, err := store.CountItems(ctx, s.DB.R, sf)
	if err != nil {
		return nil, mapErr(err)
	}
	if items == nil {
		items = []store.Item{}
	}
	return &Page{Items: items, Cursor: next, Total: total}, nil
}

const (
	ScopeParticipation = "participation"
	ScopeOwned         = "owned"
	ScopeInstance      = "instance"
)

type BucketCard struct {
	store.Item
	Progress Progress `json:"progress"`
}

func (s *Service) BucketIndex(ctx context.Context, a Actor, teamID int64, scope, cursor string, limit int, all bool) ([]BucketCard, string, error) {
	if err := requireUser(a); err != nil {
		return nil, "", err
	}
	f := store.ItemFilter{Kind: store.KindBucket}
	if !all {
		f.BucketsDoneSince = s.Clock() - DoneFor
	}
	switch scope {
	case ScopeInstance:
	case ScopeOwned:
		f.TeamIDs = []int64{teamID}
	default:
		ids, err := s.participatingBuckets(ctx, teamID)
		if err != nil {
			return nil, "", err
		}
		if len(ids) == 0 {
			return []BucketCard{}, "", nil
		}
		f.IDs = ids
	}
	items, next, err := store.ListItems(ctx, s.DB.R, f, cursor, clampLimit(limit))
	if err != nil {
		return nil, "", mapErr(err)
	}
	out := make([]BucketCard, 0, len(items))
	for _, it := range items {
		p, err := progress(ctx, s.DB.R, it.ID)
		if err != nil {
			return nil, "", err
		}
		out = append(out, BucketCard{Item: it, Progress: p})
	}
	return out, next, nil
}

func progress(ctx context.Context, q store.Q, bucketID int64) (Progress, error) {
	total, err := store.CountItems(ctx, q, store.ItemFilter{BucketIDs: []int64{bucketID}})
	if err != nil {
		return Progress{}, mapErr(err)
	}
	done, err := store.CountItems(ctx, q, store.ItemFilter{BucketIDs: []int64{bucketID},
		StateRoles: []string{store.RoleFinal, store.RoleRejected}})
	if err != nil {
		return Progress{}, mapErr(err)
	}
	accepted, err := store.CountItems(ctx, q, store.ItemFilter{BucketIDs: []int64{bucketID},
		ExcludeRoles: []string{store.RoleDefault, store.RoleFinal, store.RoleRejected}})
	if err != nil {
		return Progress{}, mapErr(err)
	}
	return Progress{Done: done, Accepted: accepted, Total: total}, nil
}

func (s *Service) participatingBuckets(ctx context.Context, teamID int64) ([]int64, error) {
	rows, err := s.DB.R.QueryContext(ctx, `
		SELECT id FROM items WHERE kind = 'bucket' AND team_id = ?
		UNION
		SELECT DISTINCT t.bucket_id FROM items t
		WHERE t.team_id = ? AND t.bucket_id IS NOT NULL`, teamID, teamID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type TeamGroup struct {
	Team  store.Team   `json:"team"`
	Items []store.Item `json:"items"`
}

func (s *Service) BucketContents(ctx context.Context, a Actor, bucketID int64) ([]TeamGroup, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	items, _, err := store.ListItems(ctx, s.DB.R,
		store.ItemFilter{BucketIDs: []int64{bucketID}}, "", 500)
	if err != nil {
		return nil, mapErr(err)
	}
	if err := store.LoadLabels(ctx, s.DB.R, items); err != nil {
		return nil, mapErr(err)
	}
	var groups []TeamGroup
	index := map[int64]int{}
	for _, it := range items {
		i, ok := index[it.TeamID]
		if !ok {
			team, err := store.TeamByID(ctx, s.DB.R, it.TeamID)
			if err != nil {
				return nil, mapErr(err)
			}
			groups = append(groups, TeamGroup{Team: team})
			i = len(groups) - 1
			index[it.TeamID] = i
		}
		groups[i].Items = append(groups[i].Items, it)
	}
	return list(groups, nil)
}
