package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const MediaChunkSize = 256 << 10

type Image struct {
	ContentType string
	Data        []byte
}

func CreateImage(ctx context.Context, q Q, uploaderID int64, img Image, now int64) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `
		INSERT INTO media (uploader_id, filename, content_type, size, digest, status, legacy, created_at)
		VALUES (?, '', ?, ?, ?, 'ready', 1, ?) RETURNING id`,
		uploaderID, img.ContentType, len(img.Data), fmt.Sprintf("%x", sha256.Sum256(img.Data)), now).Scan(&id)
	if err != nil {
		return 0, err
	}
	if _, err := q.ExecContext(ctx, `UPDATE media SET filename = ? WHERE id = ?`, imageName(id, img.ContentType), id); err != nil {
		return 0, err
	}
	for off := 0; off < len(img.Data); off += MediaChunkSize {
		if err := PutChunk(ctx, q, id, off/MediaChunkSize, img.Data[off:min(off+MediaChunkSize, len(img.Data))]); err != nil {
			return 0, err
		}
	}
	return id, nil
}

type MediaStream struct {
	ContentType string
	Reader      *io.SectionReader
}

func ImageByID(ctx context.Context, q Q, id int64) (MediaStream, error) {
	var img MediaStream
	var size int64
	err := q.QueryRowContext(ctx, `SELECT content_type, size FROM media WHERE id = ? AND legacy = 1 AND status = 'ready'`, id).
		Scan(&img.ContentType, &size)
	if errors.Is(err, sql.ErrNoRows) {
		return MediaStream{}, ErrNotFound
	}
	if err == nil {
		img.Reader = MediaReader(ctx, q, id, size)
	}
	return img, err
}

func imageName(id int64, kind string) string {
	return fmt.Sprintf("image-%d.%s", id, strings.TrimPrefix(kind, "image/"))
}

func PutChunk(ctx context.Context, q Q, id int64, part int, data []byte) error {
	_, err := q.ExecContext(ctx, `INSERT INTO media_chunks (media_id, part, data) VALUES (?, ?, ?)`, id, part, data)
	return err
}

type mediaSource struct {
	ctx  context.Context
	q    Q
	id   int64
	mu   sync.Mutex
	part int64
	data []byte
}

func MediaReader(ctx context.Context, q Q, id, size int64) *io.SectionReader {
	return io.NewSectionReader(&mediaSource{ctx: ctx, q: q, id: id, part: -1}, 0, size)
}

func (s *mediaSource) ReadAt(buf []byte, off int64) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for n < len(buf) {
		start := off % MediaChunkSize
		want := min(int64(len(buf)-n), MediaChunkSize-start)
		part := off / MediaChunkSize
		if part != s.part {
			var data []byte
			err := s.q.QueryRowContext(s.ctx, `SELECT data FROM media_chunks WHERE media_id = ? AND part = ?`,
				s.id, part).Scan(&data)
			if err != nil {
				return n, err
			}
			s.data, s.part = data, part
		}
		if int64(len(s.data)) < start+want {
			return n, io.ErrUnexpectedEOF
		}
		n += copy(buf[n:], s.data[start:start+want])
		off += want
	}
	return n, nil
}

func migrateImages(tx *sql.Tx) error {
	var last int64
	for {
		var id, size, uploader, created int64
		var kind string
		err := tx.QueryRow(`SELECT id, length(data), uploader_id, created_at, content_type FROM images
			WHERE id > ? ORDER BY id LIMIT 1`, last).Scan(&id, &size, &uploader, &created, &kind)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO media (id, uploader_id, filename, content_type, size, status, legacy, created_at)
			VALUES (?, ?, ?, ?, ?, 'pending', 1, ?)`, id, uploader, imageName(id, kind), kind, size, created)
		if err != nil {
			return err
		}
		h := sha256.New()
		for off := int64(0); off < size; off += MediaChunkSize {
			var data []byte
			if err := tx.QueryRow(`SELECT substr(data, ?, ?) FROM images WHERE id = ?`, off+1, MediaChunkSize, id).Scan(&data); err != nil {
				return err
			}
			h.Write(data)
			if err := PutChunk(context.Background(), tx, id, int(off/MediaChunkSize), data); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`UPDATE media SET status = 'ready', digest = ? WHERE id = ?`, fmt.Sprintf("%x", h.Sum(nil)), id); err != nil {
			return err
		}
		last = id
	}
	if last != 0 {
		if err := linkLegacyImages(tx); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`DROP TABLE images`)
	return err
}

func linkLegacyImages(tx *sql.Tx) error {
	refs := regexp.MustCompile(`/api/images/([0-9]+)\b`)
	rows, err := tx.Query(`SELECT id, description FROM items WHERE instr(description, '/api/images/')
		UNION ALL SELECT item_id, body FROM comments WHERE instr(body, '/api/images/')`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item int64
		var body string
		if err := rows.Scan(&item, &body); err != nil {
			return err
		}
		for _, match := range refs.FindAllStringSubmatch(body, -1) {
			id, err := strconv.ParseInt(match[1], 10, 64)
			if err != nil {
				continue
			}
			if _, err := tx.Exec(`INSERT OR IGNORE INTO legacy_media_items SELECT ?, id FROM media WHERE id = ? AND legacy = 1`, item, id); err != nil {
				return err
			}
		}
	}
	return rows.Err()
}
