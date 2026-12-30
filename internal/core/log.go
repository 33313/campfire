package core

import (
	"context"
	"errors"
	"time"

	"github.com/33313/campfire/internal/auth"
	"github.com/33313/campfire/internal/store"
)

type LogPage struct {
	Events []store.Event `json:"events"`
	Cursor int64         `json:"cursor,omitempty"`
}

func (s *Service) Log(ctx context.Context, a Actor, f store.EventFilter, beforeSeq int64, limit int) (*LogPage, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	if f.ItemID == 0 && f.TeamID == 0 && !a.IsAdmin {
		return nil, errForbidden
	}
	if f.After != nil && beforeSeq != 0 {
		return nil, invalidField("after", "give before or after, not both")
	}
	limit = clampLimit(limit)
	events, err := store.ListEvents(ctx, s.DB.R, f, beforeSeq, limit)
	if err != nil {
		return nil, mapErr(err)
	}
	page := &LogPage{Events: events}
	if page.Events == nil {
		page.Events = []store.Event{}
	}
	if len(events) == limit {
		page.Cursor = events[len(events)-1].Seq
	}
	return page, nil
}

func (s *Service) LatestSeq(ctx context.Context) (int64, error) {
	seq, err := store.LatestSeq(ctx, s.DB.R)
	return seq, mapErr(err)
}

const MaxStreamReplay = 2000

func (s *Service) NotificationFilter(sessionToken string) func(context.Context, int64) (bool, error) {
	var (
		checked time.Time
		admin   bool
	)
	hash := auth.HashToken(sessionToken)
	return func(ctx context.Context, teamID int64) (bool, error) {
		if now := time.Now(); now.Sub(checked) >= time.Second {
			sess, err := store.SessionByToken(ctx, s.DB.R, hash, s.Clock())
			if errors.Is(err, store.ErrNotFound) {
				return false, errSignedOut
			}
			if err != nil {
				return false, err
			}
			u, err := store.UserByID(ctx, s.DB.R, sess.UserID)
			if err != nil {
				return false, err
			}
			checked = now
			admin = u.IsAdmin
		}
		return teamID != 0 || admin, nil
	}
}

func (s *Service) StreamReplay(ctx context.Context, a Actor, afterSeq int64) (events []store.Event, tooFarBehind bool, err error) {
	if err := requireUser(a); err != nil {
		return nil, false, err
	}
	latest, err := store.LatestSeq(ctx, s.DB.R)
	if err != nil {
		return nil, false, mapErr(err)
	}
	if latest-afterSeq > MaxStreamReplay {
		return nil, true, nil
	}
	events, err = store.EventsAfter(ctx, s.DB.R, afterSeq, MaxStreamReplay)
	return events, false, mapErr(err)
}
