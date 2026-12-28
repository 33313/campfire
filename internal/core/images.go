package core

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/33313/campfire/internal/store"
)

var imageTypes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
}

func (s *Service) UploadImage(ctx context.Context, a Actor, body io.Reader, max int64) (int64, error) {
	if err := requireUser(a); err != nil {
		return 0, err
	}
	if max == 0 {
		return 0, invalidField("image", "picture uploads are off on this instance")
	}
	stream := bufio.NewReader(body)
	data, err := stream.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, invalidField("image", "the upload was incomplete; try again")
	}
	kind := http.DetectContentType(data)
	if !imageTypes[kind] {
		return 0, invalidField("image", "a picture is a PNG, JPEG, GIF or WebP")
	}
	var id int64
	err = s.DB.Write(ctx, func(tx *sql.Tx) (err error) {
		id, err = store.ReserveImage(ctx, tx, a.UserID, kind, s.Clock())
		return err
	})
	if err != nil {
		return 0, mapErr(err)
	}
	if err := s.UploadMedia(ctx, a, id, stream, max, 0); err != nil {
		s.DB.W.Exec(`DELETE FROM media WHERE id=? AND legacy=1 AND status='pending'`, id)
		return 0, err
	}
	return id, nil
}

func (s *Service) Image(ctx context.Context, a Actor, id int64) (store.MediaStream, error) {
	if err := requireUser(a); err != nil {
		return store.MediaStream{}, err
	}
	img, err := store.ImageByID(ctx, s.DB.R, id)
	return img, mapErr(err)
}

func size(n int64) string {
	if n%(1<<20) == 0 {
		return strconv.FormatInt(n>>20, 10) + "MB"
	}
	return strconv.FormatInt(n>>10, 10) + "KB"
}
