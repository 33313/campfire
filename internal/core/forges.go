package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"

	"github.com/33313/campfire/internal/forge"
	"github.com/33313/campfire/internal/store"
)

type CheckToken func(context.Context, store.Forge) (account string, err error)

func (s *Service) Forges(ctx context.Context, a Actor) ([]store.Forge, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	out, err := store.ListForges(ctx, s.DB.R)
	if out == nil {
		out = []store.Forge{}
	}
	return out, err
}

func (s *Service) Forge(ctx context.Context, a Actor, id int64) (store.Forge, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return store.Forge{}, err
	}
	return s.LoadForge(ctx, id)
}

func (s *Service) LoadForge(ctx context.Context, id int64) (store.Forge, error) {
	f, err := store.LoadForge(ctx, s.DB.R, id)
	return f, mapErr(err)
}

func (s *Service) LoadForges(ctx context.Context) ([]store.Forge, error) {
	out, err := store.ListForges(ctx, s.DB.R)
	return out, mapErr(err)
}

func forgeURL(kind, raw string) (string, error) {
	def, ok := forge.Hosted(kind)
	if !ok {
		return "", errf(CodeInvalid, "a forge is GitHub, Forgejo or GitLab")
	}
	if strings.TrimSpace(raw) == "" {
		return def, nil
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" {
		return "", errf(CodeInvalid, "a forge's address is like https://codeberg.org")
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/"), nil
}

func (s *Service) AddForge(ctx context.Context, a Actor, f store.Forge, check CheckToken) (store.Forge, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return f, err
	}
	if f.Mode != "poll" && f.Mode != "webhook" {
		return f, errf(CodeInvalid, "a forge is polled or sends webhooks")
	}
	if f.Token == "" {
		return f, errf(CodeInvalid, "an access token is required")
	}
	if f.PollMinutes == 0 {
		f.PollMinutes = 5
	}
	if f.PollMinutes < 1 || f.PollMinutes > 1440 {
		return f, errf(CodeInvalid, "a forge is checked every 1 to 1440 minutes")
	}
	var err error
	if f.URL, err = forgeURL(f.Kind, f.URL); err != nil {
		return f, err
	}
	if f.Account, err = check(ctx, f); err != nil {
		return f, errf(CodeInvalid, "%s", err)
	}
	if f.Mode == "webhook" {
		f.WebhookSecret = newSecret()
	}
	err = s.write(ctx, a, func(t *wtx) error {
		f.CreatedBy, f.CreatedAt = a.UserID, t.now
		id, err := store.CreateForge(ctx, t.Tx, f)
		if err != nil {
			return err
		}
		f.ID = id
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance", Field: "forge", NewValue: f.URL})
	})
	return f, err
}

func newSecret() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Service) RotateForgeSecret(ctx context.Context, a Actor, id int64) (string, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return "", err
	}
	secret := newSecret()
	err := s.write(ctx, a, func(t *wtx) error {
		err := store.SetForgeSecret(ctx, t.Tx, id, secret)
		if errors.Is(err, store.ErrNotFound) {
			return errf(CodeNotFound, "no forge here takes webhooks with that id")
		}
		if err != nil {
			return err
		}
		f, err := store.LoadForge(ctx, t.Tx, id)
		if err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance", Field: "webhook_secret", NewValue: f.URL})
	})
	return secret, err
}

func (s *Service) SetForgeToken(ctx context.Context, a Actor, id int64, token string, check CheckToken) error {
	if err := RequireInstanceAdmin(a); err != nil {
		return err
	}
	if token == "" {
		return errf(CodeInvalid, "an access token is required")
	}
	f, err := s.LoadForge(ctx, id)
	if err != nil {
		return err
	}
	f.Token = token
	account, err := check(ctx, f)
	if err != nil {
		return errf(CodeInvalid, "%s", err)
	}
	return s.write(ctx, a, func(t *wtx) error {
		if err := store.SetForgeToken(ctx, t.Tx, id, account, token); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance", Field: "forge_token", NewValue: f.URL})
	})
}

func (s *Service) DeleteForge(ctx context.Context, a Actor, id int64) error {
	if err := RequireInstanceAdmin(a); err != nil {
		return err
	}
	return s.write(ctx, a, func(t *wtx) error {
		url, err := store.DeleteForge(ctx, t.Tx, id)
		if err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance", Field: "forge", OldValue: url})
	})
}

func (s *Service) MarkSynced(ctx context.Context, id int64, syncErr error) error {
	msg := ""
	if syncErr != nil {
		msg = syncErr.Error()
	}
	return s.write(ctx, Actor{}, func(t *wtx) error {
		return store.MarkSynced(ctx, t.Tx, id, t.now, msg)
	})
}

func (s *Service) ForgeRepos(ctx context.Context, forgeID int64) (map[string]store.ForgeRepo, error) {
	out, err := store.ForgeRepos(ctx, s.DB.R, forgeID)
	return out, mapErr(err)
}

func (s *Service) SaveForgeRepo(ctx context.Context, forgeID int64, r store.ForgeRepo) error {
	return s.write(ctx, Actor{}, func(t *wtx) error {
		return store.SaveForgeRepo(ctx, t.Tx, forgeID, r)
	})
}

func (s *Service) ApplyPullRequest(ctx context.Context, forgeID int64, pr store.PullRequest, identifiers []string) error {
	return s.write(ctx, Actor{}, func(t *wtx) error {
		if _, err := store.LoadForge(ctx, t.Tx, forgeID); errors.Is(err, store.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		want := map[int64]int64{}
		for _, id := range identifiers {
			if it, err := store.ItemByIdentifier(ctx, t.Tx, id); err == nil {
				want[it.ID] = it.TeamID
			} else if !errors.Is(err, store.ErrNotFound) {
				return err
			}
		}
		prID, at, err := store.PullRequestByRemote(ctx, t.Tx, pr.Remote)
		if err != nil {
			return err
		}
		newer := prID == 0 || pr.UpdatedAt > at
		var have map[int64]int64
		if prID != 0 {
			if have, err = store.PullRequestItems(ctx, t.Tx, prID); err != nil {
				return err
			}
		}
		if len(want) == 0 && len(have) == 0 {
			return nil
		}
		prID, err = store.UpsertPullRequest(ctx, t.Tx, pr)
		if err != nil || prID == 0 {
			return err
		}
		changed := func(id, team int64) error {
			return t.log(ctx, store.Event{Kind: store.EvPullRequestChanged, Entity: "item",
				EntityID: id, ItemID: id, TeamID: team})
		}
		for id, team := range have {
			if _, kept := want[id]; kept {
				delete(want, id)
				if !newer {
					continue
				}
			} else if err := store.UnlinkPullRequest(ctx, t.Tx, id, prID); err != nil {
				return err
			}
			if err := changed(id, team); err != nil {
				return err
			}
		}
		for id, team := range want {
			if err := store.LinkPullRequest(ctx, t.Tx, id, prID); err != nil {
				return err
			}
			if err := changed(id, team); err != nil {
				return err
			}
		}
		return store.DeletePullRequestIfUnlinked(ctx, t.Tx, prID)
	})
}
