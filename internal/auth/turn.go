package auth

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

const Turns = 2

var ErrBusy = errors.New("too many passwords are being checked at once")

type sourceKey struct{}

func WithSource(ctx context.Context, source string) context.Context {
	return context.WithValue(ctx, sourceKey{}, source)
}

func Source(ctx context.Context) string {
	source, _ := ctx.Value(sourceKey{}).(string)
	return source
}

type Turn struct {
	line *line
	once sync.Once
}

func TakeTurn(ctx context.Context) (*Turn, error) { return passwords.take(ctx) }

func (t *Turn) Done() {
	t.once.Do(func() {
		t.line.mu.Lock()
		defer t.line.mu.Unlock()
		t.line.pass()
	})
}

type line struct {
	room int
	wait time.Duration

	mu      sync.Mutex
	free    int
	round   int
	waiting []*waiter
}

type waiter struct {
	source string
	round  int
	turn   chan bool
}

var passwords = &line{free: Turns, room: 512, wait: 5 * time.Second}

func (l *line) take(ctx context.Context) (*Turn, error) {
	source := Source(ctx)
	l.mu.Lock()
	if l.free > 0 {
		l.free--
		l.mu.Unlock()
		return &Turn{line: l}, nil
	}
	w := l.join(source)
	l.mu.Unlock()
	if w == nil {
		return nil, ErrBusy
	}

	timer := time.NewTimer(l.wait)
	defer timer.Stop()
	select {
	case ok := <-w.turn:
		if ok {
			return &Turn{line: l}, nil
		}
		return nil, ErrBusy
	case <-timer.C:
	case <-ctx.Done():
	}
	l.leave(w)
	return nil, ErrBusy
}

func (l *line) join(source string) *waiter {
	w := &waiter{source: source, round: l.round, turn: make(chan bool, 1)}
	last := 0
	for i, other := range l.waiting {
		if other.source == source {
			w.round = max(w.round, other.round+1)
		}
		if other.round >= l.waiting[last].round {
			last = i
		}
	}
	if len(l.waiting) >= l.room {
		if l.waiting[last].round <= w.round {
			return nil
		}
		l.waiting[last].turn <- false
		l.waiting = slices.Delete(l.waiting, last, last+1)
	}
	l.waiting = append(l.waiting, w)
	return w
}

func (l *line) leave(w *waiter) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if i := slices.Index(l.waiting, w); i >= 0 {
		l.waiting = slices.Delete(l.waiting, i, i+1)
	} else if <-w.turn {
		l.pass()
	}
}

func (l *line) pass() {
	if len(l.waiting) == 0 {
		l.free++
		return
	}
	next := 0
	for i, w := range l.waiting {
		if w.round < l.waiting[next].round {
			next = i
		}
	}
	w := l.waiting[next]
	l.waiting = slices.Delete(l.waiting, next, next+1)
	l.round = w.round
	w.turn <- true
}
