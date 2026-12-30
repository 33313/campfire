package main

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/33313/campfire/internal/api"
	"github.com/33313/campfire/internal/config"
	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/updates"
)

var errRestartPending = errors.New("a restart is already pending")

type restarts struct {
	mu    sync.Mutex
	ready chan func() error
	last  *api.RestoreResult
}

func newRestarts(last *api.RestoreResult) *restarts {
	return &restarts{ready: make(chan func() error, 1), last: last}
}

func (r *restarts) request(prepare func() (func() error, error)) error {
	if !r.mu.TryLock() {
		return errRestartPending
	}
	action, err := prepare()
	if err != nil {
		r.mu.Unlock()
		return err
	}
	r.ready <- action
	return nil
}

func (r *restarts) restore(ctx context.Context, cfg config.Config, a core.Actor, path string, missing []int64, id string) error {
	return r.request(func() (func() error, error) {
		install, err := prepareRestore(ctx, cfg, a, path, missing)
		if err != nil {
			return nil, err
		}
		return func() error {
			err := install()
			*r.last = api.RestoreResult{ID: id, Success: err == nil}
			if err != nil {
				log.Printf("restoring %s failed: %v", path, err)
			}
			return errRestored
		}, nil
	})
}

func (r *restarts) update(ctx context.Context, exe string, checker *updates.Checker, record func(version string) error) error {
	return r.request(func() (func() error, error) {
		status := checker.Status()
		if !status.Newer || status.Error != "" {
			return nil, errors.New("no new release is ready to install")
		}
		staged, err := updates.Stage(ctx, exe, status.Latest.Version)
		if err != nil {
			return nil, err
		}
		if err := record(status.Latest.Version); err != nil {
			os.Remove(staged)
			return nil, err
		}
		return func() error { return installAndRestart(exe, staged) }, nil
	})
}

func (r *restarts) move(cfg config.Config, configPath, dir string, record func() error) error {
	return r.request(func() (func() error, error) {
		if err := checkMoveTarget(cfg, configPath, dir); err != nil {
			return nil, err
		}
		if err := record(); err != nil {
			return nil, err
		}
		return func() error {
			if err := moveData(cfg, configPath, dir); err != nil {
				log.Printf("moving the data to %s failed; still using %s: %v", dir, filepath.Dir(cfg.Database), err)
			}
			return errRestart
		}, nil
	})
}
