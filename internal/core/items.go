package core

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/33313/campfire/internal/store"
)

type NewItem struct {
	Media       *MediaEdit    `json:"media,omitempty"`
	Kind        string        `json:"kind"`
	TeamID      int64         `json:"teamId"`
	Title       string        `json:"title"`
	Description string        `json:"description,omitempty"`
	AssigneeID  int64         `json:"assigneeId,omitempty"`
	Priority    int64         `json:"priority,omitempty"`
	Icon        string        `json:"icon,omitempty"`
	Color       string        `json:"color,omitempty"`
	BucketID    int64         `json:"bucketId,omitempty"`
	PlannedEnd  string        `json:"plannedEnd,omitempty"`
	Labels      []string      `json:"labels,omitempty"`
	Accepted    bool          `json:"accepted,omitempty"`
	Relations   []NewRelation `json:"relations,omitempty"`
}

type NewRelation struct {
	Kind string `json:"kind"`
	ToID int64  `json:"toId"`
}

type ItemPatch struct {
	Media *MediaEdit `json:"media,omitempty"`

	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	AssigneeID  *int64  `json:"assigneeId,omitempty"`
	Priority    *int64  `json:"priority,omitempty"`
	Icon        *string `json:"icon,omitempty"`
	Color       *string `json:"color,omitempty"`
	BucketID    *int64  `json:"bucketId,omitempty"`
	PlannedEnd  *string `json:"plannedEnd,omitempty"`
	Version     int64   `json:"version,omitempty"`
}

const maxTitle = 300

func validateTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", invalidField("title", "an item needs a title")
	}
	if len([]rune(title)) > maxTitle {
		return "", invalidField("title", "a title is at most %d characters", maxTitle)
	}
	return title, nil
}

func validatePriority(p int64) error {
	if p < 1 || p > 4 {
		return invalidField("priority", "priority is P1 to P4")
	}
	return nil
}

func validatePlannedEnd(d string) error {
	if d == "" {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, d); err != nil {
		return invalidField("plannedEnd", "a planned end is a date that exists, as YYYY-MM-DD")
	}
	return nil
}

func (in *NewItem) normalize() error {
	if in.Kind != store.KindTicket && in.Kind != store.KindBucket {
		return invalidField("kind", "an item is a ticket or a bucket")
	}
	title, err := validateTitle(in.Title)
	if err != nil {
		return err
	}
	in.Title = title
	if in.Priority == 0 {
		in.Priority = 3
	}
	if err := validatePriority(in.Priority); err != nil {
		return err
	}
	if err := validatePlannedEnd(in.PlannedEnd); err != nil {
		return err
	}
	if in.Kind == store.KindBucket {
		if in.BucketID != 0 {
			return invalidField("bucketId", "a bucket cannot go inside another bucket")
		}
		if in.Icon == "" {
			in.Icon = store.DefaultBucketIcon
		}
	} else if in.Icon != "" {
		return invalidField("icon", "a ticket has no icon")
	} else if in.Color != "" {
		return invalidField("color", "a ticket has no colour")
	}
	for _, r := range in.Relations {
		if _, _, ok := store.StoredRelation(r.Kind); !ok {
			return invalidField("relations", "that is not one of the relation types")
		}
	}
	return nil
}

