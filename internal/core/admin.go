package core

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/33313/campfire/internal/auth"
	"github.com/33313/campfire/internal/store"
)

const linkLifetime = 7 * 24 * time.Hour

func validateUsername(name string) error {
	name = strings.TrimSpace(name)
	if len(name) < 2 || len([]rune(name)) > 40 {
		return invalidField("username", "a username is between 2 and 40 characters")
	}
	for _, r := range name {
		if r <= ' ' || r == '/' || r == '\\' || r == ':' {
			return invalidField("username", "a username may not contain spaces, slashes or colons")
		}
	}
	return notReserved("username", name)
}

func (s *Service) CreateUser(ctx context.Context, a Actor, username, password, contact string, isAdmin bool) (*User, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	if err := validateUsername(username); err != nil {
		return nil, err
	}
	contact, err := validContact(contact)
	if err != nil {
		return nil, err
	}
	if err := validatePassword(password); err != nil {
		return nil, err
	}
	hash, err := hashPassword(ctx, password)
	if err != nil {
		return nil, err
	}
	var out *User
	err = s.write(ctx, a, func(t *wtx) error {
		if by, err := store.UserByID(ctx, t.Tx, a.UserID); err != nil {
			return err
		} else if !by.IsAdmin {
			return errForbidden
		}
		u := store.User{Username: strings.TrimSpace(username), PasswordHash: hash,
			Contact: contact, IsAdmin: isAdmin, CreatedAt: t.now}
		id, err := store.CreateUser(ctx, t.Tx, u)
		if err != nil {
			return err
		}
		u.ID = id
		out = userFor(a, u)
		return t.log(ctx, store.Event{Kind: store.EvUserCreated, Entity: "user",
			EntityID: id, NewValue: u.Username})
	})
	return out, err
}

type Invitation struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expiresAt"`
	Username  string `json:"username,omitempty"`
}

func (s *Service) CreateInvitation(ctx context.Context, a Actor) (*Invitation, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	return s.oneTimeLink(ctx, a, "invite", 0, "")
}

func (s *Service) CreatePasswordReset(ctx context.Context, a Actor, userID int64) (*Invitation, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	u, err := store.UserByID(ctx, s.DB.R, userID)
	if err != nil {
		return nil, mapErr(err)
	}
	return s.oneTimeLink(ctx, a, "reset", userID, u.Username)
}

func (s *Service) oneTimeLink(ctx context.Context, a Actor, kind string, userID int64, username string) (*Invitation, error) {
	var out *Invitation
	err := s.write(ctx, a, func(t *wtx) error {
		if userID != 0 {
			if _, err := activeUser(ctx, t.Tx, userID); err != nil {
				return err
			}
		}
		token, hash, err := auth.NewToken()
		if err != nil {
			return err
		}
		expires := t.now + int64(linkLifetime/time.Microsecond)
		if err := store.ReapOneTimeLinks(ctx, t.Tx, t.now); err != nil {
			return err
		}
		l := store.OneTimeLink{Kind: kind, UserID: userID, CreatedBy: a.UserID,
			CreatedAt: t.now, ExpiresAt: expires}
		if _, err := store.CreateOneTimeLink(ctx, t.Tx, l, hash); err != nil {
			return err
		}
		out = &Invitation{Token: token, ExpiresAt: expires, Username: username}
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance",
			Field: kind + "_issued", NewValue: username})
	})
	return out, err
}

func openLink(ctx context.Context, q store.Q, token string, now int64) (store.OneTimeLink, error) {
	l, err := store.OneTimeLinkByToken(ctx, q, auth.HashToken(token), now)
	if errors.Is(err, store.ErrNotFound) {
		return l, errf(CodeNotFound, "that link is not valid any more")
	}
	return l, mapErr(err)
}

func (s *Service) LinkKind(ctx context.Context, token string) (string, error) {
	l, err := openLink(ctx, s.DB.R, token, s.Clock())
	return l.Kind, err
}

func (s *Service) RedeemInvitation(ctx context.Context, a Actor, token, username, password, code string) (SignInResult, error) {
	if err := validatePassword(password); err != nil {
		return SignInResult{}, err
	}
	link, err := openLink(ctx, s.DB.R, token, s.Clock())
	if err != nil {
		return SignInResult{}, err
	}
	var u store.User
	attempts := "reset:" + auth.HashToken(token)
	if link.Kind == "invite" {
		if err := validateUsername(username); err != nil {
			return SignInResult{}, err
		}
	} else if u, err = store.UserByID(ctx, s.DB.R, link.UserID); err != nil {
		return SignInResult{}, mapErr(err)
	} else if u.TOTPSecret != "" {
		if strings.TrimSpace(code) == "" {
			return SignInResult{TOTPRequired: true}, nil
		}
		if err := s.countAttempt(ctx, attemptLimit{attempts, signInAttempts}); err != nil {
			return SignInResult{}, err
		}
	}
	hash, err := hashPassword(ctx, password)
	if err != nil {
		return SignInResult{}, err
	}
	var out SignInResult
	err = s.write(ctx, Actor{}, func(t *wtx) error {
		l, err := openLink(ctx, t.Tx, token, t.now)
		if err != nil {
			return err
		}
		if err := store.UseOneTimeLink(ctx, t.Tx, l.ID, t.now); err != nil {
			return errf(CodeConflict, "that link has already been used")
		}
		if l.Kind == "reset" {
			err = resetPassword(ctx, t, u, hash)
		} else {
			u = store.User{Username: strings.TrimSpace(username), PasswordHash: hash, CreatedAt: t.now}
			u.ID, err = createInvited(ctx, t, u)
		}
		if err != nil {
			return err
		}
		if err := store.ClearAttempts(ctx, t.Tx, attempts); err != nil {
			return err
		}
		if err := store.DeleteSession(ctx, t.Tx, a.SessionID); err != nil {
			return err
		}
		out, err = openSession(ctx, t, u, code)
		return err
	})
	return out, err
}

