package api

import (
	"fmt"
	"net/http"

	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/store"
)

func (s *Server) listTeams(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.ListTeams(r.Context(), a, queryFrom(r).flag("includeArchived"))
}

func (s *Server) createTeam(w http.ResponseWriter, r *http.Request, a core.Actor, in struct{ Name, ShortCode string }) (any, error) {
	return s.svc.CreateTeam(r.Context(), a, in.Name, in.ShortCode)
}

func (s *Server) updateTeam(w http.ResponseWriter, r *http.Request, a core.Actor, id int64, in struct {
	Name        *string
	Avatar      *string
	Description *string
}) (any, error) {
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

func (s *Server) archiveTeam(w http.ResponseWriter, r *http.Request, a core.Actor, id int64, in struct{ Archived bool }) (any, error) {
	return nil, s.svc.ArchiveTeam(r.Context(), a, id, in.Archived)
}

func (s *Server) setMember(w http.ResponseWriter, r *http.Request, a core.Actor, teamID int64) (any, error) {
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

func (s *Server) removeMember(w http.ResponseWriter, r *http.Request, a core.Actor, teamID int64) (any, error) {
	userID, err := pathID(r, "userId")
	if err != nil {
		return nil, err
	}
	return nil, s.svc.RemoveMember(r.Context(), a, teamID, userID)
}

func (s *Server) createState(w http.ResponseWriter, r *http.Request, a core.Actor, id int64, in struct{ Name, Role string }) (any, error) {
	return s.svc.CreateWorkState(r.Context(), a, id, in.Name, in.Role)
}

func (s *Server) updateState(w http.ResponseWriter, r *http.Request, a core.Actor, id int64, in struct {
	Name, Role string
	Position   int64
}) (any, error) {
	return nil, s.svc.UpdateWorkState(r.Context(), a, id, in.Name, in.Role, in.Position)
}

func (q query) filter() core.Filter {
	f := core.Filter{Query: q.Get("csql"), ViewIDs: q.numbers("view"), TZ: q.Get("tz"),
		HideDoneBuckets: q.flag("hideDoneBuckets"), NoDescriptions: true}
	for _, raw := range q.Values["loaded"] {
		var stateID int64
		var l core.Loaded
		if _, err := fmt.Sscanf(raw, "%d:%d:%d", &stateID, &l.Count, &l.LastID); err == nil {
			if f.Loaded == nil {
				f.Loaded = make(map[int64]core.Loaded)
			}
			f.Loaded[stateID] = l
		}
	}
	return f
}

func (s *Server) board(w http.ResponseWriter, r *http.Request, a core.Actor, id int64) (any, error) {
	q := queryFrom(r)
	return s.svc.Board(r.Context(), a, id, q.filter(), q.flag("allDone"), q.limit())
}

func (s *Server) boardColumn(w http.ResponseWriter, r *http.Request, a core.Actor, id int64) (any, error) {
	q := queryFrom(r)
	stateID, err := pathID(r, "stateId")
	if err != nil {
		return nil, err
	}
	return s.svc.BoardColumn(r.Context(), a, id, stateID, q.filter(), q.flag("allDone"),
		q.Get("cursor"), q.limit())
}

func (s *Server) backlog(w http.ResponseWriter, r *http.Request, a core.Actor, id int64) (any, error) {
	q := queryFrom(r)
	return s.svc.Backlog(r.Context(), a, id, q.filter(), q.Get("cursor"), q.limit())
}

func (s *Server) updateView(w http.ResponseWriter, r *http.Request, a core.Actor, id int64, in core.ViewInput) (any, error) {
	return s.svc.UpdateSavedView(r.Context(), a, id, in)
}

func (q query) bucketFilter() core.Filter {
	f := q.filter()
	f.Text = q.Get("q")
	f.HideDoneBuckets = !q.flag("all")
	return f
}

func (s *Server) bucketIndex(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	q := queryFrom(r)
	cards, cursor, err := s.svc.BucketIndex(r.Context(), a, q.number("team"), q.Get("scope"),
		q.bucketFilter(), q.Get("cursor"), q.limit())
	if err != nil {
		return nil, err
	}
	return map[string]any{"buckets": cards, "cursor": cursor}, nil
}

func (s *Server) bucketStates(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	q := queryFrom(r)
	return s.svc.BucketStates(r.Context(), a, q.number("team"), q.Get("scope"), q.bucketFilter())
}

func (s *Server) log(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	q := queryFrom(r)
	f := store.EventFilter{
		ItemID:    q.number("item"),
		TeamID:    q.number("team"),
		ActorID:   q.number("actor"),
		Field:     q.Get("field"),
		AgentOnly: q.flag("agent"),
	}
	return s.svc.Log(r.Context(), a, f, q.number("before"), q.limit())
}
