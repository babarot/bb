package engine

import (
	"context"
	"sync"
)

// queue sends events in order on out without ever making the sender wait:
// a read that ends while the screen is busy does not hold its place in
// the limiter.
type queue struct {
	out    chan Event
	mu     sync.Mutex
	items  []Event
	notify chan struct{}
}

func newQueue(ctx context.Context) *queue {
	q := &queue{out: make(chan Event), notify: make(chan struct{}, 1)}
	go q.pump(ctx)
	return q
}

func (q *queue) push(ev Event) {
	q.mu.Lock()
	q.items = append(q.items, ev)
	q.mu.Unlock()
	select {
	case q.notify <- struct{}{}:
	default:
	}
}

func (q *queue) pump(ctx context.Context) {
	for {
		q.mu.Lock()
		if len(q.items) == 0 {
			q.mu.Unlock()
			select {
			case <-q.notify:
				continue
			case <-ctx.Done():
				return
			}
		}
		ev := q.items[0]
		q.items = q.items[1:]
		q.mu.Unlock()
		select {
		case q.out <- ev:
		case <-ctx.Done():
			return
		}
	}
}
