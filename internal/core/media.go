package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/33313/campfire/internal/store"
)

type Upload struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	ID   int64  `json:"id"`
	URL  string `json:"url"`
}

type MediaEdit struct {
	Uploads []Upload       `json:"uploads"`
	Unused  []store.Medium `json:"unused,omitempty"`
}

var badFilename = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
var placeholder = regexp.MustCompile(`^/pending/[a-zA-Z0-9-]+$`)

func reserve(ctx context.Context, t *wtx, it store.Item, u *Upload, request string) error {
	name := path.Base(u.Name)
	ext := strings.ToLower(path.Ext(name))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".mp4", ".webm":
	default:
		return invalidField("name", "choose a PNG, JPEG, GIF, WebP, MP4 or WebM file")
	}
	stem := strings.Trim(badFilename.ReplaceAllString(name[:len(name)-len(ext)], "-"), ".-")
	if stem == "" {
		stem = "file"
	}
	stem = stem[:min(len(stem), 120)]
	for n := 1; ; n++ {
		filename := stem + ext
		if n > 1 {
			filename = fmt.Sprintf("%s-%d%s", stem, n, ext)
		}
		id, err := store.ReserveMedia(ctx, t.Tx, it, t.actor.UserID, filename, request, t.now)
		if errors.Is(err, store.ErrConflict) {
			continue
		}
		if err != nil {
			return err
		}
		u.ID = id
		u.URL = "/" + it.Identifier + "/media/" + filename
		return nil
	}
}

func (e *MediaEdit) prepare(ctx context.Context, t *wtx, it store.Item, body string) (string, error) {
	if e == nil {
		return body, nil
	}
	if len(e.Uploads) > 100 {
		return "", invalidField("media", "upload at most 100 files at a time")
	}
	for i := range e.Uploads {
		u := &e.Uploads[i]
		if !placeholder.MatchString(u.Key) || !strings.Contains(body, u.Key+")") {
			return "", invalidField("media", "missing upload reference")
		}
		if err := reserve(ctx, t, it, u, ""); err != nil {
			return "", err
		}
		body = strings.ReplaceAll(body, u.Key+")", u.URL+")")
	}
	return body, nil
}

