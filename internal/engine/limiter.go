package engine

import (
	"context"
	"sync"
)

// limiter lets a few reads run at once, and hands a freed place to the
// waiting read of the highest priority, first come first served within
// one.
type limiter struct {
	mu   sync.Mutex
	free int
	wait [numPriorities][]chan struct{}
}

func newLimiter(n int) *limiter { return &limiter{free: n} }

// acquire waits for a place, or until ctx ends.
func (l *limiter) acquire(ctx context.Context, p priority) error {
	l.mu.Lock()
	if l.free > 0 {
		l.free--
		l.mu.Unlock()
		return nil
	}
	ch := make(chan struct{})
	l.wait[p] = append(l.wait[p], ch)
	l.mu.Unlock()
	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		l.mu.Lock()
		defer l.mu.Unlock()
		if i := indexOf(l.wait[p], ch); i >= 0 {
			l.wait[p] = append(l.wait[p][:i], l.wait[p][i+1:]...)
			return ctx.Err()
		}
		// The place was handed over as ctx ended: pass it on.
		l.releaseLocked()
		return ctx.Err()
	}
}

// release frees a place.
func (l *limiter) release() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.releaseLocked()
}

func (l *limiter) releaseLocked() {
	for p := range l.wait {
		if len(l.wait[p]) > 0 {
			ch := l.wait[p][0]
			l.wait[p] = l.wait[p][1:]
			close(ch)
			return
		}
	}
	l.free++
}

func indexOf(chs []chan struct{}, ch chan struct{}) int {
	for i, c := range chs {
		if c == ch {
			return i
		}
	}
	return -1
}
