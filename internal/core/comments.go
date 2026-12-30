package core

import (
	"context"
	"strings"

	"github.com/33313/campfire/internal/store"
)

const maxComment = 20000

func (s *Service) AddComment(ctx context.Context, a Actor, itemID int64, body string) (*store.Comment, error) {
	return s.AddCommentMedia(ctx, a, itemID, body, nil)
}

func (s *Service) AddCommentMedia(ctx context.Context, a Actor, itemID int64, body string, media *MediaEdit) (*store.Comment, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, invalidField("body", "a comment needs some text")
	}
	if len(body) > maxComment {
		return nil, invalidField("body", "that comment is too long")
	}
	var out *store.Comment
	err := s.write(ctx, a, func(t *wtx) error {
		it, err := store.ItemByID(ctx, t.Tx, itemID)
		if err != nil {
			return err
		}
		text, err := media.prepare(ctx, t, it, body)
		if err != nil {
			return err
		}
		if len(text) > maxComment {
			return invalidField("body", "that comment is too long")
		}
		id, err := store.CreateComment(ctx, t.Tx, store.Comment{
			ItemID: itemID, AuthorID: a.UserID, Body: text,
			CreatedAt: t.now, UpdatedAt: t.now})
		if err != nil {
			return err
		}
		if err := media.sync(ctx, t, itemID, id, text); err != nil {
			return err
		}
		c, err := store.CommentByID(ctx, t.Tx, id)
		if err != nil {
			return err
		}
		out = &c
		return t.log(ctx, store.Event{Kind: store.EvCommentCreated, Entity: "comment",
			EntityID: id, ItemID: itemID, TeamID: it.TeamID})
	})
	return out, err
}

func (s *Service) UpdateComment(ctx context.Context, a Actor, commentID int64, body string) (*store.Comment, error) {
	return s.UpdateCommentMedia(ctx, a, commentID, body, nil)
}

func (s *Service) UpdateCommentMedia(ctx context.Context, a Actor, commentID int64, body string, media *MediaEdit) (*store.Comment, error) {
	if err := requireUser(a); err != nil {
		return nil, err
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, invalidField("body", "a comment needs some text")
	}
	var out *store.Comment
	err := s.write(ctx, a, func(t *wtx) error {
		c, err := store.CommentByID(ctx, t.Tx, commentID)
		if err != nil {
			return err
		}
		if c.AuthorID != a.UserID {
			return errForbidden
		}
		it, err := store.ItemByID(ctx, t.Tx, c.ItemID)
		if err != nil {
			return err
		}
		text, err := media.prepare(ctx, t, it, body)
		if err != nil {
			return err
		}
		if len(text) > maxComment {
			return invalidField("body", "that comment is too long")
		}
		if err := store.UpdateComment(ctx, t.Tx, commentID, text, t.now); err != nil {
			return err
		}
		if err := media.sync(ctx, t, c.ItemID, commentID, text); err != nil {
			return err
		}
		updated, err := store.CommentByID(ctx, t.Tx, commentID)
		if err != nil {
			return err
		}
		out = &updated
		return t.log(ctx, store.Event{Kind: store.EvCommentUpdated, Entity: "comment",
			EntityID: commentID, ItemID: c.ItemID, TeamID: it.TeamID})
	})
	return out, err
}

func (s *Service) DeleteComment(ctx context.Context, a Actor, commentID int64) error {
	return s.DeleteCommentMedia(ctx, a, commentID, nil)
}

func (s *Service) DeleteCommentMedia(ctx context.Context, a Actor, commentID int64, media *MediaEdit) error {
	if err := requireUser(a); err != nil {
		return err
	}
	return s.write(ctx, a, func(t *wtx) error {
		c, err := store.CommentByID(ctx, t.Tx, commentID)
		if err != nil {
			return err
		}
		if c.AuthorID != a.UserID && !a.IsAdmin {
			return errForbidden
		}
		it, err := store.ItemByID(ctx, t.Tx, c.ItemID)
		if err != nil {
			return err
		}
		if err := media.sync(ctx, t, c.ItemID, commentID, ""); err != nil {
			return err
		}
		if err := store.DeleteComment(ctx, t.Tx, commentID); err != nil {
			return err
		}
		return t.log(ctx, store.Event{Kind: store.EvCommentDeleted, Entity: "comment",
			EntityID: commentID, ItemID: c.ItemID, TeamID: it.TeamID})
	})
}

type CommentQuery struct {
	ItemID int64
	After  int64
	Before int64
	Newest bool
	Limit  int
}

func (s *Service) ListComments(ctx context.Context, a Actor, in CommentQuery) (out []store.Comment, more int, err error) {
	if err := requireUser(a); err != nil {
		return nil, 0, err
	}
	backwards := in.Newest || in.Before != 0
	if backwards && in.After != 0 {
		return nil, 0, invalidField("after", "give after on its own, without newest or before")
	}
	limit := clampLimit(in.Limit)
	if backwards {
		out, err = store.NewestComments(ctx, s.DB.R, in.ItemID, in.Before, limit)
	} else {
		out, err = store.ListComments(ctx, s.DB.R, in.ItemID, in.After, limit)
	}
	if err != nil || len(out) < limit {
		out, err = list(out, mapErr(err))
		return out, 0, err
	}
	if !backwards {
		more, err = store.CountComments(ctx, s.DB.R, in.ItemID, out[len(out)-1].ID+1)
		return out, more, mapErr(err)
	}
	all, err := store.CountComments(ctx, s.DB.R, in.ItemID, 0)
	if err != nil {
		return nil, 0, mapErr(err)
	}
	from, err := store.CountComments(ctx, s.DB.R, in.ItemID, out[0].ID)
	return out, all - from, mapErr(err)
}