func (e *MediaEdit) sync(ctx context.Context, t *wtx, item, comment int64, body string) error {
	removed, err := store.SyncMedia(ctx, t.Tx, item, comment, body)
	if err != nil || e == nil {
		return err
	}
	e.Unused = nil
	for _, id := range removed {
		m, err := store.MediaByID(ctx, t.Tx, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if len(m.References) == 0 && (t.actor.IsAdmin || t.actor.UserID == m.UploaderID) {
			e.Unused = append(e.Unused, m)
		}
	}
	return nil
}

func (s *Service) ReserveMedia(ctx context.Context, a Actor, item int64, name string) (Upload, error) {
	return s.ReserveUpload(ctx, a, item, Upload{Name: name})
}

func (s *Service) ReserveUpload(ctx context.Context, a Actor, item int64, u Upload) (Upload, error) {
	if err := requireUser(a); err != nil {
		return Upload{}, err
	}
	err := s.write(ctx, a, func(t *wtx) error {
		it, err := store.ItemByID(ctx, t.Tx, item)
		if err != nil {
			return err
		}
		if err := s.requireItemEdit(ctx, t.Tx, a, it); err != nil {
			return err
		}
		if u.Key != "" {
			if len(u.Key) > 100 {
				return invalidField("key", "upload key too long")
			}
			id, filename, status, err := store.MediaByKey(ctx, t.Tx, item, a.UserID, u.Key)
			if err == nil {
				if status == "deleted" {
					return store.ErrNotFound
				}
				u.ID = id
				u.URL = "/" + it.Identifier + "/media/" + filename
				return nil
			}
			if !errors.Is(err, store.ErrNotFound) {
				return err
			}
		}
		return reserve(ctx, t, it, &u, u.Key)
	})
	return u, err
}

type Gallery struct {
	Files     []store.Medium `json:"files"`
	CanUpload bool           `json:"canUpload"`
	Count     int            `json:"count"`
}

func (s *Service) Gallery(ctx context.Context, a Actor, item, after int64, countOnly bool) (Gallery, error) {
	out := Gallery{Files: []store.Medium{}}
	if err := requireUser(a); err != nil {
		return out, err
	}
	tx, err := s.DB.R.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if item != 0 {
		it, err := store.ItemByID(ctx, tx, item)
		if err != nil {
			return out, mapErr(err)
		}
		out.CanUpload, err = s.isTeamMember(ctx, tx, a, it.TeamID)
		if err != nil {
			return out, err
		}
	}
	filter := store.MediaFilter{ItemID: item, UploaderID: a.UserID, AllUploaders: a.IsAdmin}
	if out.Count, err = store.CountMedia(ctx, tx, filter); err != nil || countOnly {
		return out, err
	}
	ids, err := store.MediaIDs(ctx, tx, filter, after)
	if err != nil {
		return out, err
	}
	for _, id := range ids {
		m, err := store.MediaByID(ctx, tx, id)
		if err != nil {
			return out, err
		}
		if m.ItemID == 0 && item != 0 {
			ident, _, err := store.IdentifiersOf(ctx, tx, item)
			if err != nil {
				return out, err
			}
			m.URL = "/" + ident + "/media/" + m.Name
		}
		out.Files = append(out.Files, m)
	}
	return out, nil
}

func (s *Service) ReadMedia(ctx context.Context, a Actor, ident, name string) (store.MediaStream, error) {
	if err := requireUser(a); err != nil {
		return store.MediaStream{}, err
	}
	id, err := store.MediaID(ctx, s.DB.R, ident, name)
	if err != nil {
		return store.MediaStream{}, mapErr(err)
	}
	out, err := store.OpenMedia(ctx, s.DB.R, id)
	return out, mapErr(err)
}

func (s *Service) DeleteMedia(ctx context.Context, a Actor, ids []int64, force bool) error {
	if err := requireUser(a); err != nil {
		return err
	}
	if len(ids) == 0 || (force && len(ids) != 1) {
		return invalidField("ids", "confirm referenced files individually")
	}
	return s.write(ctx, a, func(t *wtx) error {
		for _, id := range ids {
			m, err := store.MediaByID(ctx, t.Tx, id)
			if err != nil {
				return err
			}
			if a.UserID != m.UploaderID && !a.IsAdmin {
				return errForbidden
			}
			if len(m.References) > 0 && !force {
				return errf(CodeConflict, "%s is still referenced; review its links before deleting", m.Name)
			}
			if err := store.DeleteMedia(ctx, t.Tx, id); err != nil {
				return err
			}
			if err := logMedia(ctx, t, m, false); err != nil {
				return err
			}
		}
		return nil
	})
}

func logMedia(ctx context.Context, t *wtx, m store.Medium, added bool) error {
	e := store.Event{Entity: "item", ItemID: m.ItemID, EntityID: m.ItemID, Field: "media"}
	if added {
		e.Kind, e.NewValue = store.EvMediaAdded, m.Name
	} else {
		e.Kind, e.OldValue = store.EvMediaDeleted, m.Name
	}
	if m.ItemID != 0 {
		it, err := store.ItemByID(ctx, t.Tx, m.ItemID)
		if err != nil {
			return err
		}
		e.TeamID = it.TeamID
		return t.log(ctx, e)
	}
	items, err := store.LegacyMediaItems(ctx, t.Tx, m.ID)
	if err != nil {
		return err
	}
	for _, it := range items {
		e.ItemID, e.EntityID, e.TeamID = it.ItemID, it.ItemID, it.TeamID
		if err := t.log(ctx, e); err != nil {
			return err
		}
	}
	if e.ItemID == 0 {
		e.Entity = "instance"
		return t.log(ctx, e)
	}
	return nil
}

func readPart(body io.Reader, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		read, err := body.Read(buf[n:])
		n += read
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

func (s *Service) UploadMedia(ctx context.Context, a Actor, id int64, body io.Reader, imageLimit, videoLimit int64) error {
	return s.uploadMedia(ctx, a, id, body, imageLimit, videoLimit, false)
}

func (s *Service) ReplaceMedia(ctx context.Context, a Actor, id int64, body io.Reader, imageLimit, videoLimit int64) error {
	return s.uploadMedia(ctx, a, id, body, imageLimit, videoLimit, true)
}

func (s *Service) uploadMedia(ctx context.Context, a Actor, id int64, body io.Reader, imageLimit, videoLimit int64, replace bool) error {
	if err := requireUser(a); err != nil {
		return err
	}
	m, err := store.MediaByID(ctx, s.DB.R, id)
	if err != nil {
		return mapErr(err)
	}
	if a.UserID != m.UploaderID || m.ItemID == 0 && m.URL == "" {
		return errForbidden
	}
	if m.Status == "ready" {
		return nil
	}
	buf := make([]byte, store.MediaChunkSize)
	n, err := readPart(body, buf[:512])
	if n == 0 || err != nil && err != io.EOF {
		return invalidField("file", "the upload was incomplete; try again")
	}
	kind := http.DetectContentType(buf[:n])
	extensions := map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".png": "image/png",
		".webp": "image/webp", ".mp4": "video/mp4", ".webm": "video/webm"}
	expected := extensions[path.Ext(m.Name)]
	if m.ContentType != "" {
		expected = m.ContentType
	}
	if expected != kind {
		if !replace {
			return invalidField("file", "the file contents do not match its format")
		}
		if m.ContentType != "" {
			return invalidField("file", "select the original file to recover missing media")
		}
		switch {
		case strings.HasPrefix(expected, "video/") && (kind == "video/mp4" || kind == "video/webm"):
		case strings.HasPrefix(expected, "image/") && (kind == "image/jpeg" || kind == "image/png" || kind == "image/gif" || kind == "image/webp"):
		default:
			return invalidField("file", "choose a supported replacement of the same kind: image or video")
		}
	}
	limit := imageLimit
	if strings.HasPrefix(kind, "video/") {
		limit = videoLimit
	}
	if limit == 0 {
		return invalidField("file", "uploads of this type are disabled")
	}
	var attempt int64
	err = s.DB.Write(ctx, func(tx *sql.Tx) (err error) {
		now := s.Clock()
		if err := store.ExpireUploads(ctx, tx, now-(24*time.Hour).Microseconds()); err != nil {
			return err
		}
		attempt, err = store.StartUpload(ctx, tx, id, now)
		return err
	})
	if err != nil {
		return mapErr(err)
	}
	complete := false
	defer func() {
		if !complete {
			store.AbandonUpload(context.Background(), s.DB.W, id, attempt)
		}
	}()
	h := sha256.New()
	var total int64
	for part := 0; ; part++ {
		read, readErr := readPart(body, buf[n:])
		n += read
		if readErr != nil && readErr != io.EOF {
			return invalidField("file", "the upload was interrupted; try again")
		}
		total += int64(n)
		if total > limit {
			return fileTooLarge("file", "a file of this type", limit)
		}
		if n == 0 {
			break
		}
		h.Write(buf[:n])
		err = s.DB.Write(ctx, func(tx *sql.Tx) error {
			if err := store.TouchUpload(ctx, tx, id, attempt, s.Clock()); err != nil {
				return err
			}
			return store.PutChunk(ctx, tx, id, part, buf[:n])
		})
		if err != nil {
			return mapErr(err)
		}
		if readErr != nil {
			break
		}
		n = 0
	}
	digest := fmt.Sprintf("%x", h.Sum(nil))
	err = s.write(ctx, a, func(t *wtx) error {
		expected, err := store.MediaDigest(ctx, t.Tx, id)
		if err != nil {
			return err
		}
		if expected != "" && expected != digest {
			return invalidField("file", "select the original file to recover missing media")
		}
		m.Size, m.ContentType = total, kind
		if err := store.FinishUpload(ctx, t.Tx, m, attempt, digest); err != nil {
			return err
		}
		return logMedia(ctx, t, m, true)
	})
	complete = err == nil
	return err
}
