package server

import "github.com/AliSaleemHasan/roam/internal/store"

const ringCapacity = 500

// RingBuffer is the per-session replay window of the newest events.
type RingBuffer struct {
	capacity     int
	events       []store.Event
	head         int
	count        int
	evicted      bool
	maxEvictedID int64
}

func NewRingBuffer(capacity int) *RingBuffer {
	if capacity <= 0 {
		capacity = ringCapacity
	}
	return &RingBuffer{capacity: capacity}
}

// Append retains ev and drops the oldest event once the window is full.
func (r *RingBuffer) Append(ev store.Event) {
	if r.capacity <= 0 {
		r.capacity = ringCapacity
	}
	if r.events == nil {
		r.events = make([]store.Event, r.capacity)
	}
	if r.count == r.capacity {
		dropped := r.events[r.head]
		if !r.evicted || dropped.ID > r.maxEvictedID {
			r.maxEvictedID = dropped.ID
		}
		r.evicted = true
		r.events[r.head] = ev
		r.head = (r.head + 1) % r.capacity
		return
	}
	r.events[(r.head+r.count)%r.capacity] = ev
	r.count++
}

// After reports events newer than afterID when every newer published event is still retained.
// A miss means the cursor is older than the window and the caller should read SQLite.
func (r *RingBuffer) After(afterID int64) ([]store.Event, bool) {
	if r.count == 0 {
		return nil, false
	}
	oldest := r.events[r.head]
	if r.evicted {
		if afterID < r.maxEvictedID {
			return nil, false
		}
	} else if afterID < oldest.ID {
		return nil, false
	}
	out := make([]store.Event, 0, r.count)
	for i := 0; i < r.count; i++ {
		ev := r.events[(r.head+i)%r.capacity]
		if ev.ID > afterID {
			out = append(out, ev)
		}
	}
	return out, true
}
