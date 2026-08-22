// Package store holds deep-copied reservoir snapshots.
package store

import (
	"sync"
	"time"

	"github.com/lacsar712/damgate/internal/model"
	"github.com/lacsar712/damgate/internal/reservoir"
)

type ReservoirStore struct {
	mu    sync.RWMutex
	damID string
	bays  map[model.BayID]model.BayLevel
	mode  model.DamMode
}

func NewReservoirStore(damID string) *ReservoirStore {
	return &ReservoirStore{damID: damID, bays: make(map[model.BayID]model.BayLevel)}
}

func (s *ReservoirStore) ReplaceAll(bays map[model.BayID]model.BayLevel, mode model.DamMode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bays = reservoir.CloneBayMap(bays)
	s.mode = mode
}

func (s *ReservoirStore) Snapshot(at time.Time) model.ReservoirSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return model.ReservoirSnapshot{
		Bays: reservoir.CloneBayMap(s.bays), CapturedAt: at, Mode: s.mode, DamID: s.damID,
	}
}

func (s *ReservoirStore) BayCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.bays)
}

func (s *ReservoirStore) Mode() model.DamMode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mode
}
