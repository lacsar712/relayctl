// Package store holds deep-copied reservoir snapshots.
package store

import (
	"sync"
	"time"

	"github.com/lacsar712/relayctl/internal/model"
	"github.com/lacsar712/relayctl/internal/bay"
)

type SetpointStore struct {
	mu    sync.RWMutex
	damID string
	bays  map[model.BayID]model.BayCurrent
	mode  model.PlantMode
}

func NewSetpointStore(damID string) *SetpointStore {
	return &SetpointStore{damID: damID, bays: make(map[model.BayID]model.BayCurrent)}
}

func (s *SetpointStore) ReplaceAll(bays map[model.BayID]model.BayCurrent, mode model.PlantMode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bays = bay.CloneBayMap(bays)
	s.mode = mode
}

func (s *SetpointStore) Snapshot(at time.Time) model.SetpointSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return model.SetpointSnapshot{
		Bays: bay.CloneBayMap(s.bays), CapturedAt: at, Mode: s.mode, SubstationID: s.damID,
	}
}

func (s *SetpointStore) BayCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.bays)
}

func (s *SetpointStore) Mode() model.PlantMode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mode
}
