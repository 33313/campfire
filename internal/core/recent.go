package core

import (
	"context"

	"github.com/33313/campfire/internal/store"
)

type Recent[T any] struct {
	Entries []T `json:"entries"`
	Total   int `json:"total"`
}

type Window struct {
	Before int64
	From   int64
	Limit  int
}

func (s *Service) RecentComments(ctx context.Context, a Actor, itemID int64, w Window) (*Recent[store.Comment], error) {
	return recent(ctx, s, a, itemID, w, store.CountComments, store.NewestComments)
}

func (s *Service) ItemHistory(ctx context.Context, a Actor, itemID int64, w Window) (*Recent[store.Event], error) {
	return recent(ctx, s, a, itemID, w, store.CountItemEvents,
		func(ctx context.Context, q store.Q, itemID, before int64, limit int) ([]store.Event, error) {
			return store.ListEvents(ctx, q, store.EventFilter{ItemID: itemID}, before, limit)
		})
}

func recent[T any](ctx context.Context, s *Service, a Actor, itemID int64, w Window,
	countFrom func(ctx context.Context, q store.Q, itemID, from int64) (int, error),
	newest func(ctx context.Context, q store.Q, itemID, before int64, limit int) ([]T, error),
) (*Recent[T], error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	tx, err := s.DB.R.BeginTx(ctx, nil)
	if err != nil {
		return nil, mapErr(err)
	}
	defer tx.Rollback()
	total, err := countFrom(ctx, tx, itemID, 0)
	if err != nil {
		return nil, mapErr(err)
	}
	limit := clampLimit(w.Limit)
	if w.From > 0 {
		held, err := countFrom(ctx, tx, itemID, w.From)
		if err != nil {
			return nil, mapErr(err)
		}
		if held > 0 {
			limit = held
		}
	}
	entries, err := list(newest(ctx, tx, itemID, w.Before, limit))
	if err != nil {
		return nil, mapErr(err)
	}
	return &Recent[T]{Entries: entries, Total: total}, nil
}
