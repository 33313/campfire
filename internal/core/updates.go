package core

import (
	"context"

	"github.com/33313/campfire/internal/store"
)

// AutomaticUpdates says whether a checked release is installed without
// waiting for an administrator (DEV-172).
func (s *Service) AutomaticUpdates(ctx context.Context) (bool, error) {
	on, set, err := store.AutomaticUpdates(ctx, s.DB.R)
	if err != nil || !set {
		return s.AutomaticUpdatesDefault, mapErr(err)
	}
	return on, nil
}

func (s *Service) SetAutomaticUpdates(ctx context.Context, a Actor, on bool) error {
	if err := RequireInstanceAdmin(a); err != nil {
		return err
	}
	return s.write(ctx, a, func(t *wtx) error {
		was, set, err := store.AutomaticUpdates(ctx, t.Tx)
		if err != nil {
			return err
		}
		if !set {
			was = s.AutomaticUpdatesDefault
		}
		if err := store.SetAutomaticUpdates(ctx, t.Tx, on); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance", Field: "automatic_updates",
			OldValue: onOff(was), NewValue: onOff(on)})
	})
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