func (s *Service) CreateItem(ctx context.Context, a Actor, in NewItem) (*Item, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}

	var out *Item
	err := s.write(ctx, a, func(t *wtx) error {
		if err := s.requireTeamMember(ctx, t.Tx, a, in.TeamID); err != nil {
			return err
		}
		if err := requireActiveTeam(ctx, t.Tx, in.TeamID); err != nil {
			return err
		}
		if in.Kind == store.KindBucket {
			if err := validIcon(ctx, t.Tx, in.Icon); err != nil {
				return err
			}
		}
		color, err := validColour(ctx, t.Tx, in.Color)
		if err != nil {
			return err
		}
		if in.AssigneeID != 0 {
			if _, err := activeUser(ctx, t.Tx, in.AssigneeID); err != nil {
				return err
			}
		}
		role := store.RoleDefault
		if in.Accepted {
			role = store.RoleAccepted
		}
		st, err := store.WorkStateByRole(ctx, t.Tx, in.TeamID, role)
		if err != nil {
			return err
		}
		it := store.Item{
			Kind: in.Kind, OriginTeamID: in.TeamID, TeamID: in.TeamID,
			Title: in.Title, Description: in.Description, ReporterID: a.UserID,
			AssigneeID: in.AssigneeID, Priority: in.Priority, Icon: in.Icon, Color: color,
			StateID: st.ID, PlannedEnd: in.PlannedEnd,
			CreatedAt: t.now, UpdatedAt: t.now,
		}
		if in.Accepted {
			it.ActualStart = t.now
		}
		if in.BucketID != 0 {
			if err := s.checkBucketTarget(ctx, t.Tx, in.BucketID); err != nil {
				return err
			}
			it.BucketID = in.BucketID
		}
		created, err := store.CreateItem(ctx, t.Tx, it)
		if err != nil {
			return err
		}
		description, err := in.Media.prepare(ctx, t, created, it.Description)
		if err != nil {
			return err
		}
		if description != it.Description {
			if err := store.SetDescription(ctx, t.Tx, created.ID, description); err != nil {
				return err
			}
		}
		if err := in.Media.sync(ctx, t, created.ID, 0, description); err != nil {
			return err
		}
		if err := t.log(ctx, store.Event{Kind: store.EvItemCreated, Entity: "item",
			EntityID: created.ID, ItemID: created.ID, TeamID: created.TeamID,
			NewValue: created.Title}); err != nil {
			return err
		}
		for _, name := range in.Labels {
			if err := s.attachLabel(ctx, t, created, name); err != nil {
				return err
			}
		}
		for _, r := range in.Relations {
			other, err := store.ItemByID(ctx, t.Tx, r.ToID)
			if errors.Is(err, store.ErrNotFound) {
				return invalidField("relations", "a related item does not exist")
			} else if err != nil {
				return err
			}
			if err := s.relate(ctx, t, created, other, r.Kind); err != nil {
				return err
			}
		}
		full, err := s.loadItem(ctx, t.Tx, created.ID)
		if err != nil {
			return err
		}
		out = full
		return nil
	})
	return out, err
}

type Item struct {
	store.Item
	Relations    []store.Relation    `json:"relations,omitempty"`
	PullRequests []store.PullRequest `json:"pullRequests,omitempty"`
	Progress     *store.Progress     `json:"progress,omitempty"`
}

func (s *Service) loadItem(ctx context.Context, q store.Q, id int64) (*Item, error) {
	it, err := store.ItemByID(ctx, q, id)
	if err != nil {
		return nil, err
	}
	out := &Item{Item: it}
	items := []store.Item{it}
	if err := store.LoadLabels(ctx, q, items); err != nil {
		return nil, err
	}
	out.Item = items[0]
	if out.Relations, err = store.ItemRelations(ctx, q, id); err != nil {
		return nil, err
	}
	if out.PullRequests, err = store.ItemPullRequests(ctx, q, id); err != nil {
		return nil, err
	}
	if it.Kind == store.KindBucket {
		counts, err := store.BucketProgress(ctx, q, items)
		if err != nil {
			return nil, err
		}
		p := counts[id]
		out.Progress = &p
	}
	if out.Relations == nil {
		out.Relations = []store.Relation{}
	}
	if out.Labels == nil {
		out.Labels = []string{}
	}
	return out, nil
}

func (s *Service) GetItem(ctx context.Context, a Actor, id int64) (*Item, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	it, err := s.loadItem(ctx, s.DB.R, id)
	return it, mapErr(err)
}

func (s *Service) GetItemByIdentifier(ctx context.Context, a Actor, identifier string) (*Item, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	it, err := store.ItemByIdentifier(ctx, s.DB.R, identifier)
	if err != nil {
		return nil, mapErr(err)
	}
	return s.GetItem(ctx, a, it.ID)
}

