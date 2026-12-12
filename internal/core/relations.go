package core

import (
	"context"

	"github.com/33313/campfire/internal/store"
)

func (s *Service) AddRelation(ctx context.Context, a Actor, itemID, toID int64, kind string) (*Item, error) {
	if _, _, ok := store.StoredRelation(kind); !ok {
		return nil, invalidField("kind", "that is not one of the relation types")
	}
	if itemID == toID {
		return nil, invalidField("toId", "an item cannot relate to itself")
	}
	var out *Item
	err := s.write(ctx, a, func(t *wtx) error {
		it, err := store.ItemByID(ctx, t.Tx, itemID)
		if err != nil {
			return err
		}
		other, err := store.ItemByID(ctx, t.Tx, toID)
		if err != nil {
			return err
		}
		if err := s.requireItemEdit(ctx, t.Tx, a, it); err != nil {
			return err
		}
		if err := s.relate(ctx, t, it, other, kind); err != nil {
			return err
		}
		out, err = s.loadItem(ctx, t.Tx, itemID)
		return err
	})
	return out, err
}

func (s *Service) relate(ctx context.Context, t *wtx, it, other store.Item, kind string) error {
	stored, reversed, _ := store.StoredRelation(kind)
	if reversed {
		it, other = other, it
	}
	return s.addRelation(ctx, t, it, other, stored)
}

func (s *Service) addRelation(ctx context.Context, t *wtx, from, to store.Item, kind string) error {
	if _, err := store.AddRelation(ctx, t.Tx, from.ID, to.ID, kind, t.actor.UserID, t.now); err != nil {
		if store.IsUniqueViolation(err) {
			return nil
		}
		return err
	}
	return t.log(ctx, store.Event{Kind: store.EvRelationAdded, Entity: "item",
		EntityID: from.ID, ItemID: from.ID, TeamID: from.TeamID,
		Field: kind, NewValue: to.Identifier})
}

func (s *Service) RemoveRelation(ctx context.Context, a Actor, relationID int64) error {
	return s.write(ctx, a, func(t *wtx) error {
		fromID, toID, kind, err := store.RelationByID(ctx, t.Tx, relationID)
		if err != nil {
			return err
		}
		from, err := store.ItemByID(ctx, t.Tx, fromID)
		if err != nil {
			return err
		}
		to, err := store.ItemByID(ctx, t.Tx, toID)
		if err != nil {
			return err
		}
		if err := s.requireItemEdit(ctx, t.Tx, a, from); err != nil {
			if err2 := s.requireItemEdit(ctx, t.Tx, a, to); err2 != nil {
				return err
			}
		}
		if err := store.RemoveRelation(ctx, t.Tx, relationID); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvRelationRemoved, Entity: "item",
			EntityID: from.ID, ItemID: from.ID, TeamID: from.TeamID,
			Field: kind, OldValue: to.Identifier})
	})
}
