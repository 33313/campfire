package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/forge"
	"github.com/33313/campfire/internal/store"
)

const (
	syncWindow   = 90 * 24 * time.Hour
	syncOverlap  = 5 * time.Minute
	readAllEvery = 24 * time.Hour
	retryDenied  = time.Hour
)

func (s *Server) PollForges(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.pollOnce(ctx, time.Now())
		}
	}
}

func (s *Server) pollOnce(ctx context.Context, now time.Time) {
	forges, err := s.svc.LoadForges(ctx)
	if err != nil {
		core.Report(ctx, "polling forges", core.Actor{}, err)
		return
	}
	for _, f := range forges {
		due := f.SyncedAt == 0 || now.Sub(time.UnixMicro(f.SyncedAt)) >= time.Duration(f.PollMinutes)*time.Minute
		if f.Mode == "poll" && due {
			if err := s.svc.MarkSynced(ctx, f.ID, s.sync(ctx, f, now, false)); err != nil {
				core.Report(ctx, "polling forges", core.Actor{}, err)
			}
			s.Announce("forges")
		}
	}
}

func toForge(f store.Forge) forge.Forge {
	return forge.Forge{Kind: f.Kind, URL: f.URL, Token: f.Token, Secret: f.WebhookSecret}
}

func (s *Server) checkToken(ctx context.Context, f store.Forge) (string, error) {
	return s.Forges.Account(ctx, toForge(f))
}

func (s *Server) listForges(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.Forges(r.Context(), a)
}

func (s *Server) addForge(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct {
		Kind        string `json:"kind"`
		URL         string `json:"url"`
		Token       string `json:"token"`
		Mode        string `json:"mode"`
		PollMinutes int64  `json:"pollMinutes"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	f, err := s.svc.AddForge(r.Context(), a, store.Forge{Kind: in.Kind, Mode: in.Mode, URL: in.URL,
		Token: in.Token, PollMinutes: in.PollMinutes}, s.checkToken)
	if err != nil {
		return nil, err
	}
	return withSecret{f, f.WebhookSecret}, nil
}

type withSecret struct {
	store.Forge
	WebhookSecret string `json:"webhookSecret,omitempty"`
}

func (s *Server) rotateForgeSecret(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	secret, err := s.svc.RotateForgeSecret(r.Context(), a, id)
	if err != nil {
		return nil, err
	}
	return map[string]string{"webhookSecret": secret}, nil
}

func (s *Server) setForgeToken(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var in struct {
		Token string `json:"token"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := s.svc.SetForgeToken(r.Context(), a, id, in.Token, s.checkToken); err != nil {
		return nil, err
	}
	return s.svc.Forge(r.Context(), a, id)
}

func (s *Server) deleteForge(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return nil, s.svc.DeleteForge(r.Context(), a, id)
}

func (s *Server) syncForge(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	f, err := s.svc.Forge(r.Context(), a, id)
	if err != nil {
		return nil, err
	}
	ctx := context.WithoutCancel(r.Context())
	if err := s.svc.MarkSynced(ctx, id, s.sync(ctx, f, time.Now(), true)); err != nil {
		return nil, err
	}
	s.Announce("forges")
	return s.svc.Forge(ctx, a, id)
}

func (s *Server) sync(ctx context.Context, f store.Forge, now time.Time, everything bool) error {
	repos, err := s.Forges.Repos(ctx, toForge(f))
	if err != nil {
		return err
	}
	known, err := s.svc.ForgeRepos(ctx, f.ID)
	if err != nil {
		return core.Report(ctx, "syncing a forge", core.Actor{}, err)
	}
	within := func(at int64, d time.Duration) bool {
		ago := now.Sub(time.UnixMicro(at))
		return ago >= 0 && ago < d
	}
	var denied error
	skipped := 0
	for _, r := range repos {
		k := known[r.Key]
		k.Repo = r.Key
		if !everything && within(k.DeniedAt, retryDenied) {
			skipped++
			continue
		}
		err := s.syncRepo(ctx, f, r, k, now, everything || !within(k.AllReadAt, readAllEvery))
		if forge.Denied(err) {
			denied = err
			skipped++
			k.DeniedAt = now.UnixMicro()
			err = s.svc.SaveForgeRepo(ctx, f.ID, k)
		}
		if err != nil {
			return err
		}
	}
	if skipped > 0 && skipped == len(repos) {
		if denied == nil {
			denied = errors.New("the token can't read pull requests in any repository")
		}
		return denied
	}
	return nil
}

func (s *Server) syncRepo(ctx context.Context, f store.Forge, r forge.Repo, k store.ForgeRepo, now time.Time, all bool) error {
	since, etag := now.Add(-syncWindow), ""
	if k.ReadTo > 0 {
		read := time.UnixMicro(min(k.ReadTo, now.UnixMicro())).Add(-syncOverlap)
		if !all || read.Before(since) {
			since = read
		}
	}
	if !all {
		etag = k.ETag
	}
	prs, tag, err := s.Forges.PullRequests(ctx, toForge(f), r, since, etag)
	if errors.Is(err, forge.ErrUnchanged) {
		return nil
	}
	if err != nil {
		return err
	}
	before := k
	k.ETag, k.DeniedAt = tag, 0
	if all {
		k.AllReadAt = now.UnixMicro()
	}
	for _, pr := range prs {
		if err := s.svc.ApplyPullRequest(ctx, f.ID, storePR(pr), forge.Identifiers(pr.Title)); err != nil {
			return core.Report(ctx, "syncing a forge", core.Actor{}, err)
		}
		k.ReadTo = max(k.ReadTo, pr.UpdatedAt.UnixMicro())
	}
	if k == before {
		return nil
	}
	return s.svc.SaveForgeRepo(ctx, f.ID, k)
}

func storePR(p forge.PullRequest) store.PullRequest {
	return store.PullRequest{Remote: p.Remote, Repo: p.Repo, Number: p.Number, Title: p.Title, URL: p.URL,
		State: p.State, Author: p.Author, UpdatedAt: p.UpdatedAt.UnixMicro()}
}

const maxDelivery = 5 << 20

func (s *Server) forgeWebhook(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxDelivery))
	if err != nil {
		return nil, bodyErr(err, "the delivery was incomplete")
	}
	f, err := s.svc.LoadForge(r.Context(), id)
	if err != nil {
		return nil, err
	}
	pr, err := s.Forges.Delivery(r.Context(), toForge(f), r.Header, body)
	if errors.Is(err, forge.ErrSignature) {
		return nil, &core.Error{Code: core.CodeUnauthenticated, Message: err.Error()}
	}
	if err != nil {
		return nil, &core.Error{Code: core.CodeInvalid, Message: err.Error()}
	}
	if pr == nil {
		return nil, nil
	}
	return nil, s.svc.ApplyPullRequest(r.Context(), f.ID, storePR(*pr), forge.Identifiers(pr.Title))
}
