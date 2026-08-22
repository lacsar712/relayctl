// Package journal appends recloser operation events for post-shift review.
package journal

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

type Event struct {
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"`
	SubstationID   string    `json:"substationId"`
	Payload any       `json:"payload"`
}

type Writer struct {
	mu    sync.Mutex
	path  string
	damID string
	ring  []Event
	limit int
	file  *os.File
}

func Open(path, damID string, memLimit int) (*Writer, error) {
	if memLimit < 32 {
		memLimit = 32
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	return &Writer{path: path, damID: damID, ring: make([]Event, 0, memLimit), limit: memLimit, file: f}, nil
}

func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *Writer) Append(kind string, payload any) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	ev := Event{At: time.Now().UTC(), Kind: kind, SubstationID: w.damID, Payload: payload}
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if w.file != nil {
		if _, err := w.file.Write(append(b, '\n')); err != nil {
			return fmt.Errorf("journal write: %w", err)
		}
	}
	w.ring = append(w.ring, ev)
	if len(w.ring) > w.limit {
		w.ring = w.ring[len(w.ring)-w.limit:]
	}
	return nil
}

func (w *Writer) Recent() []Event {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]Event, len(w.ring))
	copy(out, w.ring)
	return out
}

func (w *Writer) Path() string { return w.path }