func (s *Service) UpdateItem(ctx context.Context, a Actor, id int64, p ItemPatch) (*Item, error) {
	var out *Item
	err := s.write(ctx, a, func(t *wtx) error {
		it, err := store.ItemByID(ctx, t.Tx, id)
		if err != nil {
			return err
		}
		if err := s.requireItemEdit(ctx, t.Tx, a, it); err != nil {
			if !isBucketRemoval(p) {
				return err
			}
			ok, cerr := s.canRemoveFromBucket(ctx, t.Tx, a, it)
			if cerr != nil {
				return cerr
			}
			if !ok {
				return err
			}
		}
		if p.Version != 0 && p.Version != it.Version {
			return &Error{Code: CodeConflict, Message: store.ErrConflict.Error()}
		}

		before := it
		if p.Title != nil {
			title, err := validateTitle(*p.Title)
			if err != nil {
				return err
			}
			it.Title = title
		}
		if p.Description != nil {
			it.Description, err = p.Media.prepare(ctx, t, it, *p.Description)
			if err != nil {
				return err
			}
			if err := p.Media.sync(ctx, t, it.ID, 0, it.Description); err != nil {
				return err
			}
		}
		if p.AssigneeID != nil {
			if *p.AssigneeID != 0 && *p.AssigneeID != it.AssigneeID {
				if _, err := activeUser(ctx, t.Tx, *p.AssigneeID); err != nil {
					return err
				}
			}
			it.AssigneeID = *p.AssigneeID
		}
		if p.Priority != nil {
			if err := validatePriority(*p.Priority); err != nil {
				return err
			}
			it.Priority = *p.Priority
		}
		if p.Icon != nil {
			if it.Kind != store.KindBucket {
				return invalidField("icon", "a ticket has no icon")
			}
			if err := validIcon(ctx, t.Tx, *p.Icon); err != nil {
				return err
			}
			it.Icon = *p.Icon
		}
		if p.Color != nil {
			if it.Kind != store.KindBucket {
				return invalidField("color", "a ticket has no colour")
			}
			c, err := validColour(ctx, t.Tx, *p.Color)
			if err != nil {
				return err
			}
			it.Color = c
		}
		if p.PlannedEnd != nil {
			if err := validatePlannedEnd(*p.PlannedEnd); err != nil {
				return err
			}
			it.PlannedEnd = *p.PlannedEnd
		}
		if p.BucketID != nil {
			if it.Kind != store.KindTicket {
				return invalidField("bucketId", "a bucket cannot go inside another bucket")
			}
			if *p.BucketID != 0 {
				if err := s.checkBucketTarget(ctx, t.Tx, *p.BucketID); err != nil {
					return err
				}
			}
			it.BucketID = *p.BucketID
		}
		it.UpdatedAt = t.now
		if err := store.UpdateItem(ctx, t.Tx, &it); err != nil {
			return err
		}
		if err := s.logDiff(ctx, t, before, it); err != nil {
			return err
		}
		out, err = s.loadItem(ctx, t.Tx, id)
		return err
	})
	return out, err
}

func isBucketRemoval(p ItemPatch) bool {
	return p.BucketID != nil && *p.BucketID == 0 &&
		p.Title == nil && p.Description == nil && p.AssigneeID == nil &&
		p.Priority == nil && p.Icon == nil && p.Color == nil && p.PlannedEnd == nil
}

func (s *Service) checkBucketTarget(ctx context.Context, q store.Q, bucketID int64) error {
	b, err := store.ItemByID(ctx, q, bucketID)
	if err != nil {
		return err
	}
	if b.Kind != store.KindBucket {
		return invalidField("bucketId", "%s is not a bucket", b.Identifier)
	}
	return nil
}

func (s *Service) logDiff(ctx context.Context, t *wtx, before, after store.Item) error {
	type change struct{ field, old, new string }
	var changes []change
	add := func(field, old, new string) {
		if old != new {
			changes = append(changes, change{field, old, new})
		}
	}
	add("title", before.Title, after.Title)
	if before.Description != after.Description {
		changes = append(changes, change{"description", "", ""})
	}
	add("assignee", strconv.FormatInt(before.AssigneeID, 10), strconv.FormatInt(after.AssigneeID, 10))
	add("priority", "P"+strconv.FormatInt(before.Priority, 10), "P"+strconv.FormatInt(after.Priority, 10))
	add("icon", before.Icon, after.Icon)
	add("color", before.Color, after.Color)
	add("bucket", strconv.FormatInt(before.BucketID, 10), strconv.FormatInt(after.BucketID, 10))
	add("plannedEnd", before.PlannedEnd, after.PlannedEnd)
	add("team", strconv.FormatInt(before.TeamID, 10), strconv.FormatInt(after.TeamID, 10))
	for _, c := range changes {
		if err := t.logField(ctx, after, c.field, c.old, c.new); err != nil {
			return err
		}
	}
	return nil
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

func (s *Service) editItem(ctx context.Context, a Actor, itemID int64, edit func(*wtx, store.Item) error) (*Item, error) {
	var out *Item
	err := s.write(ctx, a, func(t *wtx) error {
		it, err := store.ItemByID(ctx, t.Tx, itemID)
		if err != nil {
			return err
		}
		if err := s.requireItemEdit(ctx, t.Tx, a, it); err != nil {
			return err
		}
		if err := edit(t, it); err != nil {
			return err
		}
		out, err = s.loadItem(ctx, t.Tx, itemID)
		return err
	})
	return out, err
}
