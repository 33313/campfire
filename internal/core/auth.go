package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/33313/campfire/internal/auth"
	"github.com/33313/campfire/internal/store"
)

const (
	signInAttempts        = 10
	accountSignInAttempts = 50
	signInWindow          = int64(15 * time.Minute / time.Microsecond)
	maxPassword           = 1024
)

type SignInResult struct {
	Token             string `json:"-"`
	TOTPRequired      bool   `json:"totpRequired,omitempty"`
	User              *User  `json:"user,omitempty"`
	RecoveryCodesLeft *int   `json:"recoveryCodesLeft,omitempty"`
}

type attemptLimit struct {
	bucket string
	most   int
}

func signInLimits(ctx context.Context, username string, u store.User) []attemptLimit {
	name := store.Fold(username)
	if u.ID != 0 {
		if id, ok := auth.BrowserID(u.PasswordHash, auth.Browser(ctx)); ok {
			return []attemptLimit{{store.SignInBucket("browser "+id, name), signInAttempts}}
		}
	}
	return []attemptLimit{
		{store.SignInBucket("from "+auth.Source(ctx), name), signInAttempts},
		{store.SignInBucket("anywhere", name), accountSignInAttempts},
	}
}

type User struct {
	ID          int64             `json:"id"`
	Username    string            `json:"username"`
	Contact     string            `json:"contact,omitempty"`
	Avatar      string            `json:"avatar,omitempty"`
	Bio         string            `json:"bio,omitempty"`
	IsAdmin     bool              `json:"isAdmin"`
	HasTOTP     *bool             `json:"hasTotp,omitempty"`
	Deactivated bool              `json:"deactivated,omitempty"`
	Teams       []store.TeamBadge `json:"teams,omitempty"`
	LastSeenAt  int64             `json:"lastSeenAt,omitempty"`
	LastLoginAt int64             `json:"lastLoginAt,omitempty"`
}

func publicUser(u store.User) *User {
	return &User{ID: u.ID, Username: u.Username, Contact: u.Contact, Avatar: u.Avatar,
		Bio: u.Bio, IsAdmin: u.IsAdmin, Deactivated: u.Deactivated}
}

func userFor(a Actor, u store.User) *User {
	return withTOTP(a, publicUser(u), u.TOTPSecret != "")
}

func directoryUser(a Actor, u store.DirectoryUser) *User {
	out := publicUser(u.User)
	out.Teams, out.LastSeenAt, out.LastLoginAt = u.Teams, u.LastSeenAt, u.LastLoginAt
	return withTOTP(a, out, u.TOTPEnabled)
}

func withTOTP(a Actor, out *User, on bool) *User {
	if a.IsAdmin || a.UserID == out.ID {
		out.HasTOTP = &on
	}
	return out
}

func takeTurn(ctx context.Context) (*auth.Turn, error) {
	turn, err := auth.TakeTurn(ctx)
	if err != nil {
		return nil, errf(CodeRateLimited, "the server is busy; try again in a few seconds")
	}
	return turn, nil
}

func hashPassword(ctx context.Context, password string) (string, error) {
	turn, err := takeTurn(ctx)
	if err != nil {
		return "", err
	}
	defer turn.Done()
	return turn.Hash(password)
}

func requireUnchanged(ctx context.Context, t *wtx, was store.User) error {
	u, err := store.UserByID(ctx, t.Tx, was.ID)
	if err != nil {
		return err
	}
	if u.PasswordHash != was.PasswordHash || u.TOTPSecret != was.TOTPSecret {
		return errf(CodeConflict, "your password or 2FA was changed in the meantime; try again")
	}
	return nil
}

func useCode(ctx context.Context, t *wtx, userID int64, secret, code string, refused Code) error {
	step, ok := auth.MatchTOTP(secret, code, time.UnixMicro(t.now))
	if !ok {
		return errf(refused, "that code is not right")
	}
	err := store.UseTOTPStep(ctx, t.Tx, userID, step)
	if errors.Is(err, store.ErrNotFound) {
		return errf(refused, "a code works only once; wait for the next one")
	}
	return err
}

