package core

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/33313/campfire/internal/store"
)

func validateShortCode(code string) error {
	code = strings.TrimSpace(code)
	if len(code) < 2 || len(code) > 8 {
		return invalidField("shortCode", "a short code is between 2 and 8 characters")
	}
	for _, r := range code {
		if !(r >= 'A' && r <= 'Z') && !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') {
			return invalidField("shortCode", "a short code is letters and digits only")
		}
	}
	if last := code[len(code)-1]; last >= '0' && last <= '9' {
		return invalidField("shortCode", "a short code may not end with a digit")
	}
	return notReserved("shortCode", code)
}

const maxName = 60

func validateName(what, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", invalidField("name", "a %s needs a name", what)
	}
	if len([]rune(name)) > maxName {
		return "", invalidField("name", "a %s's name is at most %d characters", what, maxName)
	}
	return name, notReserved("name", name)
}

func (s *Service) CreateTeam(ctx context.Context, a Actor, name, shortCode string) (*store.Team, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	name, err := validateName("team", name)
	if err != nil {
		return nil, err
	}
	if err := validateShortCode(shortCode); err != nil {
		return nil, err
	}
	var out *store.Team
	err = s.write(ctx, a, func(t *wtx) error {
		team := store.Team{Name: name, ShortCode: strings.ToUpper(strings.TrimSpace(shortCode)), CreatedAt: t.now}
		id, err := store.CreateTeam(ctx, t.Tx, team)
		if err != nil {
			return err
		}
		if err := store.CreateDefaultStates(ctx, t.Tx, id, t.now); err != nil {
			return err
		}
		if err := store.SetMember(ctx, t.Tx, id, a.UserID, "admin", t.now); err != nil {
			return err
		}
		team, err = store.TeamByID(ctx, t.Tx, id)
		if err != nil {
			return err
		}
		out = &team
		return t.log(ctx, store.Event{Kind: store.EvTeamCreated, Entity: "team",
			EntityID: id, TeamID: id, NewValue: team.Name})
	})
	return out, err
}

func (s *Service) ListTeams(ctx context.Context, a Actor, includeArchived bool) ([]store.Team, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	teams, err := store.ListTeams(ctx, s.DB.R, includeArchived)
	return list(teams, mapErr(err))
}

func (s *Service) Team(ctx context.Context, a Actor, id int64) (*store.Team, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	team, err := store.TeamByID(ctx, s.DB.R, id)
	if err != nil {
		return nil, mapErr(err)
	}
	return &team, nil
}

func (s *Service) MyTeams(ctx context.Context, a Actor) ([]store.Member, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	m, err := store.ListUserTeams(ctx, s.DB.R, a.UserID)
	return list(m, mapErr(err))
}

func (s *Service) RenameTeam(ctx context.Context, a Actor, teamID int64, name string) error {
	name, err := validateName("team", name)
	if err != nil {
		return err
	}
	return s.write(ctx, a, func(t *wtx) error {
		if err := s.requireTeamAdmin(ctx, t.Tx, a, teamID); err != nil {
			return err
		}
		old, err := store.TeamByID(ctx, t.Tx, teamID)
		if err != nil {
			return err
		}
		if err := store.RenameTeam(ctx, t.Tx, teamID, name); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvTeamUpdated, Entity: "team",
			EntityID: teamID, TeamID: teamID, Field: "name", OldValue: old.Name, NewValue: name})
	})
}

func (s *Service) SetTeamProfile(ctx context.Context, a Actor, teamID int64, avatar, description string) error {
	if err := validateAvatar(avatar); err != nil {
		return err
	}
	description = strings.TrimSpace(description)
	if len([]rune(description)) > maxBio {
		return invalidField("description", "a description is at most %d characters", maxBio)
	}
	return s.write(ctx, a, func(t *wtx) error {
		if err := s.requireTeamAdmin(ctx, t.Tx, a, teamID); err != nil {
			return err
		}
		if err := store.SetTeamProfile(ctx, t.Tx, teamID, avatar, description); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvTeamUpdated, Entity: "team",
			EntityID: teamID, TeamID: teamID, Field: "profile"})
	})
}

