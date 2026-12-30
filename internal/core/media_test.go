package core

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/33313/campfire/internal/store"
)

func TestMediaReferencesWithDigitLeadingTeam(t *testing.T) {
	f := newFixture(t)
	editor := f.user("marta")
	team := f.team("Design", "3D", editor)
	edit := &MediaEdit{Uploads: []Upload{{Key: "/pending/1", Name: "demo.png"}}}
	item, err := f.CreateItem(f.ctx, editor, NewItem{TeamID: team.ID, Kind: "ticket", Title: "Demo", Description: "![demo](/pending/1)", Media: edit})
	if err != nil {
		t.Fatal(err)
	}
	gallery, err := f.Gallery(f.ctx, editor, item.ID, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(gallery.Files) != 1 || len(gallery.Files[0].References) != 1 || gallery.Files[0].References[0].Identifier != "3D-1" {
		t.Fatalf("references for %s: %+v", item.Description, gallery.Files)
	}
	requireCode(t, f.DeleteMedia(f.ctx, editor, []int64{edit.Uploads[0].ID}, false), CodeConflict)
}

func TestMediaReferencesAndPermissions(t *testing.T) {
	f := newFixture(t)
	editor := f.user("marta")
	guest := f.user("ben")
	team := f.team("Solar", "SOL", editor)
	edit := &MediaEdit{Uploads: []Upload{{Key: "/pending/1", Name: "demo.png"}}}
	item, err := f.CreateItem(f.ctx, editor, NewItem{TeamID: team.ID, Kind: "ticket", Title: "Test", Description: "![demo](/pending/1)", Media: edit})
	if err != nil {
		t.Fatal(err)
	}
	file := edit.Uploads[0]
	if item.Description != "![demo](/SOL-1/media/demo.png)" || file.ID == 0 {
		t.Fatal(item.Description, file)
	}
	_, err = f.ReserveMedia(f.ctx, guest, item.ID, "file.png")
	requireCode(t, err, CodeForbidden)
	_, err = f.ReadMedia(f.ctx, guest, item.Identifier, "demo.png")
	requireCode(t, err, CodeNotFound)
	data := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{7}, store.MediaChunkSize+3)...)
	send := func(actor Actor, id int64, limit int64) error {
		return f.UploadMedia(f.ctx, actor, id, bytes.NewReader(data), limit, 0)
	}
	requireCode(t, send(guest, file.ID, 1<<20), CodeForbidden)
	interrupted := io.MultiReader(bytes.NewReader(data), iotest.ErrReader(io.ErrUnexpectedEOF))
	requireCode(t, f.UploadMedia(f.ctx, editor, file.ID, interrupted, 1<<20, 0), CodeInvalid)
	requireCode(t, send(editor, file.ID, store.MediaChunkSize), CodeTooLarge)
	var count int
	if err := f.DB.R.QueryRow(`SELECT count(*) FROM media_chunks`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed transfer left %d parts: %v", count, err)
	}
	for range 2 {
		if err := send(editor, file.ID, 1<<20); err != nil {
			t.Fatal(err)
		}
	}
	media, err := f.ReadMedia(f.ctx, guest, item.Identifier, "demo.png")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(media.Reader); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("incorrect upload: %v", err)
	}
	bucket, err := f.CreateItem(f.ctx, editor, NewItem{Kind: "bucket", TeamID: team.ID, Title: "Release"})
	if err != nil {
		t.Fatal(err)
	}
	commentEdit := &MediaEdit{Uploads: []Upload{{Key: "/pending/2", Name: "demo.png"}}}
	comment, err := f.AddCommentMedia(f.ctx, guest, bucket.ID, item.Description+" ![guest](/pending/2)", commentEdit)
	if err != nil {
		t.Fatal(err)
	}
	if err := send(guest, commentEdit.Uploads[0].ID, 1<<20); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(comment.Body, "/SOL-2/media/demo.png") {
		t.Fatal(comment.Body)
	}
	gallery, err := f.Gallery(f.ctx, guest, item.ID, 0, false)
	if err != nil || gallery.Count != 1 || gallery.CanUpload || len(gallery.Files) != 1 || len(gallery.Files[0].References) != 2 {
		t.Fatalf("gallery: %+v %v", gallery, err)
	}
	refs := gallery.Files[0].References
	if refs[0] != (store.MediaRef{Identifier: item.Identifier}) || refs[1] != (store.MediaRef{Identifier: bucket.Identifier, CommentID: comment.ID}) {
		t.Fatalf("unexpected media references: %+v", refs)
	}
	remove := &MediaEdit{}
	text := "changed"
	if _, err := f.UpdateItem(f.ctx, editor, item.ID, ItemPatch{Description: &text, Media: remove}); err != nil || len(remove.Unused) != 0 {
		t.Fatalf("shared file offered for deletion: %v %v", remove, err)
	}
	requireCode(t, f.DeleteMedia(f.ctx, guest, []int64{file.ID}, true), CodeForbidden)
	requireCode(t, f.DeleteMedia(f.ctx, editor, []int64{file.ID}, false), CodeConflict)
	if err := f.DeleteCommentMedia(f.ctx, f.admin, comment.ID, remove); err != nil || len(remove.Unused) != 2 {
		t.Fatalf("expected one offer for both files: %v %v", remove, err)
	}
	ids := []int64{file.ID, commentEdit.Uploads[0].ID}
	if _, err := f.AddComment(f.ctx, guest, item.ID, item.Description); err != nil {
		t.Fatal(err)
	}
	requireCode(t, f.DeleteMedia(f.ctx, f.admin, ids, false), CodeConflict)
	if err := f.DeleteMedia(f.ctx, editor, ids[:1], true); err != nil {
		t.Fatal(err)
	}
	if err := f.DeleteMedia(f.ctx, f.admin, ids[1:], false); err != nil {
		t.Fatal(err)
	}
	_, err = f.ReadMedia(f.ctx, guest, item.Identifier, "demo.png")
	requireCode(t, err, CodeNotFound)
	next, err := f.ReserveMedia(f.ctx, editor, item.ID, "../demo.png")
	if err != nil || next.URL != "/SOL-1/media/demo-2.png" {
		t.Fatal(next, err)
	}
}

