package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/33313/campfire/internal/api"
	"github.com/33313/campfire/internal/config"
	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/updates"
)

func TestServeLifecycle(t *testing.T) {
	t.Run("stop", func(t *testing.T) { testServe(t, false) })
	t.Run("restore", func(t *testing.T) { testServe(t, true) })
}

func testServe(t *testing.T, restore bool) {
	cfg := config.Default(t.TempDir())
	cfg.Updates.Check = false
	db, err := open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var last api.RestoreResult
	changes := newRestarts(&last)
	type result struct {
		action func() error
		err    error
	}
	done := make(chan result, 1)
	go func() {
		action, err := serve(ctx, cfg, "", db, listener, changes)
		done <- result{action, err}
	}()
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://" + listener.Addr().String() + "/api/instance")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatal(res.Status)
	}
	for _, path := range []string{"/", "/SOL-42", "/api/instance"} {
		res, err := client.Get("http://" + listener.Addr().String() + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		policy := "; " + res.Header.Get("Content-Security-Policy") + ";"
		if !strings.Contains(policy, "; script-src 'self';") || !strings.Contains(policy, "; frame-ancestors 'none';") {
			t.Fatalf("%s was sent with the policy %q", path, policy)
		}
	}

	svc := core.New(db)
	if _, err := svc.Bootstrap(ctx, "root", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	session, err := svc.SignIn(ctx, "root", "correct horse battery", "")
	if err != nil {
		t.Fatal(err)
	}
	unused, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer unused.Close()
	tab, err := http.NewRequestWithContext(t.Context(), "GET", "http://"+listener.Addr().String()+"/api/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	tab.AddCookie(&http.Cookie{Name: "campfire_session", Value: session.Token})
	stream, err := http.DefaultClient.Do(tab)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != http.StatusOK {
		t.Fatal(stream.Status)
	}

	if restore {
		snap, err := takeSnapshot(ctx, cfg, db)
		if err != nil {
			t.Fatal(err)
		}
		if err := changes.restore(ctx, cfg, core.Actor{}, filepath.Join(cfg.Snapshots.Dir, "missing.db"), nil, "bad"); err == nil {
			t.Fatal("prepared missing snapshot")
		}
		if err := changes.restore(ctx, cfg, core.Actor{}, snap.Path, nil, "retry"); err != nil {
			t.Fatal(err)
		}
		if err := changes.update(ctx, "", updates.New("dev"), nil); !errors.Is(err, errRestartPending) {
			t.Fatalf("competing update: %v", err)
		}
		if err := changes.move(cfg, "", t.TempDir(), nil); !errors.Is(err, errRestartPending) {
			t.Fatalf("competing move: %v", err)
		}
	} else {
		cancel()
	}

	var stopped result
	select {
	case stopped = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown waited for an open tab")
	}
	if stopped.err != nil {
		t.Fatal(stopped.err)
	}
	if db.W.Ping() == nil || db.R.Ping() == nil {
		t.Fatal("database still open")
	}
	rebound, err := net.Listen("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	rebound.Close()
	if (stopped.action != nil) != restore || last.ID != "" {
		t.Fatalf("unexpected pending action or early restore result: %+v", last)
	}
	if restore {
		if err := stopped.action(); err != errRestored {
			t.Fatal(err)
		}
		if last.ID != "retry" || !last.Success {
			t.Fatalf("restore result: %+v", last)
		}
	}
}

func TestPeriodicShutdownWaitsForRunningJob(t *testing.T) {
	started, finished := make(chan struct{}), make(chan struct{})
	stop := startPeriodic(time.Millisecond, func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		close(finished)
	})
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("worker never started")
	}
	stop()
	select {
	case <-finished:
	default:
		t.Fatal("worker still running after stop")
	}
}

func TestRestartDuringPreparation(t *testing.T) {
	changes := newRestarts(&api.RestoreResult{})
	started, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- changes.request(func() (func() error, error) {
			close(started)
			<-release
			return nil, context.Canceled
		})
	}()
	<-started
	err := changes.update(t.Context(), "", updates.New("dev"), nil)
	close(release)
	if !errors.Is(err, errRestartPending) {
		t.Fatalf("update during preparation: %v", err)
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("preparation: %v", err)
	}
}