func (s *Service) ArchiveTeam(ctx context.Context, a Actor, teamID int64, archived bool) error {
	if err := RequireInstanceAdmin(a); err != nil {
		return err
	}
	return s.write(ctx, a, func(t *wtx) error {
		team, err := store.TeamByID(ctx, t.Tx, teamID)
		if errors.Is(err, store.ErrNotFound) {
			return errf(CodeNotFound, "that team does not exist")
		}
		if err != nil || archived == (team.ArchivedAt != 0) {
			return err
		}
		at := t.now
		if !archived {
			at = 0
		}
		if err := store.ArchiveTeam(ctx, t.Tx, teamID, at); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvTeamArchived, Entity: "team",
			EntityID: teamID, TeamID: teamID, Field: "archived",
			NewValue: strconv.FormatBool(archived)})
	})
}

func (s *Service) ListMembers(ctx context.Context, a Actor, teamID int64) ([]store.Member, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	m, err := store.ListMembers(ctx, s.DB.R, teamID)
	return list(m, mapErr(err))
}

func (s *Service) SetMember(ctx context.Context, a Actor, teamID, userID int64, role string) error {
	if role != "admin" && role != "member" {
		return invalidField("role", "a role is admin or member")
	}
	return s.write(ctx, a, func(t *wtx) error {
		if err := s.requireTeamAdmin(ctx, t.Tx, a, teamID); err != nil {
			return err
		}
		u, err := store.UserByID(ctx, t.Tx, userID)
		if err != nil {
			return err
		}
		if err := store.SetMember(ctx, t.Tx, teamID, userID, role, t.now); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvMemberAdded, Entity: "team",
			EntityID: teamID, TeamID: teamID, Field: "member",
			NewValue: u.Username + " (" + role + ")"})
	})
}

func (s *Service) RemoveMember(ctx context.Context, a Actor, teamID, userID int64) error {
	return s.write(ctx, a, func(t *wtx) error {
		if err := s.requireTeamAdmin(ctx, t.Tx, a, teamID); err != nil {
			return err
		}
		u, err := store.UserByID(ctx, t.Tx, userID)
		if err != nil {
			return err
		}
		if err := store.RemoveMember(ctx, t.Tx, teamID, userID); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvMemberRemoved, Entity: "team",
			EntityID: teamID, TeamID: teamID, Field: "member", OldValue: u.Username})
	})
}

func (s *Service) ListWorkStates(ctx context.Context, a Actor, teamID int64) ([]store.WorkState, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	states, err := store.ListWorkStates(ctx, s.DB.R, teamID)
	return list(states, mapErr(err))
}

func (s *Service) CreateWorkState(ctx context.Context, a Actor, teamID int64, name, role string) (*store.WorkState, error) {
	name, err := validateName("work state", name)
	if err != nil {
		return nil, err
	}
	if role != "" && !validRole(role) {
		return nil, invalidField("role", "a role is default, accepted, rejected or final")
	}
	var out *store.WorkState
	err = s.write(ctx, a, func(t *wtx) error {
		if err := s.requireTeamAdmin(ctx, t.Tx, a, teamID); err != nil {
			return err
		}
		existing, err := store.ListWorkStates(ctx, t.Tx, teamID)
		if err != nil {
			return err
		}
		if role != "" {
			for _, e := range existing {
				if e.Role == role {
					return errf(CodeConflict, "%q already holds the %s role", e.Name, role)
				}
			}
		}
		at := afterWorkInProgress(existing)
		st := store.WorkState{TeamID: teamID, Name: name, Role: role,
			Position: int64(at + 1), CreatedAt: t.now}
		id, err := store.CreateWorkState(ctx, t.Tx, st)
		if err != nil {
			return err
		}
		st.ID = id
		if err := store.NumberWorkStates(ctx, t.Tx, slices.Insert(existing, at, st)); err != nil {
			return err
		}
		out = &st
		return t.log(ctx, store.Event{Kind: store.EvStateCreated, Entity: "work_state",
			EntityID: id, TeamID: teamID, NewValue: name})
	})
	return out, err
}

func afterWorkInProgress(states []store.WorkState) int {
	for i, st := range slices.Backward(states) {
		if st.Role == "" || st.Role == store.RoleAccepted {
			return i + 1
		}
	}
	return len(states)
}

