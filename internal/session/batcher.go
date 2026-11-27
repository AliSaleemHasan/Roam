package session

import (
	"context"
	"time"

	"github.com/AliSaleemHasan/roam/internal/store"
)

// EventBatcher buffers chunk events for up to FlushInterval (default 50ms) before
// committing them to SQLite, while flushing non-chunk events (blocks, permissions,
// checkpoints, status, errors) immediately in strict sequence order.
type EventBatcher struct{}

// NewEventBatcher creates a batcher backed by st with the given flush interval.
func NewEventBatcher(st store.Store, flushInterval time.Duration) *EventBatcher {
	return &EventBatcher{}
}

// Enqueue adds an event to the batcher. Non-chunk events trigger an immediate flush.
func (b *EventBatcher) Enqueue(ctx context.Context, ev store.Event) error {
	return errNotImplemented
}

// Flush immediately persists any buffered events to SQLite.
func (b *EventBatcher) Flush(ctx context.Context) error {
	return errNotImplemented
}

// Close flushes remaining buffered events and stops the background flush loop.
func (b *EventBatcher) Close(ctx context.Context) error {
	return errNotImplemented
}
