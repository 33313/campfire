package core

import (
	"context"
	"errors"

	"github.com/33313/campfire/internal/store"
)

func (s *Service) InstanceCounts(ctx context.Context, a Actor) (store.InstanceCounts, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return store.InstanceCounts{}, err
	}
	n, err := store.CountInstance(ctx, s.DB.R)
	return n, mapErr(err)
}

func (s *Service) RecordInstance(ctx context.Context, a Actor, field, was, now string) error {
	return s.write(ctx, a, func(t *wtx) error {
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance", Field: field, OldValue: was, NewValue: now})
	})
}

func (s *Service) RecordRestore(ctx context.Context, by Actor, snapshot string) error {
	u, err := store.UserByUsername(ctx, s.DB.R, by.Username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if err != nil || u.ID != by.UserID || u.Deactivated {
		return s.RecordInstance(ctx, Actor{}, "snapshot_restored", "", snapshot+" by "+by.Username)
	}
	return s.RecordInstance(ctx, Actor{UserID: u.ID}, "snapshot_restored", "", snapshot)
}