func (s *Service) UpdateWorkState(ctx context.Context, a Actor, stateID int64, name, role string, position int64) error {
	if role != "" && !validRole(role) {
		return invalidField("role", "a role is default, accepted, rejected or final")
	}
	name = strings.TrimSpace(name)
	return s.write(ctx, a, func(t *wtx) error {
		st, err := store.WorkStateByID(ctx, t.Tx, stateID)
		if err != nil {
			return err
		}
		if err := s.requireTeamAdmin(ctx, t.Tx, a, st.TeamID); err != nil {
			return err
		}
		before, err := store.ListWorkStates(ctx, t.Tx, st.TeamID)
		if err != nil {
			return err
		}
		old := st
		if name != "" && name != old.Name {
			if st.Name, err = validateName("work state", name); err != nil {
				return err
			}
		}
		st.Role = role
		at := slices.IndexFunc(before, func(e store.WorkState) bool { return e.ID == st.ID })
		to := at
		if position > 0 {
			to = int(min(position, int64(len(before)))) - 1
		}
		if role != "" {
			for _, e := range before {
				if e.Role == role && e.ID != st.ID {
					e.Role = ""
					if err := store.UpdateWorkState(ctx, t.Tx, e); err != nil {
						return err
					}
					if err := t.log(ctx, store.Event{Kind: store.EvStateUpdated, Entity: "work_state",
						EntityID: e.ID, TeamID: e.TeamID, Field: "state",
						OldValue: e.Name + " " + role, NewValue: e.Name}); err != nil {
						return err
					}
				}
			}
		}
		if err := store.UpdateWorkState(ctx, t.Tx, st); err != nil {
			return err
		}
		if err := s.requireAllRoles(ctx, t, st.TeamID); err != nil {
			return err
		}
		if to != at {
			inOrder := slices.Insert(slices.Delete(before, at, at+1), to, st)
			if err := store.NumberWorkStates(ctx, t.Tx, inOrder); err != nil {
				return err
			}
		}
		field, oldValue, newValue := "state", old.Name+" "+old.Role, st.Name+" "+st.Role
		if old.Name == st.Name && old.Role == st.Role {
			if to == at {
				return nil
			}
			field = "order"
			oldValue = st.Name + " " + strconv.Itoa(at+1)
			newValue = st.Name + " " + strconv.Itoa(to+1)
		}
		return t.log(ctx, store.Event{Kind: store.EvStateUpdated, Entity: "work_state",
			EntityID: st.ID, TeamID: st.TeamID, Field: field,
			OldValue: oldValue, NewValue: newValue})
	})
}

func (s *Service) DeleteWorkState(ctx context.Context, a Actor, stateID int64) error {
	return s.write(ctx, a, func(t *wtx) error {
		st, err := store.WorkStateByID(ctx, t.Tx, stateID)
		if err != nil {
			return err
		}
		if err := s.requireTeamAdmin(ctx, t.Tx, a, st.TeamID); err != nil {
			return err
		}
		if st.Role != "" {
			return errf(CodeInvalid, "%q holds the %s role; give the role to another state first",
				st.Name, st.Role)
		}
		if err := store.DeleteWorkState(ctx, t.Tx, stateID); err != nil {
			return errf(CodeConflict, "%s", err.Error())
		}
		left, err := store.ListWorkStates(ctx, t.Tx, st.TeamID)
		if err != nil {
			return err
		}
		if err := store.NumberWorkStates(ctx, t.Tx, left); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvStateDeleted, Entity: "work_state",
			EntityID: stateID, TeamID: st.TeamID, OldValue: st.Name})
	})
}

func (s *Service) requireAllRoles(ctx context.Context, t *wtx, teamID int64) error {
	states, err := store.ListWorkStates(ctx, t.Tx, teamID)
	if err != nil {
		return err
	}
	held := map[string]bool{}
	for _, st := range states {
		held[st.Role] = true
	}
	for _, role := range []string{store.RoleDefault, store.RoleAccepted, store.RoleRejected, store.RoleFinal} {
		if !held[role] {
			return errf(CodeInvalid, "a team must always have a %s state", role)
		}
	}
	return nil
}

func validRole(role string) bool {
	switch role {
	case store.RoleDefault, store.RoleAccepted, store.RoleRejected, store.RoleFinal:
		return true
	}
	return false
}
