package core

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/33313/campfire/internal/store"
)

type Actor struct {
	UserID       int64
	Username     string
	IsAdmin      bool
	AgentTokenID int64
	SessionID    int64
}

func (a Actor) authenticated() bool { return a.UserID != 0 }

type Service struct {
	DB *store.DB

	Notify func(store.Event)

	Clock func() int64

	AutomaticUpdatesDefault bool
}

func New(db *store.DB) *Service {
	return &Service{DB: db, Clock: store.Now}
}

type wtx struct {
	*sql.Tx
	svc     *Service
	actor   Actor
	now     int64
	pending []store.Event
}

func (t *wtx) log(ctx context.Context, e store.Event) error {
	e.At = t.now
	e.ActorID = t.actor.UserID
	e.AgentTokenID = t.actor.AgentTokenID
	if e.ItemID != 0 && e.ItemIdentifier == "" {
		if identifier, bucket, err := store.IdentifiersOf(ctx, t.Tx, e.ItemID); err == nil {
			e.ItemIdentifier, e.BucketIdentifier = identifier, bucket
		}
	}
	if e.LiveOnly() {
		t.pending = append(t.pending, e)
		return nil
	}
	seq, err := store.AppendEvent(ctx, t.Tx, e)
	if err != nil {
		return err
	}
	e.Seq = seq
	t.pending = append(t.pending, e)
	return nil
}

func (t *wtx) logField(ctx context.Context, it store.Item, field, old, new string) error {
	return t.log(ctx, store.Event{
		Kind: store.EvItemUpdated, Entity: "item", EntityID: it.ID,
		ItemID: it.ID, TeamID: it.TeamID, Field: field, OldValue: old, NewValue: new,
	})
}

func (s *Service) write(ctx context.Context, a Actor, fn func(*wtx) error) error {
	t := &wtx{svc: s, actor: a, now: s.Clock()}
	err := s.DB.Write(ctx, func(tx *sql.Tx) error {
		t.Tx = tx
		t.pending = t.pending[:0]
		if a.authenticated() {
			if active, err := store.IsActive(ctx, tx, a.UserID); err != nil {
				return err
			} else if !active {
				return errSignedOut
			}
		}
		return fn(t)
	})
	if err != nil {
		return mapErr(err)
	}
	if s.Notify != nil {
		for _, e := range t.pending {
			s.Notify(e)
		}
	}
	return nil
}

func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrNotFound):
		return errNotFound
	case errors.Is(err, store.ErrConflict):
		return &Error{Code: CodeConflict, Message: store.ErrConflict.Error()}
	case errors.Is(err, store.ErrStaleCursor):
		return invalidField("cursor", "%s", store.ErrStaleCursor)
	case store.IsUniqueViolation(err):
		return taken(store.ConstraintIndex(err))
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return err
}

const sessionLifetime = 30 * 24 * time.Hour

func list[T any](in []T, err error) ([]T, error) {
	if in == nil {
		in = []T{}
	}
	return in, err
}
