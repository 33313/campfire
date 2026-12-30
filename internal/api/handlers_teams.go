package api

import (
	"fmt"
	"net/http"

	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/store"
)

func (s *Server) listTeams(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.ListTeams(r.Context(), a, queryBool(r, "includeArchived"))
}

func (s *Server) createTeam(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Name, ShortCode string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.svc.CreateTeam(r.Context(), a, in.Name, in.ShortCode)
}

func (s *Server) getTeam(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.svc.Team(r.Context(), a, id)
}

func (s *Server) updateTeam(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var in struct {
		Name        *string
		Avatar      *string
		Description *string
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Name != nil {
		if err := s.svc.RenameTeam(r.Context(), a, id, *in.Name); err != nil {
			return nil, err
		}
	}
	if in.Avatar != nil || in.Description != nil {
		t, err := s.svc.Team(r.Context(), a, id)
		if err != nil {
			return nil, err
		}
		if in.Avatar != nil {
			t.Avatar = *in.Avatar
		}
		if in.Description != nil {
			t.Description = *in.Description
		}
		if err := s.svc.SetTeamProfile(r.Context(), a, id, t.Avatar, t.Description); err != nil {
			return nil, err
		}
	}
	return s.svc.Team(r.Context(), a, id)
}

func (s *Server) archiveTeam(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var in struct{ Archived bool }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return nil, s.svc.ArchiveTeam(r.Context(), a, id, in.Archived)
}

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.svc.ListMembers(r.Context(), a, id)
}

func (s *Server) setMember(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	teamID, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	userID, err := pathID(r, "userId")
	if err != nil {
		return nil, err
	}
	var in struct{ Role string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return nil, s.svc.SetMember(r.Context(), a, teamID, userID, in.Role)
}

func (s *Server) removeMember(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	teamID, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	userID, err := pathID(r, "userId")
	if err != nil {
		return nil, err
	}
	return nil, s.svc.RemoveMember(r.Context(), a, teamID, userID)
}

func (s *Server) listStates(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.svc.ListWorkStates(r.Context(), a, id)
}

func (s *Server) createState(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var in struct{ Name, Role string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.svc.CreateWorkState(r.Context(), a, id, in.Name, in.Role)
}

func (s *Server) updateState(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var in struct {
		Name, Role string
		Position   int64
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return nil, s.svc.UpdateWorkState(r.Context(), a, id, in.Name, in.Role, in.Position)
}

func (s *Server) deleteState(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return nil, s.svc.DeleteWorkState(r.Context(), a, id)
}

func filterFrom(r *http.Request) core.Filter {
	return core.Filter{
		Query:   r.URL.Query().Get("csql"),
		ViewIDs: queryInts(r, "view"),
		TZ:      r.URL.Query().Get("tz"),

		HideDoneBuckets: queryBool(r, "hideDoneBuckets"),
		NoDescriptions:  true,
		Loaded:          loadedFrom(r),
	}
}

func loadedFrom(r *http.Request) map[int64]core.Loaded {
	out := map[int64]core.Loaded{}
	for _, raw := range r.URL.Query()["loaded"] {
		var stateID int64
		var l core.Loaded
		if _, err := fmt.Sscanf(raw, "%d:%d:%d", &stateID, &l.Count, &l.LastID); err == nil {
			out[stateID] = l
		}
	}
	return out
}

func (s *Server) board(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.svc.Board(r.Context(), a, id, filterFrom(r), queryBool(r, "allDone"), int(queryInt(r, "limit")))
}

func (s *Server) boardColumn(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	stateID, err := pathID(r, "stateId")
	if err != nil {
		return nil, err
	}
	return s.svc.BoardColumn(r.Context(), a, id, stateID, filterFrom(r), queryBool(r, "allDone"),
		r.URL.Query().Get("cursor"), int(queryInt(r, "limit")))
}

func (s *Server) backlog(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.svc.Backlog(r.Context(), a, id, filterFrom(r), r.URL.Query().Get("cursor"), int(queryInt(r, "limit")))
}

func (s *Server) listViews(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.svc.ListSavedViews(r.Context(), a, id)
}

func (s *Server) createView(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in core.ViewInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.svc.CreateSavedView(r.Context(), a, in)
}

func (s *Server) updateView(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var in core.ViewInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.svc.UpdateSavedView(r.Context(), a, id, in)
}

func (s *Server) deleteView(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return nil, s.svc.DeleteSavedView(r.Context(), a, id)
}

func bucketFilterFrom(r *http.Request) core.Filter {
	f := filterFrom(r)
	f.Text = r.URL.Query().Get("q")
	f.HideDoneBuckets = !queryBool(r, "all")
	return f
}

func (s *Server) bucketIndex(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	cards, cursor, err := s.svc.BucketIndex(r.Context(), a, queryInt(r, "team"), r.URL.Query().Get("scope"),
		bucketFilterFrom(r), r.URL.Query().Get("cursor"), int(queryInt(r, "limit")))
	if err != nil {
		return nil, err
	}
	return map[string]any{"buckets": cards, "cursor": cursor}, nil
}

func (s *Server) bucketStates(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.BucketStates(r.Context(), a, queryInt(r, "team"), r.URL.Query().Get("scope"), bucketFilterFrom(r))
}

func (s *Server) listLabels(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.ListLabels(r.Context(), a)
}

func (s *Server) log(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	f := store.EventFilter{
		ItemID:    queryInt(r, "item"),
		TeamID:    queryInt(r, "team"),
		ActorID:   queryInt(r, "actor"),
		Field:     r.URL.Query().Get("field"),
		AgentOnly: queryBool(r, "agent"),
	}
	return s.svc.Log(r.Context(), a, f, queryInt(r, "before"), int(queryInt(r, "limit")))
}