func (s *Service) SignIn(ctx context.Context, username, password, code string) (SignInResult, error) {
	if len(username) > maxPassword || len(password) > maxPassword {
		return SignInResult{}, errf(CodeUnauthenticated, "wrong username or password")
	}
	turn, err := takeTurn(ctx)
	if err != nil {
		return SignInResult{}, err
	}
	defer turn.Done()

	u, err := store.UserByUsername(ctx, s.DB.R, username)
	unknown := errors.Is(err, store.ErrNotFound)
	if err != nil && !unknown {
		return SignInResult{}, mapErr(err)
	}
	limits := signInLimits(ctx, username, u)
	if err := s.countAttempt(ctx, limits...); err != nil {
		return SignInResult{}, err
	}
	if unknown {
		u.PasswordHash = auth.DecoyHash
	}
	ok, err := turn.Verify(u.PasswordHash, password)
	turn.Done()
	if err != nil || !ok || unknown {
		return SignInResult{}, errf(CodeUnauthenticated, "wrong username or password")
	}
	if u.Deactivated {
		return SignInResult{}, errf(CodeForbidden, "this account is deactivated; an instance administrator can reactivate it")
	}
	if u.TOTPSecret != "" && strings.TrimSpace(code) == "" {
		return SignInResult{TOTPRequired: true}, nil
	}

	var out SignInResult
	err = s.write(ctx, Actor{UserID: u.ID}, func(t *wtx) error {
		if err := requireUnchanged(ctx, t, u); err != nil {
			return err
		}
		var err error
		if out, err = openSession(ctx, t, u, code); err != nil {
			return err
		}
		for _, l := range limits {
			if err := store.ClearAttempts(ctx, t.Tx, l.bucket); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func (s *Service) BrowserMark(ctx context.Context, a Actor) (string, error) {
	u, err := store.UserByID(ctx, s.DB.R, a.UserID)
	if err != nil {
		return "", mapErr(err)
	}
	if mark := auth.Browser(ctx); mark != "" {
		if _, ok := auth.BrowserID(u.PasswordHash, mark); ok {
			return mark, nil
		}
	}
	return auth.NewBrowserMark(u.PasswordHash)
}

func (s *Service) countAttempt(ctx context.Context, limits ...attemptLimit) error {
	now := s.Clock()
	var over bool
	if err := s.DB.Write(ctx, func(tx *sql.Tx) error {
		over = false
		if err := store.ReapAttempts(ctx, tx, now-signInWindow); err != nil {
			return err
		}
		for _, l := range limits {
			n, err := store.CountAttempt(ctx, tx, l.bucket, now)
			if err != nil {
				return err
			}
			if over = n > l.most; over {
				return nil
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if over {
		return errf(CodeRateLimited, "too many attempts; wait a few minutes")
	}
	return nil
}

func openSession(ctx context.Context, t *wtx, u store.User, code string) (SignInResult, error) {
	var codesLeft *int
	if u.TOTPSecret != "" {
		var err error
		if codesLeft, err = useSecondFactor(ctx, t, u, code); err != nil {
			return SignInResult{}, err
		}
	}
	token, hash, err := auth.NewToken()
	if err != nil {
		return SignInResult{}, err
	}
	expires := t.now + int64(sessionLifetime/time.Microsecond)
	sessionID, err := store.CreateSession(ctx, t.Tx, u.ID, hash, t.now, expires)
	if err != nil {
		return SignInResult{}, err
	}
	if err := store.ClearAttempts(ctx, t.Tx, ownPasswordBucket(sessionID)); err != nil {
		return SignInResult{}, err
	}
	if err := store.RecordLogin(ctx, t.Tx, u.ID, t.now); err != nil {
		return SignInResult{}, err
	}
	if err := store.ReapExpiredSessions(ctx, t.Tx, t.now); err != nil {
		return SignInResult{}, err
	}
	return SignInResult{Token: token, User: userFor(Actor{UserID: u.ID}, u), RecoveryCodesLeft: codesLeft}, nil
}

func (s *Service) ResolveSession(ctx context.Context, token string) (Actor, error) {
	if token == "" {
		return Actor{}, nil
	}
	now := s.Clock()
	sess, err := store.SessionByToken(ctx, s.DB.R, auth.HashToken(token), now)
	if errors.Is(err, store.ErrNotFound) {
		return Actor{}, nil
	}
	if err != nil {
		return Actor{}, err
	}
	u, err := store.UserByID(ctx, s.DB.R, sess.UserID)
	if err != nil {
		return Actor{}, err
	}
	if now-sess.LastUsedAt > int64(time.Hour/time.Microsecond) {
		expires := now + int64(sessionLifetime/time.Microsecond)
		_ = s.DB.Write(ctx, func(tx *sql.Tx) error {
			return store.TouchSession(ctx, tx, sess.ID, now, expires)
		})
	}
	return Actor{UserID: u.ID, Username: u.Username, IsAdmin: u.IsAdmin, SessionID: sess.ID}, nil
}

func (s *Service) ResolveAgentToken(ctx context.Context, token string) (Actor, error) {
	if token == "" {
		return Actor{}, nil
	}
	tok, err := store.AgentTokenByHash(ctx, s.DB.R, auth.HashToken(token))
	if errors.Is(err, store.ErrNotFound) {
		return Actor{}, nil
	}
	if err != nil {
		return Actor{}, err
	}
	u, err := store.UserByID(ctx, s.DB.R, tok.UserID)
	if err != nil {
		return Actor{}, err
	}
	now := s.Clock()
	if now-tok.LastUsedAt > int64(time.Hour/time.Microsecond) {
		_ = s.DB.Write(ctx, func(tx *sql.Tx) error {
			return store.TouchAgentToken(ctx, tx, tok.ID, now)
		})
	}
	return Actor{UserID: u.ID, Username: u.Username, IsAdmin: u.IsAdmin, AgentTokenID: tok.ID}, nil
}

func (s *Service) SignOut(ctx context.Context, a Actor) error {
	if a.SessionID == 0 {
		return nil
	}
	return s.write(ctx, a, func(t *wtx) error {
		return store.DeleteSession(ctx, t.Tx, a.SessionID)
	})
}

func (s *Service) ChangePassword(ctx context.Context, a Actor, current, next string) error {
	if err := requireUser(a); err != nil {
		return err
	}
	if err := validatePassword(next); err != nil {
		return err
	}
	u, err := store.UserByID(ctx, s.DB.R, a.UserID)
	if err != nil {
		return mapErr(err)
	}
	turn, err := takeTurn(ctx)
	if err != nil {
		return err
	}
	defer turn.Done()
	if err := s.verifyOwnPassword(ctx, a, turn, u, current); err != nil {
		return err
	}
	hash, err := turn.Hash(next)
	if err != nil {
		return err
	}
	turn.Done()
	return s.write(ctx, a, func(t *wtx) error {
		if err := requireUnchanged(ctx, t, u); err != nil {
			return err
		}
		if err := store.SetPassword(ctx, t.Tx, a.UserID, hash); err != nil {
			return err
		}
		if err := store.DeleteOtherUserSessions(ctx, t.Tx, a.UserID, a.SessionID); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvUserUpdated, Entity: "user",
			EntityID: a.UserID, Field: "password"})
	})
}

func (s *Service) SetupTOTP(ctx context.Context, a Actor) (secret, uri string, err error) {
	if err := requireUser(a); err != nil {
		return "", "", err
	}
	secret, err = auth.NewTOTPSecret()
	if err != nil {
		return "", "", err
	}
	return secret, auth.TOTPURI("Campfire", a.Username, secret), nil
}

func (s *Service) EnableTOTP(ctx context.Context, a Actor, secret, code string) ([]string, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	var codes []string
	err := s.write(ctx, a, func(t *wtx) error {
		u, err := store.UserByID(ctx, t.Tx, a.UserID)
		if err != nil {
			return err
		}
		if u.TOTPSecret != "" {
			return errf(CodeConflict, "2FA is already on; turn it off first to set it up again")
		}
		if err := store.SetTOTPSecret(ctx, t.Tx, a.UserID, secret); err != nil {
			return err
		}
		if err := useCode(ctx, t, a.UserID, secret, code, CodeInvalid); err != nil {
			return err
		}
		if codes, err = newRecoveryCodes(ctx, t, a.UserID); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvUserUpdated, Entity: "user",
			EntityID: a.UserID, Field: "totp", NewValue: "enabled"})
	})
	return codes, err
}

func (s *Service) confirmPassword(ctx context.Context, a Actor, password string) (store.User, error) {
	if err := requireUser(a); err != nil {
		return store.User{}, err
	}
	u, err := store.UserByID(ctx, s.DB.R, a.UserID)
	if err != nil {
		return u, mapErr(err)
	}
	turn, err := takeTurn(ctx)
	if err != nil {
		return u, err
	}
	defer turn.Done()
	return u, s.verifyOwnPassword(ctx, a, turn, u, password)
}

func ownPasswordBucket(sessionID int64) string { return fmt.Sprint("session ", sessionID) }

func (s *Service) verifyOwnPassword(ctx context.Context, a Actor, turn *auth.Turn, u store.User, password string) error {
	attempts := ownPasswordBucket(a.SessionID)
	if err := s.countAttempt(ctx, attemptLimit{attempts, signInAttempts}); err != nil {
		return err
	}
	if ok, err := turn.Verify(u.PasswordHash, password); err != nil || !ok {
		return errf(CodeUnauthenticated, "your current password is not right")
	}
	return s.DB.Write(ctx, func(tx *sql.Tx) error {
		return store.ClearAttempts(ctx, tx, attempts)
	})
}

func (s *Service) DisableTOTP(ctx context.Context, a Actor, password string) error {
	u, err := s.confirmPassword(ctx, a, password)
	if err != nil {
		return err
	}
	return s.write(ctx, a, func(t *wtx) error {
		if err := requireUnchanged(ctx, t, u); err != nil {
			return err
		}
		if err := store.SetTOTPSecret(ctx, t.Tx, a.UserID, ""); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvUserUpdated, Entity: "user",
			EntityID: a.UserID, Field: "totp", OldValue: "enabled"})
	})
}

func validatePassword(p string) error {
	if len([]rune(p)) < 10 {
		return invalidField("password", "a password needs at least 10 characters")
	}
	if len(p) > maxPassword {
		return invalidField("password", "that password is too long")
	}
	return nil
}