func TestSupersededTransferCannotOverwriteRetry(t *testing.T) {
	f := newFixture(t)
	team := f.team("Solar", "SOL", f.admin)
	item, err := f.CreateItem(f.ctx, f.admin, NewItem{TeamID: team.ID, Kind: "ticket", Title: "Retry"})
	if err != nil {
		t.Fatal(err)
	}
	u, err := f.ReserveMedia(f.ctx, f.admin, item.ID, "file.png")
	if err != nil {
		t.Fatal(err)
	}
	reader, writer := io.Pipe()
	defer writer.Close()
	done := make(chan error, 1)
	go func() {
		defer reader.Close()
		done <- f.UploadMedia(f.ctx, f.admin, u.ID, reader, 1<<20, 0)
	}()
	header := "\x89PNG\r\n\x1a\n"
	if _, err := writer.Write(append([]byte(header), make([]byte, store.MediaChunkSize)...)); err != nil {
		t.Fatal(err)
	}
	newer := header + "newer"
	if err := f.UploadMedia(f.ctx, f.admin, u.ID, strings.NewReader(newer), 1<<20, 0); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	requireCode(t, <-done, CodeConflict)
	result, err := f.ReadMedia(f.ctx, f.admin, item.Identifier, "file.png")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(result.Reader); err != nil || string(got) != newer {
		t.Fatalf("retry was overwritten: %d bytes, %v", len(got), err)
	}
}

func TestVideoUploadChecksBytesAndLimits(t *testing.T) {
	f := newFixture(t)
	team := f.team("Solar", "SOL", f.admin)
	item, err := f.CreateItem(f.ctx, f.admin, NewItem{Kind: "ticket", TeamID: team.ID, Title: "Video"})
	if err != nil {
		t.Fatal(err)
	}
	request := Upload{Key: "reservation", Name: "clip.mp4"}
	u, err := f.ReserveUpload(f.ctx, f.admin, item.ID, request)
	if err != nil {
		t.Fatal(err)
	}
	if retry, err := f.ReserveUpload(f.ctx, f.admin, item.ID, request); err != nil || retry != u {
		t.Fatal(retry, err)
	}
	mp4 := "\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isommp42"
	send := func(data string, limit int64) error {
		return f.UploadMedia(f.ctx, f.admin, u.ID, strings.NewReader(data), 0, limit)
	}
	requireCode(t, send("<html>", 1000), CodeInvalid)
	requireCode(t, send(mp4, 0), CodeInvalid)
	requireCode(t, send(mp4, 1), CodeTooLarge)
	if err := send(mp4, 1000); err != nil {
		t.Fatal(err)
	}
	m, err := f.ReadMedia(f.ctx, f.admin, item.Identifier, "clip.mp4")
	if err != nil || m.ContentType != "video/mp4" {
		t.Fatal(m, err)
	}
	buf := make([]byte, 5)
	if _, err := m.Reader.ReadAt(buf, 20); !errors.Is(err, io.EOF) || string(buf[:4]) != "mp42" {
		t.Fatal(buf, err)
	}
}
