package api

import (
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/33313/campfire/internal/backup"
	"github.com/33313/campfire/internal/config"
	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/store"
)

type Snapshots struct {
	config.Snapshots
	Take        func(context.Context) (backup.Snapshot, error)
	Restore     func(ctx context.Context, a core.Actor, path string, missing []int64, id string) error
	LastRestore RestoreResult
}

type RestoreResult struct {
	ID      string
	Success bool
}

func (s *Server) applySnapshot(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	var in struct {
		Confirm string
		Missing []int64
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Confirm != "RESTORE" || s.Snapshots.Restore == nil {
		return nil, &core.Error{Code: core.CodeInvalid, Message: "confirm the snapshot restore first"}
	}
	snaps, err := backup.List(s.Snapshots.Dir)
	if err != nil {
		return nil, backupErr(err)
	}
	for _, snap := range snaps {
		if filepath.Base(snap.Path) != r.PathValue("name") {
			continue
		}
		id := rand.Text()
		if err := s.Snapshots.Restore(r.Context(), a, snap.Path, in.Missing, id); err != nil {
			return nil, stopped("Restore", err)
		}
		return map[string]string{"id": id}, nil
	}
	return nil, &core.Error{Code: core.CodeNotFound, Message: "that snapshot is no longer available"}
}

func (s *Server) CheckSnapshots(ctx context.Context) {
	s.snapshotChecks.Run(ctx, s.Snapshots.Dir, func() { s.Announce("snapshots") })
}

type snapshotList struct {
	Snapshots []backup.Snapshot `json:"snapshots"`
	Directory string            `json:"directory"`
	Enabled   bool              `json:"enabled"`
	Keep      int               `json:"keep"`
	Interval  string            `json:"interval"`
	Version   int               `json:"version"`
	Replica   *replicaStatus    `json:"replica,omitempty"`
}

type replicaStatus struct {
	Directory string    `json:"directory"`
	From      time.Time `json:"from,omitzero"`
	To        time.Time `json:"to,omitzero"`
}

type restoreInstructions struct {
	Command string  `json:"command"`
	Note    string  `json:"note"`
	Missing []int64 `json:"missing,omitempty"`
}

func (s *Server) listSnapshots(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	snaps, err := backup.List(s.Snapshots.Dir)
	if err != nil {
		return nil, backupErr(err)
	}
	s.snapshotChecks.Fill(snaps)
	c := s.Snapshots.Snapshots
	out := snapshotList{Snapshots: snaps, Directory: c.Dir, Enabled: c.Enabled,
		Keep: c.Keep, Interval: c.Interval, Version: store.Version()}
	if c.Replica != "" {
		from, to, err := backup.Window(r.Context(), c.Replica)
		if err != nil {
			return nil, backupErr(err)
		}
		out.Replica = &replicaStatus{Directory: c.Replica, From: from, To: to}
	}
	return out, nil
}

func (s *Server) createSnapshot(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	snap, err := s.Snapshots.Take(r.Context())
	if err == nil {
		s.snapshotChecks.Remember(snap)
	}
	s.Announce("snapshots")
	if snap.Path != "" {
		err = errors.Join(err, s.svc.RecordInstance(r.Context(), a, "snapshot", "", filepath.Base(snap.Path)))
	}
	if err != nil {
		return nil, backupErr(err)
	}
	return snap, nil
}

func (s *Server) deleteSnapshot(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	snaps, err := backup.List(s.Snapshots.Dir)
	if err != nil {
		return nil, backupErr(err)
	}
	for _, snap := range snaps {
		if filepath.Base(snap.Path) == r.PathValue("name") {
			if err := backup.Remove(snap.Path); err != nil {
				return nil, backupErr(err)
			}
			s.Announce("snapshots")
			return nil, s.svc.RecordInstance(r.Context(), a, "snapshot", r.PathValue("name"), "")
		}
	}
	return nil, &core.Error{Code: core.CodeNotFound, Message: "there is no snapshot by that name"}
}

func (s *Server) restoreSnapshot(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	var in struct {
		Path string
		At   time.Time
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !in.At.IsZero() {
		return s.restoreAt(r, in.At)
	}
	path := filepath.Join(s.Snapshots.Dir, filepath.Base(in.Path))
	version, verifyErr := backup.Inspect(r.Context(), path)
	if version == 0 && verifyErr != nil {
		return nil, &core.Error{Code: core.CodeInvalid, Field: "path", Message: "that snapshot did not verify: " + verifyErr.Error()}
	}
	missing, err := backup.MissingMedia(r.Context(), path, true)
	if err != nil {
		return nil, &core.Error{Code: core.CodeInvalid, Field: "path", Message: "that snapshot did not verify: " + err.Error()}
	}
	if len(missing) != 0 {
		return restoreInstructions{
			Command: "campfire restore -allow-missing-media " + path,
			Note:    "Some files are missing or damaged. This command recovers all records and the remaining files. Stop the server before running it.",
			Missing: missing,
		}, nil
	}
	return restoreInstructions{
		Command: "campfire restore " + path,
		Note:    "Stop the server, run this command, then start it again.",
	}, nil
}

func (s *Server) restoreAt(r *http.Request, at time.Time) (any, error) {
	dir := s.Snapshots.Replica
	if dir == "" {
		return nil, &core.Error{Code: core.CodeInvalid, Field: "at", Message: "there is no replica; set snapshots.replica"}
	}
	from, to, err := backup.Window(r.Context(), dir)
	if err != nil {
		return nil, backupErr(err)
	}
	if to.IsZero() || at.Before(from) || at.After(to) {
		return nil, &core.Error{Code: core.CodeInvalid, Field: "at", Message: "the replica does not reach that moment"}
	}
	return restoreInstructions{
		Command: "campfire restore -at " + at.UTC().Format(time.RFC3339),
		Note:    "Stop the server, run this command, then start it again.",
	}, nil
}

func backupErr(err error) error {
	return core.Internal(err.Error(), err)
}

func stopped(what string, err error) error {
	if errors.Is(err, backup.ErrNoRoom) {
		return &core.Error{Code: core.CodeTooLarge, Message: what + " stopped: " + err.Error()}
	}
	message := what + " stopped. " + err.Error()
	var disk *fs.PathError
	if errors.As(err, &disk) {
		return core.Internal(message, err)
	}
	return &core.Error{Code: core.CodeInvalid, Message: message}
}

type watchedWriter struct {
	http.ResponseWriter
	failed bool
}

func (w *watchedWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.failed = w.failed || err != nil
	return n, err
}

func (s *Server) checkImport(_ http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	if err := backup.CheckRoom(s.Snapshots.Dir, queryInt(r, "size"), queryBool(r, "zip")); err != nil {
		return nil, stopped("Import", err)
	}
	return nil, nil
}

func (s *Server) importSnapshot(_ http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	snap, err := backup.Import(r.Context(), s.Snapshots.Dir, r.Body, r.ContentLength)
	if err != nil {
		return nil, stopped("Import", err)
	}
	s.snapshotChecks.Remember(snap)
	s.Announce("snapshots")
	return snap, s.svc.RecordInstance(r.Context(), a, "snapshot_imported", "", filepath.Base(snap.Path))
}

func (s *Server) exportSnapshot(_ http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	snaps, err := backup.List(s.Snapshots.Dir)
	if err != nil {
		return nil, backupErr(err)
	}
	for _, snap := range snaps {
		if filepath.Base(snap.Path) != r.PathValue("name") {
			continue
		}
		if err := backup.Verify(snap.Path); err != nil {
			return nil, &core.Error{Code: core.CodeInvalid, Message: err.Error()}
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/zip")
			filename := strings.TrimSuffix(filepath.Base(snap.Path), ".db") + ".zip"
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
			w.Header().Set("Cache-Control", "private, no-store")
			out := &watchedWriter{ResponseWriter: w}
			if err := backup.Export(r.Context(), snap, out); err != nil {
				if !out.failed {
					core.Report(r.Context(), r.Pattern, a, err)
				}
				panic(http.ErrAbortHandler)
			}
		}), nil
	}
	return nil, &core.Error{Code: core.CodeNotFound, Message: "that snapshot is no longer available"}
}
