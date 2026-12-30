package core

import (
	"context"

	"github.com/33313/campfire/internal/store"
)

const (
	BulkState    = "state"
	BulkAssignee = "assignee"
	BulkPriority = "priority"
	BulkBucket   = "bucket"
)

type BulkEdit struct {
	ItemIDs []int64 `json:"itemIds"`
	Field   string  `json:"field"`
	Value   int64   `json:"value"`
	Reason  string  `json:"reason,omitempty"`
	Note    string  `json:"note,omitempty"`
}

type BulkRefusal struct {
	ItemID int64  `json:"itemId"`
	Reason string `json:"reason"`
}

type BulkResult struct {
	Changed []*Item       `json:"changed"`
	Refused []BulkRefusal `json:"refused"`
}

func (s *Service) ApplyBulkEdit(ctx context.Context, a Actor, in BulkEdit) (*BulkResult, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	if len(in.ItemIDs) == 0 {
		return nil, invalidField("itemIds", "select something first")
	}
	if len(in.ItemIDs) > 500 {
		return nil, invalidField("itemIds", "at most 500 items at a time")
	}

	out := &BulkResult{Changed: []*Item{}, Refused: []BulkRefusal{}}
	for _, id := range in.ItemIDs {
		var it *Item
		var err error
		switch in.Field {
		case BulkState:
			it, err = s.MoveItem(ctx, a, id, in.Value, in.Reason, in.Note)
		case BulkAssignee:
			v := in.Value
			it, err = s.UpdateItem(ctx, a, id, ItemPatch{AssigneeID: &v})
		case BulkPriority:
			v := in.Value
			it, err = s.UpdateItem(ctx, a, id, ItemPatch{Priority: &v})
		case BulkBucket:
			v := in.Value
			it, err = s.UpdateItem(ctx, a, id, ItemPatch{BucketID: &v})
		default:
			return nil, invalidField("field", "a bulk edit changes state, assignee, priority or bucket")
		}
		if err != nil {
			out.Refused = append(out.Refused, BulkRefusal{ItemID: id, Reason: reasonOf(err)})
			continue
		}
		out.Changed = append(out.Changed, it)
	}
	return out, nil
}

func reasonOf(err error) string {
	if e, ok := err.(*Error); ok {
		return e.Message
	}
	return err.Error()
}

func (s *Service) DeleteItem(ctx context.Context, a Actor, itemID int64) error {
	if err := RequireInstanceAdmin(a); err != nil {
		return err
	}
	return s.write(ctx, a, func(t *wtx) error {
		it, err := store.ItemByID(ctx, t.Tx, itemID)
		if err != nil {
			return err
		}
		name := it.Identifier + " " + it.Title
		tickets, _, err := store.ListItems(ctx, t.Tx, store.ItemFilter{BucketIDs: []int64{it.ID}}, "", -1)
		if err != nil {
			return err
		}
		for _, ticket := range tickets {
			ticket.BucketID, ticket.UpdatedAt = 0, t.now
			if err := store.UpdateItem(ctx, t.Tx, &ticket); err != nil {
				return err
			}
			if err := t.logField(ctx, ticket, "bucket", name, "0"); err != nil {
				return err
			}
		}
		if err := t.log(ctx, store.Event{Kind: store.EvItemDeleted, Entity: "item",
			EntityID: it.ID, TeamID: it.TeamID, OldValue: name}); err != nil {
			return err
		}
		return store.DeleteItem(ctx, t.Tx, itemID)
	})
}

func (s *Service) ItemImpact(ctx context.Context, a Actor, itemID int64) (items, teams int, err error) {
	if err := requireUser(a); err != nil {
		return 0, 0, err
	}
	items, teams, err = store.BucketImpact(ctx, s.DB.R, itemID)
	return items, teams, mapErr(err)
}

func (s *Service) ReassignBucket(ctx context.Context, a Actor, bucketID, teamID int64) (*Item, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	var out *Item
	err := s.write(ctx, a, func(t *wtx) error {
		it, err := store.ItemByID(ctx, t.Tx, bucketID)
		if err != nil {
			return err
		}
		if it.Kind != store.KindBucket {
			return invalidField("bucketId", "a ticket's owning team cannot change")
		}
		if it.TeamID == teamID {
			return nil
		}
		from, err := store.WorkStateByID(ctx, t.Tx, it.StateID)
		if err != nil {
			return err
		}
		target, err := s.matchingState(ctx, t, teamID, from)
		if err != nil {
			return err
		}
		before := it
		it.TeamID, it.StateID = teamID, target.ID
		if it.Rank, err = store.RankAtEnd(ctx, t.Tx, target.ID); err != nil {
			return err
		}
		it.UpdatedAt = t.now
		if err := store.UpdateItem(ctx, t.Tx, &it); err != nil {
			return err
		}
		if err := s.logDiff(ctx, t, before, it); err != nil {
			return err
		}
		out, err = s.loadItem(ctx, t.Tx, bucketID)
		return err
	})
	return out, err
}

func (s *Service) matchingState(ctx context.Context, t *wtx, teamID int64, from store.WorkState) (store.WorkState, error) {
	role := from.Role
	if role == "" {
		role = store.RoleDefault
	}
	return store.WorkStateByRole(ctx, t.Tx, teamID, role)
}
