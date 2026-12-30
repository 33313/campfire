package core

import (
	"context"
	"strings"

	"github.com/33313/campfire/internal/store"
)

func (s *Service) MoveItem(ctx context.Context, a Actor, itemID, stateID int64, reason, note string) (*Item, error) {
	var out *Item
	err := s.write(ctx, a, func(t *wtx) error {
		it, err := store.ItemByID(ctx, t.Tx, itemID)
		if err != nil {
			return err
		}
		if err := s.requireItemEdit(ctx, t.Tx, a, it); err != nil {
			return err
		}
		if err := s.moveItem(ctx, t, &it, stateID, reason, note); err != nil {
			return err
		}
		out, err = s.loadItem(ctx, t.Tx, itemID)
		return err
	})
	return out, err
}

func (s *Service) moveItem(ctx context.Context, t *wtx, it *store.Item, stateID int64, reason, note string) error {
	target, err := store.WorkStateByID(ctx, t.Tx, stateID)
	if err != nil {
		return err
	}
	if target.TeamID != it.TeamID {
		return invalidField("stateId", "that work state belongs to another team")
	}
	from, err := store.WorkStateByID(ctx, t.Tx, it.StateID)
	if err != nil {
		return err
	}
	if target.Role == store.RoleRejected {
		if reason != store.ReasonCancelled && reason != store.ReasonDuplicate {
			return invalidField("reason", "rejecting needs a reason: cancelled or duplicate")
		}
	} else {
		reason, note = "", ""
	}
	if target.ID == from.ID && reason == it.RejectReason && note == it.RejectNote {
		return nil
	}

	it.StateID = target.ID
	it.RejectReason, it.RejectNote = reason, strings.TrimSpace(note)
	if from.Role == store.RoleDefault && target.Role != store.RoleDefault && it.ActualStart == 0 {
		it.ActualStart = t.now
	}
	switch {
	case target.Terminal():
		it.ActualEnd = t.now
	case from.Terminal():
		it.ActualEnd = 0
	}
	if target.ID != from.ID {
		rank, err := store.RankAtEnd(ctx, t.Tx, target.ID)
		if err != nil {
			return err
		}
		it.Rank = rank
	}
	it.UpdatedAt = t.now
	if err := store.UpdateItem(ctx, t.Tx, it); err != nil {
		return err
	}
	newValue := target.Name
	if reason != "" {
		newValue = target.Name + " (" + reason + ")"
	}
	return t.log(ctx, store.Event{Kind: store.EvItemStateChanged, Entity: "item",
		EntityID: it.ID, ItemID: it.ID, TeamID: it.TeamID, Field: "state",
		OldValue: from.Name, NewValue: newValue})
}

func (s *Service) RankItem(ctx context.Context, a Actor, itemID, stateID, afterID, beforeID int64) (*Item, error) {
	var out *Item
	err := s.write(ctx, a, func(t *wtx) error {
		it, err := store.ItemByID(ctx, t.Tx, itemID)
		if err != nil {
			return err
		}
		if err := s.requireItemEdit(ctx, t.Tx, a, it); err != nil {
			return err
		}
		moved := stateID != 0 && stateID != it.StateID
		if moved {
			if err := s.moveItem(ctx, t, &it, stateID, "", ""); err != nil {
				return err
			}
		}
		rank, err := store.RankBetweenItems(ctx, t.Tx, it.StateID, afterID, beforeID)
		if err != nil {
			return errf(CodeInvalid, "%s", err.Error())
		}
		it.Rank, it.UpdatedAt = rank, t.now
		if err := store.UpdateItem(ctx, t.Tx, &it); err != nil {
			if !store.IsUniqueViolation(err) {
				return err
			}
			if it.Rank, err = store.RankAfterExisting(ctx, t.Tx, it.StateID, afterID); err != nil {
				return err
			}
			if err := store.UpdateItem(ctx, t.Tx, &it); err != nil {
				return err
			}
		}
		if !moved {
			if err := t.log(ctx, store.Event{Kind: store.EvItemReordered, Entity: "item", EntityID: it.ID,
				ItemID: it.ID, TeamID: it.TeamID, ItemVersion: it.Version}); err != nil {
				return err
			}
		}
		out, err = s.loadItem(ctx, t.Tx, itemID)
		return err
	})
	return out, err
}