func resetPassword(ctx context.Context, t *wtx, u store.User, hash string) error {
	if err := requireUnchanged(ctx, t, u); err != nil {
		return err
	}
	if err := store.SetPassword(ctx, t.Tx, u.ID, hash); err != nil {
		return err
	}
	if err := store.DeleteUserSessions(ctx, t.Tx, u.ID); err != nil {
		return err
	}
	if err := store.ClearSignInAttempts(ctx, t.Tx, u.Username); err != nil {
		return err
	}
	return t.log(ctx, store.Event{Kind: store.EvUserUpdated, Entity: "user",
		EntityID: u.ID, Field: "password", NewValue: "reset"})
}

func createInvited(ctx context.Context, t *wtx, u store.User) (int64, error) {
	id, err := store.CreateUser(ctx, t.Tx, u)
	if err != nil {
		return 0, err
	}
	return id, t.log(ctx, store.Event{Kind: store.EvUserCreated, Entity: "user",
		EntityID: id, NewValue: u.Username})
}

func (s *Service) ListUsers(ctx context.Context, a Actor, afterID int64, limit int) ([]*User, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	users, err := store.ListUsers(ctx, s.DB.R, afterID, clampLimit(limit))
	if err != nil {
		return nil, mapErr(err)
	}
	badges, err := store.MembershipBadges(ctx, s.DB.R)
	if err != nil {
		return nil, mapErr(err)
	}
	seen, err := store.LastSeen(ctx, s.DB.R)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]*User, 0, len(users))
	for _, u := range users {
		p := userFor(a, u)
		p.Teams = badges[u.ID]
		p.LastSeenAt = seen[u.ID]
		p.LastLoginAt = u.LastLoginAt
		out = append(out, p)
	}
	return list(out, nil)
}

const maxAvatar = 256 * 1024

var avatarPrefixes = []string{
	"data:image/png;base64,", "data:image/jpeg;base64,", "data:image/webp;base64,",
}

func validateAvatar(avatar string) error {
	if avatar == "" {
		return nil
	}
	if len(avatar) > maxAvatar {
		return invalidField("avatar", "a picture is at most %dKB once encoded", maxAvatar/1024)
	}
	for _, prefix := range avatarPrefixes {
		if body, ok := strings.CutPrefix(avatar, prefix); ok {
			if _, err := base64.StdEncoding.DecodeString(body); err != nil {
				return invalidField("avatar", "that picture is not readable")
			}
			return nil
		}
	}
	return invalidField("avatar", "a picture is an inline PNG, JPEG or WebP")
}

const (
	maxBio     = 1000
	maxContact = 300
)

func validContact(contact string) (string, error) {
	contact = strings.TrimSpace(contact)
	if len([]rune(contact)) > maxContact {
		return "", invalidField("contact", "a contact is at most %d characters", maxContact)
	}
	return contact, nil
}

func (s *Service) UpdateProfile(ctx context.Context, a Actor, contact, avatar, bio string) error {
	if err := requireUser(a); err != nil {
		return err
	}
	contact, err := validContact(contact)
	if err != nil {
		return err
	}
	if err := validateAvatar(avatar); err != nil {
		return err
	}
	bio = strings.TrimSpace(bio)
	if len([]rune(bio)) > maxBio {
		return invalidField("bio", "a bio is at most %d characters", maxBio)
	}
	return s.write(ctx, a, func(t *wtx) error {
		if err := store.SetProfile(ctx, t.Tx, a.UserID, contact, avatar, bio); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvUserUpdated, Entity: "user",
			EntityID: a.UserID, Field: "profile"})
	})
}

