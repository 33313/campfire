package core

import (
	"context"

	"github.com/33313/campfire/internal/store"
)

func (s *Service) InstanceCounts(ctx context.Context, a Actor) (store.InstanceCounts, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return store.InstanceCounts{}, err
	}
	n, err := store.CountInstance(ctx, s.DB.R)
	return n, mapErr(err)
}
