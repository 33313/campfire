package core

import "context"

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
