package core

import (
	"context"

	"github.com/33313/campfire/internal/store"
)

func requireUser(a Actor) error {
	if !a.authenticated() {
		return &Error{Code: CodeUnauthenticated, Message: "sign in first"}
	}
	return nil
}

func (s *Service) teamRole(ctx context.Context, q store.Q, a Actor, teamID int64) (string, error) {
	if a.IsAdmin {
		return "admin", nil
	}
	return store.MemberRole(ctx, q, teamID, a.UserID)
}

func (s *Service) isTeamMember(ctx context.Context, q store.Q, a Actor, teamID int64) (bool, error) {
	role, err := s.teamRole(ctx, q, a, teamID)
	return role != "", err
}

func (s *Service) isTeamAdmin(ctx context.Context, q store.Q, a Actor, teamID int64) (bool, error) {
	role, err := s.teamRole(ctx, q, a, teamID)
	return role == "admin", err
}

func (s *Service) requireTeamMember(ctx context.Context, q store.Q, a Actor, teamID int64) error {
	if err := requireUser(a); err != nil {
		return err
	}
	ok, err := s.isTeamMember(ctx, q, a, teamID)
	if err != nil {
		return err
	}
	if !ok {
		return errForbidden
	}
	return nil
}

func (s *Service) requireTeamAdmin(ctx context.Context, q store.Q, a Actor, teamID int64) error {
	if err := requireUser(a); err != nil {
		return err
	}
	ok, err := s.isTeamAdmin(ctx, q, a, teamID)
	if err != nil {
		return err
	}
	if !ok {
		return errForbidden
	}
	return nil
}

func requireActiveTeam(ctx context.Context, q store.Q, teamID int64) error {
	team, err := store.TeamByID(ctx, q, teamID)
	if err != nil {
		return err
	}
	if team.ArchivedAt != 0 {
		return errf(CodeInvalid, "%s is archived, so it takes no new items; an instance administrator can restore it", team.Name)
	}
	return nil
}

func RequireInstanceAdmin(a Actor) error {
	if err := requireUser(a); err != nil {
		return err
	}
	if !a.IsAdmin {
		return errForbidden
	}
	return nil
}

func (s *Service) requireItemEdit(ctx context.Context, q store.Q, a Actor, it store.Item) error {
	return s.requireTeamMember(ctx, q, a, it.TeamID)
}

func (s *Service) canRemoveFromBucket(ctx context.Context, q store.Q, a Actor, ticket store.Item) (bool, error) {
	if ticket.BucketID == 0 {
		return false, nil
	}
	bucket, err := store.ItemByID(ctx, q, ticket.BucketID)
	if err != nil {
		return false, err
	}
	return s.isTeamAdmin(ctx, q, a, bucket.TeamID)
}
