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
		err := t.QueryRowContext(ctx, `INSERT INTO media (item_id,uploader_id,filename,content_type,size,status,created_at,touched,owner,request_key)
			SELECT ?,?,?,'',0,'pending',?,?,?,nullif(?,'') WHERE NOT EXISTS (SELECT 1 FROM legacy_media_items l JOIN media m ON m.id=l.media_id
			WHERE l.item_id=? AND m.filename=?) ON CONFLICT DO NOTHING RETURNING id`,
			it.ID, t.actor.UserID, filename, t.now, t.now, it.Identifier, request, it.ID, filename).Scan(&u.ID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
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
			var filename, status string
			err := t.QueryRowContext(ctx, `SELECT id,filename,status FROM media WHERE item_id=? AND uploader_id=? AND request_key=?`,
				item, a.UserID, u.Key).Scan(&u.ID, &filename, &status)
			if err == nil {
				if status == "deleted" {
					return store.ErrNotFound
				}
				u.URL = "/" + it.Identifier + "/media/" + filename
				return nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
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
	filter := `status!='deleted' AND (item_id=? OR id IN (SELECT media_id FROM legacy_media_items WHERE item_id=?))`
	args := []any{item, item}
	if item == 0 {
		filter = `status!='deleted' AND item_id IS NULL AND (uploader_id=? OR ?) AND NOT EXISTS
			(SELECT 1 FROM legacy_media_items l WHERE l.media_id=media.id)`
		args = []any{a.UserID, a.IsAdmin}
	} else {
		it, err := store.ItemByID(ctx, tx, item)
		if err != nil {
			return out, mapErr(err)
		}
		out.CanUpload, err = s.isTeamMember(ctx, tx, a, it.TeamID)
		if err != nil {
			return out, err
		}
	}
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM media WHERE `+filter, args...).Scan(&out.Count); err != nil || countOnly {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM media WHERE `+filter+` AND id>? ORDER BY id LIMIT 50`, append(args, after)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return out, err
		}
		m, err := store.MediaByID(ctx, tx, id)
		if err != nil {
			return out, err
		}
		if m.ItemID == 0 && item != 0 {
			ident, err := store.IdentifierOf(ctx, tx, item)
			if err != nil {
				return out, err
			}
			m.URL = "/" + ident + "/media/" + m.Name
		}
		out.Files = append(out.Files, m)
	}
	return out, rows.Err()
}

func (s *Service) ReadMedia(ctx context.Context, a Actor, ident, name string) (store.MediaStream, error) {
	var out store.MediaStream
	if err := requireUser(a); err != nil {
		return out, err
	}
	id, err := store.MediaID(ctx, s.DB.R, ident, name)
	if err != nil {
		return out, mapErr(err)
	}
	var length int64
	err = s.DB.R.QueryRowContext(ctx, `SELECT content_type,size FROM media WHERE id=? AND status='ready'`, id).Scan(&out.ContentType, &length)
	if errors.Is(err, sql.ErrNoRows) {
		return out, errNotFound
	}
	out.Reader = store.MediaReader(ctx, s.DB.R, id, length)
	return out, err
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
			if _, err := t.ExecContext(ctx, `UPDATE media SET status='deleted',digest=NULL WHERE id=?`, id); err != nil {
				return err
			}
			if _, err := t.ExecContext(ctx, `DELETE FROM media_chunks WHERE media_id=?`, id); err != nil {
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
		e.Kind, e.NewValue = "item.media_added", m.Name
	} else {
		e.Kind, e.OldValue = "item.media_deleted", m.Name
	}
	if m.ItemID != 0 {
		it, err := store.ItemByID(ctx, t.Tx, m.ItemID)
		if err != nil {
			return err
		}
		e.TeamID = it.TeamID
		return t.log(ctx, e)
	}
	rows, err := t.QueryContext(ctx, `SELECT i.id,i.team_id FROM legacy_media_items l JOIN items i ON l.item_id=i.id WHERE l.media_id=?`, m.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := rows.Scan(&e.ItemID, &e.TeamID); err != nil {
			return err
		}
		e.EntityID = e.ItemID
		if err := t.log(ctx, e); err != nil {
			return err
		}
	}
	if e.ItemID == 0 {
		e.Entity = "instance"
		return t.log(ctx, e)
	}
	return rows.Err()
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
	err = s.DB.Write(ctx, func(tx *sql.Tx) error {
		now := s.Clock()
		if err := expireTransfers(ctx, tx, now); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `UPDATE media SET attempt=attempt+1,touched=?,status='pending'
			WHERE id=? AND status IN ('pending','missing') RETURNING attempt`, now, id).Scan(&attempt)
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrConflict
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM media_chunks WHERE media_id=?`, id)
		return err
	})
	if err != nil {
		return mapErr(err)
	}
	complete := false
	defer func() {
		if !complete {
			s.DB.W.Exec(`DELETE FROM media_chunks WHERE media_id=? AND EXISTS
				(SELECT 1 FROM media WHERE id=? AND attempt=? AND status='pending')`, id, id, attempt)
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
			return invalidField("file", "a file of this type is at most %s", size(limit))
		}
		if n == 0 {
			break
		}
		h.Write(buf[:n])
		err = s.DB.Write(ctx, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, `UPDATE media SET touched=? WHERE id=? AND attempt=? AND status='pending'`, s.Clock(), id, attempt)
			if err != nil {
				return err
			}
			if affected, _ := res.RowsAffected(); affected != 1 {
				return store.ErrConflict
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
		var expected sql.NullString
		if err := t.QueryRowContext(ctx, `SELECT digest FROM media WHERE id=?`, id).Scan(&expected); err != nil {
			return err
		}
		if expected.Valid && expected.String != digest {
			return invalidField("file", "select the original file to recover missing media")
		}
		res, err := t.ExecContext(ctx, `UPDATE media SET status='ready',size=?,content_type=?,digest=?
			WHERE id=? AND status='pending' AND attempt=? AND coalesce(item_id,0)=?`, total, kind, digest, id, attempt, m.ItemID)
		if err != nil {
			return err
		}
		if affected, _ := res.RowsAffected(); affected != 1 {
			return store.ErrConflict
		}
		return logMedia(ctx, t, m, true)
	})
	complete = err == nil
	return err
}

func expireTransfers(ctx context.Context, tx *sql.Tx, now int64) error {
	before := now - (24 * time.Hour).Microseconds()
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_chunks WHERE media_id IN
		(SELECT id FROM media WHERE status='pending' AND touched<?)`, before); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE media SET status='missing' WHERE status='pending' AND touched<?`, before)
	return err
}
