// Package interlock hold-confirm window for under-discharge watch.
package interlock

import (
	"sync"
	"time"
)

// HoldConfirm tracks an operator hold/confirm window for under-discharge checks.
type HoldConfirm struct {
	mu       sync.Mutex
	open     bool
	openedAt time.Time
	duration time.Duration
}

// Open starts a confirm window at processNow for the given duration.
func (h *HoldConfirm) Open(processNow time.Time, dur time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.open = true
	h.openedAt = processNow
	h.duration = dur
}

// IsClosed reports whether the confirm window has closed at processNow.
func (h *HoldConfirm) IsClosed(processNow time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.open {
		return true
	}
	return !processNow.Before(h.openedAt.Add(h.duration))
}

// OpenedAt returns the process instant when the window opened.
func (h *HoldConfirm) OpenedAt() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.openedAt
}

// Reset clears the window.
func (h *HoldConfirm) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.open = false
	h.openedAt = time.Time{}
}
