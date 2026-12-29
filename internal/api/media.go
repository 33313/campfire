package api

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/33313/campfire/internal/core"
)

func mediaResult(value any, edit *core.MediaEdit) any {
	if edit == nil {
		return value
	}
	return map[string]any{"result": value, "media": edit}
}

func (s *Server) getMedium(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.ReadMedia(r.Context(), a, r.PathValue("identifier"), r.PathValue("filename"))
}

func (s *Server) gallery(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var id int64
	if r.PathValue("id") != "" {
		var err error
		id, err = pathID(r, "id")
		if err != nil {
			return nil, err
		}
	}
	return s.svc.Gallery(r.Context(), a, id, queryInt(r, "after"), queryBool(r, "countOnly"))
}

func (s *Server) reserveMedium(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var in struct{ Name, Key string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, err := s.svc.ReserveUpload(r.Context(), a, id, core.Upload{Name: in.Name, Key: in.Key})
	return u, s.uploadError(err, a, 0)
}

func (s *Server) uploadMedium(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	upload := s.svc.UploadMedia
	if queryBool(r, "replace") {
		upload = s.svc.ReplaceMedia
	}
	err = upload(r.Context(), a, id, r.Body, s.MaxImage, s.MaxVideo)
	if r.Context().Err() != nil {
		return nil, err
	}
	return nil, s.uploadError(err, a, id)
}

func (s *Server) deleteMedia(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct {
		IDs   []int64
		Force bool
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return nil, s.svc.DeleteMedia(r.Context(), a, in.IDs, in.Force)
}

type uploadFailure struct {
	ID      int64  `json:"id"`
	At      int64  `json:"at"`
	User    string `json:"user"`
	MediaID int64  `json:"mediaId"`
	Message string `json:"message"`
}

type uploadErrors struct {
	sync.Mutex
	recent []uploadFailure
}

func (s *Server) uploadError(err error, a core.Actor, id int64) error {
	var problem *core.Error
	if err == nil || errors.As(err, &problem) {
		return err
	}
	msg := "Database write failed. Check storage permissions and database integrity."
	if errors.Is(err, syscall.ENOSPC) || strings.Contains(strings.ToLower(err.Error()), "full") {
		msg = "Insufficient disk space. Free space on the database volume."
	}
	now := time.Now().UnixMicro()
	s.uploadErrors.Lock()
	defer s.uploadErrors.Unlock()
	s.uploadErrors.recent = append([]uploadFailure{{now, now, a.Username, id, msg}}, s.uploadErrors.recent...)
	s.uploadErrors.recent = s.uploadErrors.recent[:min(len(s.uploadErrors.recent), 30)]
	s.Announce("uploads")
	return &core.Error{Code: "internal", Message: fmt.Sprintf("Upload failed. Contact an instance administrator with reference U-%d.", now)}
}

func (s *Server) listUploadErrors(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	s.uploadErrors.Lock()
	defer s.uploadErrors.Unlock()
	return slices.Clone(s.uploadErrors.recent), nil
}

func (s *Server) dismissUploadError(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	s.uploadErrors.Lock()
	defer s.uploadErrors.Unlock()
	s.uploadErrors.recent = slices.DeleteFunc(s.uploadErrors.recent, func(e uploadFailure) bool { return e.ID == id })
	s.Announce("uploads")
	return nil, nil
}
