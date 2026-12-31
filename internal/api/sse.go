package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/store"
	"github.com/33313/campfire/internal/stream"
)

const heartbeat = 20 * time.Second

func notification(e store.Event) stream.Notification {
	return stream.Notification{Seq: e.Seq, Kind: e.Kind, Field: e.Field, Identifier: e.ItemIdentifier,
		Bucket: e.BucketIdentifier, TeamID: e.TeamID, Version: e.ItemVersion}
}

func (s *Server) Publish(e store.Event) { s.bus.Publish(notification(e)) }

func (s *Server) Announce(field string) {
	s.bus.Publish(stream.Notification{Kind: store.EvInstanceStatus, Field: field})
}

func (s *Server) streamHandler(w http.ResponseWriter, r *http.Request) {
	var a core.Actor
	defer core.ReportPanic(r.Context(), r.Pattern, &a)
	a, err := s.actor(r)
	if err != nil {
		fail(w, r, a, err)
		return
	}
	if a.UserID == 0 {
		fail(w, r, a, &core.Error{Code: core.CodeUnauthenticated, Message: "sign in first"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, r, a, core.Internal("this server cannot stream", nil))
		return
	}

	notifications, reset, cancel := s.bus.Subscribe()
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ctx := r.Context()
	sent := int64(0)
	filter := s.svc.NotificationFilter(cookie(r, sessionCookie))
	check := func(teamID int64) (visible, open bool) {
		visible, err := filter(ctx, teamID)
		if err != nil {
			core.Report(ctx, r.Pattern, a, err)
		}
		return visible, err == nil
	}
	send := func(id int64, n stream.Notification) bool {
		visible, open := check(n.TeamID)
		if !open {
			return false
		}
		if visible {
			writeEvent(w, flusher, id, n)
			sent = max(sent, id)
		}
		return true
	}

	cursor, _ := strconv.ParseInt(r.Header.Get("Last-Event-ID"), 10, 64)
	if cursor == 0 {
		cursor = queryFrom(r).number("cursor")
	}
	if cursor > 0 {
		events, tooFar, err := s.svc.StreamReplay(ctx, a, cursor)
		if err != nil {
			core.Report(ctx, r.Pattern, a, err)
			return
		}
		if tooFar {
			writeEvent(w, flusher, 0, stream.Notification{Kind: "reset"})
		}
		for _, e := range events {
			if !send(e.Seq, notification(e)) {
				return
			}
		}
	}

	if sent == 0 {
		latest, err := s.svc.LatestSeq(ctx)
		if err != nil {
			core.Report(ctx, r.Pattern, a, err)
			return
		}
		sent = latest
		writeEvent(w, flusher, latest, stream.Notification{Seq: latest, Kind: "hello"})
	}

	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-reset:
			writeEvent(w, flusher, 0, stream.Notification{Kind: "reset"})
			return
		case n, ok := <-notifications:
			if !ok {
				return
			}
			if n.Seq != 0 && n.Seq <= sent {
				continue
			}
			if !send(n.Seq, n) {
				return
			}
		case <-ticker.C:
			if _, open := check(0); !open {
				return
			}
			fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		}
	}
}

func writeEvent(w http.ResponseWriter, f http.Flusher, id int64, n stream.Notification) {
	body, err := json.Marshal(n)
	if err != nil {
		return
	}
	if id > 0 {
		fmt.Fprintf(w, "id: %d\n", id)
	}
	fmt.Fprintf(w, "data: %s\n\n", body)
	f.Flush()
}
