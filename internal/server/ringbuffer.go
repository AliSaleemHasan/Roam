package server

import "github.com/AliSaleemHasan/roam/internal/store"

const ringCapacity = 500

// RingBuffer is the per-session replay window of the newest events.
type RingBuffer struct {
	capacity int
}

func NewRingBuffer(capacity int) *RingBuffer {
	if capacity <= 0 {
		capacity = ringCapacity
	}
	return &RingBuffer{capacity: capacity}
}

// Append retains ev. The stub drops it.
func (r *RingBuffer) Append(store.Event) {}

// After reports events newer than afterID when the cursor is inside the window.
// The stub always misses.
func (r *RingBuffer) After(afterID int64) ([]store.Event, bool) {
	return nil, false
}
