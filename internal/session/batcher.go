package session

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
)

var errBatcherClosed = errors.New("session: event batcher closed")

type EventBatcher struct {
	st       store.Store
	interval time.Duration

	flushMu     sync.Mutex
	mu          sync.Mutex
	buf         []store.Event
	closed      bool
	onPersisted func([]store.Event)

	armCh  chan struct{}
	stopCh chan struct{}
	done   chan struct{}
}

func NewEventBatcher(st store.Store, flushInterval time.Duration) *EventBatcher {
	if flushInterval <= 0 {
		flushInterval = DefaultFlushInterval
	}
	b := &EventBatcher{
		st:       st,
		interval: flushInterval,
		armCh:    make(chan struct{}, 1),
		stopCh:   make(chan struct{}),
		done:     make(chan struct{}),
	}
	go b.run()
	return b
}

func (b *EventBatcher) SetOnPersisted(fn func([]store.Event)) {
	b.mu.Lock()
	b.onPersisted = fn
	b.mu.Unlock()
}

// withFlushLock commits events already buffered, then runs fn before a later
// Flush can commit. fn must not enqueue, flush, close the batcher, or take this lock again.
func (b *EventBatcher) withFlushLock(fn func() error) error {
	b.flushMu.Lock()
	defer b.flushMu.Unlock()
	if err := b.flushLocked(context.Background()); err != nil {
		return err
	}
	return fn()
}

func (b *EventBatcher) Enqueue(ctx context.Context, ev store.Event) error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return errBatcherClosed
	}
	b.buf = append(b.buf, ev)
	shouldArm := len(b.buf) == 1 && ev.Kind == string(agent.EventChunk)
	b.mu.Unlock()

	if ev.Kind != string(agent.EventChunk) {
		return b.Flush(ctx)
	}
	if shouldArm {
		select {
		case b.armCh <- struct{}{}:
		default:
		}
	}
	return nil
}

func (b *EventBatcher) Flush(ctx context.Context) error {
	if b.st == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	b.flushMu.Lock()
	defer b.flushMu.Unlock()
	return b.flushLocked(ctx)
}

func (b *EventBatcher) flushLocked(ctx context.Context) error {
	if b.st == nil {
		return nil
	}
	b.mu.Lock()
	if len(b.buf) == 0 {
		b.mu.Unlock()
		return nil
	}
	batch := b.buf
	b.buf = nil
	b.mu.Unlock()

	persisted, err := b.st.AppendEvents(ctx, batch)
	if err != nil {
		return err
	}
	b.mu.Lock()
	fn := b.onPersisted
	b.mu.Unlock()
	if fn != nil && len(persisted) > 0 {
		fn(persisted)
	}
	return nil
}

func (b *EventBatcher) Close(ctx context.Context) error {
	b.mu.Lock()
	alreadyClosed := b.closed
	b.closed = true
	b.mu.Unlock()

	if !alreadyClosed {
		close(b.stopCh)
	}
	<-b.done

	if ctx == nil {
		ctx = context.Background()
	}
	return b.Flush(ctx)
}

func (b *EventBatcher) run() {
	defer close(b.done)

	var timer *time.Timer
	var timerC <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	for {
		select {
		case <-b.stopCh:
			return
		case <-b.armCh:
			if timer == nil {
				timer = time.NewTimer(b.interval)
				timerC = timer.C
			}
		case <-timerC:
			timer = nil
			timerC = nil
			_ = b.Flush(context.Background())

			b.mu.Lock()
			hasMore := len(b.buf) > 0 && !b.closed
			b.mu.Unlock()
			if hasMore {
				timer = time.NewTimer(b.interval)
				timerC = timer.C
			}
		}
	}
}