func (s *Service) SetUserAdmin(ctx context.Context, a Actor, userID int64, isAdmin bool) error {
	if err := RequireInstanceAdmin(a); err != nil {
		return err
	}
	if userID == a.UserID && !isAdmin {
		return errf(CodeInvalid, "you cannot remove your own administrator role")
	}
	return s.write(ctx, a, func(t *wtx) error {
		u, err := store.UserByID(ctx, t.Tx, userID)
		if errors.Is(err, store.ErrNotFound) {
			return errf(CodeNotFound, "that user does not exist")
		}
		if err != nil || u.IsAdmin == isAdmin {
			return err
		}
		if err := store.SetAdmin(ctx, t.Tx, userID, isAdmin); err != nil {
			return err
		}
		if err := requireAdminLeft(ctx, t); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvUserUpdated, Entity: "user",
			EntityID: userID, Field: "is_admin", NewValue: strconv.FormatBool(isAdmin)})
	})
}

type IssuedAgentToken struct {
	Token string           `json:"token"`
	Meta  store.AgentToken `json:"meta"`
}

func (s *Service) IssueAgentToken(ctx context.Context, a Actor, name string) (*IssuedAgentToken, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	if a.AgentTokenID != 0 {
		return nil, errForbidden
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, invalidField("name", "give the token a name")
	}
	var out *IssuedAgentToken
	err := s.write(ctx, a, func(t *wtx) error {
		token, hash, err := auth.NewToken()
		if err != nil {
			return err
		}
		id, err := store.CreateAgentToken(ctx, t.Tx, a.UserID, name, hash, t.now)
		if err != nil {
			return err
		}
		out = &IssuedAgentToken{Token: token, Meta: store.AgentToken{
			ID: id, UserID: a.UserID, Name: name, CreatedAt: t.now}}
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance",
			Field: "agent_token_issued", NewValue: name})
	})
	return out, err
}

func (s *Service) ListAgentTokens(ctx context.Context, a Actor, userID int64) ([]store.AgentToken, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	if (userID == 0 || userID != a.UserID) && !a.IsAdmin {
		return nil, errForbidden
	}
	toks, err := store.ListAgentTokens(ctx, s.DB.R, userID)
	return list(toks, mapErr(err))
}

func (s *Service) RevokeAgentToken(ctx context.Context, a Actor, id int64) error {
	if err := requireUser(a); err != nil {
		return err
	}
	if a.AgentTokenID != 0 {
		return errForbidden
	}
	tok, err := store.AgentTokenByID(ctx, s.DB.R, id)
	if err != nil {
		return mapErr(err)
	}
	if tok.UserID != a.UserID && !a.IsAdmin {
		return errForbidden
	}
	return s.write(ctx, a, func(t *wtx) error {
		if err := store.RevokeAgentToken(ctx, t.Tx, id, t.now); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance",
			Field: "agent_token_revoked", OldValue: tok.Name})
	})
}

func clampLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	if limit > 200 {
		return 200
	}
	return limit
}

func (s *Service) Bootstrap(ctx context.Context, username, password string) (*User, error) {
	if err := validateUsername(username); err != nil {
		return nil, err
	}
	if err := validatePassword(password); err != nil {
		return nil, err
	}
	if needed, err := s.NeedsBootstrap(ctx); err != nil {
		return nil, err
	} else if !needed {
		return nil, errForbidden
	}
	hash, err := hashPassword(ctx, password)
	if err != nil {
		return nil, err
	}
	var out *User
	err = s.write(ctx, Actor{}, func(t *wtx) error {
		n, err := store.CountUsers(ctx, t.Tx)
		if err != nil {
			return err
		}
		if n > 0 {
			return errForbidden
		}
		u := store.User{Username: strings.TrimSpace(username), PasswordHash: hash,
			IsAdmin: true, CreatedAt: t.now}
		id, err := store.CreateUser(ctx, t.Tx, u)
		if err != nil {
			return err
		}
		u.ID = id
		out = publicUser(u)
		return t.log(ctx, store.Event{Kind: store.EvUserCreated, Entity: "user",
			EntityID: id, NewValue: u.Username})
	})
	return out, err
}

func (s *Service) NeedsBootstrap(ctx context.Context) (bool, error) {
	n, err := store.CountUsers(ctx, s.DB.R)
	return n == 0, mapErr(err)
}

type Profile struct {
	User     *User         `json:"user"`
	Activity []store.Event `json:"activity"`
}

const recentActivity = 30

func (s *Service) Profile(ctx context.Context, a Actor, username string) (*Profile, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	u, err := store.UserByUsername(ctx, s.DB.R, username)
	if err != nil {
		return nil, mapErr(err)
	}
	out := userFor(a, u)

	badges, err := store.MembershipBadges(ctx, s.DB.R)
	if err != nil {
		return nil, mapErr(err)
	}
	out.Teams = badges[u.ID]

	seen, err := store.LastSeen(ctx, s.DB.R)
	if err != nil {
		return nil, mapErr(err)
	}
	out.LastSeenAt = seen[u.ID]
	out.LastLoginAt = u.LastLoginAt

	f := store.EventFilter{ActorID: u.ID, InAnyTeam: !a.IsAdmin}
	events, err := store.ListEvents(ctx, s.DB.R, f, 0, recentActivity)
	if err != nil {
		return nil, mapErr(err)
	}
	if events == nil {
		events = []store.Event{}
	}
	return &Profile{User: out, Activity: events}, nil
}
