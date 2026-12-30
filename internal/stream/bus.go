package stream

import "sync"

type Notification struct {
	Seq        int64  `json:"seq"`
	Kind       string `json:"kind"`
	Field      string `json:"field,omitempty"`
	Identifier string `json:"identifier,omitempty"`
	Bucket     string `json:"bucket,omitempty"`
	TeamID     int64  `json:"teamId,omitempty"`
	Version    int64  `json:"version,omitempty"`
}

const queue = 256

type subscriber struct {
	ch    chan Notification
	reset chan struct{}
	over  bool
}

type Bus struct {
	mu     sync.Mutex
	next   int64
	subs   map[int64]*subscriber
	closed bool
}

func NewBus() *Bus { return &Bus{subs: map[int64]*subscriber{}} }

func (b *Bus) Subscribe() (<-chan Notification, <-chan struct{}, func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.next++
	id := b.next
	s := &subscriber{ch: make(chan Notification, queue), reset: make(chan struct{}, 1)}
	if b.closed {
		close(s.ch)
	} else {
		b.subs[id] = s
	}
	return s.ch, s.reset, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.subs, id)
	}
}

func (b *Bus) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for id, s := range b.subs {
		close(s.ch)
		delete(b.subs, id)
	}
}

func (b *Bus) Publish(n Notification) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, s := range b.subs {
		if s.over {
			continue
		}
		select {
		case s.ch <- n:
		default:
			s.over = true
			select {
			case s.reset <- struct{}{}:
			default:
			}
		}
	}
}

func (b *Bus) Subscribers() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.subs)
}
