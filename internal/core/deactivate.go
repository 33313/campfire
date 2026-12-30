package core

import (
	"context"

	"github.com/33313/campfire/internal/store"
)

func (s *Service) SetUserDeactivated(ctx context.Context, a Actor, userID int64, deactivated bool) error {
	if err := RequireInstanceAdmin(a); err != nil {
		return err
	}
	if userID == a.UserID && deactivated {
		return errf(CodeInvalid, "you cannot deactivate your own account")
	}
	return s.write(ctx, a, func(t *wtx) error {
		u, err := store.UserByID(ctx, t.Tx, userID)
		if err != nil || u.Deactivated == deactivated {
			return err
		}
		var at int64
		change := "reactivated"
		if deactivated {
			at, change = t.now, "deactivated"
			if err := lockOut(ctx, t, u.ID); err != nil {
				return err
			}
		}
		if err := store.SetDeactivated(ctx, t.Tx, u.ID, at); err != nil {
			return err
		}
		if err := requireAdminLeft(ctx, t); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvUserUpdated, Entity: "user",
			EntityID: u.ID, Field: "account", NewValue: change})
	})
}

func lockOut(ctx context.Context, t *wtx, userID int64) error {
	if err := store.DeleteUserSessions(ctx, t.Tx, userID); err != nil {
		return err
	}
	if err := store.RevokeUserAgentTokens(ctx, t.Tx, userID, t.now); err != nil {
		return err
	}
	return store.DeleteLinksByOrFor(ctx, t.Tx, userID)
}

func requireAdminLeft(ctx context.Context, t *wtx) error {
	n, err := store.CountActiveAdmins(ctx, t.Tx)
	if err == nil && n == 0 {
		return errf(CodeConflict, "there must be at least one active instance administrator")
	}
	return err
}

func activeUser(ctx context.Context, q store.Q, userID int64) (store.User, error) {
	u, err := store.UserByID(ctx, q, userID)
	if err == nil && u.Deactivated {
		return u, errf(CodeInvalid, "%s's account is deactivated", u.Username)
	}
	return u, err
}