func (s *Service) Clone(ctx context.Context, a Actor, itemID int64) (*Item, error) {
	var out *Item
	err := s.write(ctx, a, func(t *wtx) error {
		src, err := store.ItemByID(ctx, t.Tx, itemID)
		if err != nil {
			return err
		}
		if src.Kind != store.KindTicket {
			return invalidField("itemId", "only a ticket can be cloned")
		}
		if err := s.requireItemEdit(ctx, t.Tx, a, src); err != nil {
			return err
		}
		created, err := s.derive(ctx, t, src, src.Title, "cloned_from")
		if err != nil {
			return err
		}
		out, err = s.loadItem(ctx, t.Tx, created.ID)
		return err
	})
	return out, err
}

type SplitResult struct {
	Source *Item   `json:"source"`
	New    []*Item `json:"new"`
}

func (s *Service) Split(ctx context.Context, a Actor, itemID int64, titles []string, rejectSource bool) (*SplitResult, error) {
	if len(titles) == 0 {
		return nil, invalidField("titles", "a split needs at least one new title")
	}
	var out *SplitResult
	err := s.write(ctx, a, func(t *wtx) error {
		src, err := store.ItemByID(ctx, t.Tx, itemID)
		if err != nil {
			return err
		}
		if src.Kind != store.KindTicket {
			return invalidField("itemId", "only a ticket can be split")
		}
		if err := s.requireItemEdit(ctx, t.Tx, a, src); err != nil {
			return err
		}
		res := &SplitResult{}
		var made []store.Item
		for _, title := range titles {
			title, err := validateTitle(title)
			if err != nil {
				return err
			}
			created, err := s.derive(ctx, t, src, title, "split_from")
			if err != nil {
				return err
			}
			if err := s.addRelation(ctx, t, created, src, store.RelFollowsUp); err != nil {
				return err
			}
			for _, sibling := range made {
				if err := s.addRelation(ctx, t, sibling, created, store.RelRelatesTo); err != nil {
					return err
				}
			}
			made = append(made, created)
		}
		for _, created := range made {
			full, err := s.loadItem(ctx, t.Tx, created.ID)
			if err != nil {
				return err
			}
			res.New = append(res.New, full)
		}
		if rejectSource {
			rejected, err := store.WorkStateByRole(ctx, t.Tx, src.TeamID, store.RoleRejected)
			if err != nil {
				return err
			}
			if err := s.moveItem(ctx, t, &src, rejected.ID, store.ReasonCancelled, ""); err != nil {
				return err
			}
		}
		if res.Source, err = s.loadItem(ctx, t.Tx, itemID); err != nil {
			return err
		}
		out = res
		return nil
	})
	return out, err
}

func (s *Service) derive(ctx context.Context, t *wtx, src store.Item, title, sourceField string) (store.Item, error) {
	if err := requireActiveTeam(ctx, t.Tx, src.TeamID); err != nil {
		return store.Item{}, err
	}
	def, err := store.WorkStateByRole(ctx, t.Tx, src.TeamID, store.RoleDefault)
	if err != nil {
		return store.Item{}, err
	}
	assigneeID := src.AssigneeID
	if active, err := store.IsActive(ctx, t.Tx, assigneeID); err != nil {
		return store.Item{}, err
	} else if !active {
		assigneeID = 0
	}
	created, err := store.CreateItem(ctx, t.Tx, store.Item{
		Kind: store.KindTicket, OriginTeamID: src.TeamID, TeamID: src.TeamID,
		Title: title, Description: src.Description, ReporterID: t.actor.UserID,
		AssigneeID: assigneeID, Priority: src.Priority, BucketID: src.BucketID,
		StateID: def.ID, CreatedAt: t.now, UpdatedAt: t.now,
	})
	if err != nil {
		return store.Item{}, err
	}
	if _, err := store.SyncMedia(ctx, t.Tx, created.ID, 0, created.Description); err != nil {
		return store.Item{}, err
	}
	if err := t.log(ctx, store.Event{Kind: store.EvItemCreated, Entity: "item",
		EntityID: created.ID, ItemID: created.ID, TeamID: created.TeamID,
		NewValue: created.Title, Field: sourceField, OldValue: src.Identifier}); err != nil {
		return store.Item{}, err
	}
	labels, err := store.ItemLabels(ctx, t.Tx, src.ID)
	if err != nil {
		return store.Item{}, err
	}
	for _, l := range labels {
		if _, err := store.AddItemLabel(ctx, t.Tx, created.ID, l.ID); err != nil {
			return store.Item{}, err
		}
	}
	return created, nil
}
