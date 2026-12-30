package core

import (
	"context"
	"errors"

	"github.com/33313/campfire/internal/auth"
	"github.com/33313/campfire/internal/store"
)

const recoveryCodes = 10

func newRecoveryCodes(ctx context.Context, t *wtx, userID int64) ([]string, error) {
	codes, hashes := make([]string, recoveryCodes), make([]string, recoveryCodes)
	for i := range codes {
		code, err := auth.NewRecoveryCode()
		if err != nil {
			return nil, err
		}
		codes[i] = code
		hashes[i], _ = auth.HashRecoveryCode(code)
	}
	return codes, store.SetRecoveryCodes(ctx, t.Tx, userID, hashes)
}

func useSecondFactor(ctx context.Context, t *wtx, u store.User, code string) (codesLeft *int, err error) {
	hash, ok := auth.HashRecoveryCode(code)
	if !ok {
		return nil, useCode(ctx, t, u.ID, u.TOTPSecret, code, CodeUnauthenticated)
	}
	err = store.UseRecoveryCode(ctx, t.Tx, u.ID, hash)
	if errors.Is(err, store.ErrNotFound) {
		return nil, errf(CodeUnauthenticated, "that recovery code is not right or was already used")
	}
	if err != nil {
		return nil, err
	}
	left, err := store.CountRecoveryCodes(ctx, t.Tx, u.ID)
	if err != nil {
		return nil, err
	}
	return &left, t.log(ctx, store.Event{Kind: store.EvUserUpdated, Entity: "user",
		EntityID: u.ID, Field: "recovery_code", NewValue: "used"})
}

func (s *Service) RecoveryCodesLeft(ctx context.Context, a Actor) (int, error) {
	if err := requireUser(a); err != nil {
		return 0, err
	}
	n, err := store.CountRecoveryCodes(ctx, s.DB.R, a.UserID)
	return n, mapErr(err)
}

func (s *Service) CreateRecoveryCodes(ctx context.Context, a Actor, password string) ([]string, error) {
	u, err := s.confirmPassword(ctx, a, password)
	if err != nil {
		return nil, err
	}
	if u.TOTPSecret == "" {
		return nil, errf(CodeConflict, "2FA is off; turn it on first")
	}
	var codes []string
	err = s.write(ctx, a, func(t *wtx) error {
		if err := requireUnchanged(ctx, t, u); err != nil {
			return err
		}
		var err error
		if codes, err = newRecoveryCodes(ctx, t, u.ID); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvUserUpdated, Entity: "user",
			EntityID: u.ID, Field: "recovery_codes", NewValue: "created"})
	})
	return codes, err
}

func unlock(ctx context.Context, t *wtx, u store.User, how string) error {
	if u.TOTPSecret != "" {
		if err := store.SetTOTPSecret(ctx, t.Tx, u.ID, ""); err != nil {
			return err
		}
		if err := t.log(ctx, store.Event{Kind: store.EvUserUpdated, Entity: "user",
			EntityID: u.ID, Field: "totp", OldValue: "enabled", NewValue: how}); err != nil {
			return err
		}
	}
	if err := store.DeleteUserSessions(ctx, t.Tx, u.ID); err != nil {
		return err
	}
	if err := store.DeleteResetLinks(ctx, t.Tx, u.ID); err != nil {
		return err
	}
	return store.ClearSignInAttempts(ctx, t.Tx, u.Username)
}

func (s *Service) ResetTOTP(ctx context.Context, a Actor, userID int64) error {
	if err := RequireInstanceAdmin(a); err != nil {
		return err
	}
	if userID == a.UserID {
		return errf(CodeInvalid, "turn off your own 2FA under Account, with your password")
	}
	return s.write(ctx, a, func(t *wtx) error {
		u, err := store.UserByID(ctx, t.Tx, userID)
		if err != nil {
			return err
		}
		if u.TOTPSecret == "" {
			return errf(CodeConflict, "2FA is already off for %s", u.Username)
		}
		return unlock(ctx, t, u, "reset")
	})
}

func (s *Service) ResetAccount(ctx context.Context, username string) (*User, string, error) {
	const how = "reset from the command line"
	password, err := auth.NewRecoveryCode()
	if err != nil {
		return nil, "", err
	}
	if u, err := store.UserByUsername(ctx, s.DB.R, username); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, "", errf(CodeNotFound, "there is no account named %q", username)
		}
		return nil, "", err
	} else if u.Deactivated {
		return nil, "", errf(CodeConflict, "%s is deactivated; an instance administrator can reactivate the account under Administration → People", u.Username)
	}
	hash, err := hashPassword(ctx, password)
	if err != nil {
		return nil, "", err
	}
	var out *User
	err = s.write(ctx, Actor{}, func(t *wtx) error {
		u, err := store.UserByUsername(ctx, t.Tx, username)
		if err != nil {
			return err
		}
		if err := store.SetPassword(ctx, t.Tx, u.ID, hash); err != nil {
			return err
		}
		if err := t.log(ctx, store.Event{Kind: store.EvUserUpdated, Entity: "user",
			EntityID: u.ID, Field: "password", NewValue: how}); err != nil {
			return err
		}
		out = publicUser(u)
		return unlock(ctx, t, u, how)
	})
	return out, password, err
}
