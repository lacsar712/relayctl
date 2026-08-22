// Package gate position aggregation for multi-leaf bays.
package breaker

import (
	"fmt"
	"sync"

	"github.com/lacsar712/relayctl/internal/model"
)

type BayRegistry struct {
	mu     sync.RWMutex
	leaves map[model.BreakerID]*Radial
}

func NewBayRegistry() *BayRegistry {
	return &BayRegistry{leaves: make(map[model.BreakerID]*Radial)}
}

func (b *BayRegistry) Register(r *Radial) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.leaves[r.ID()] = r
}

func (b *BayRegistry) Get(id model.BreakerID) (*Radial, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	r, ok := b.leaves[id]
	return r, ok
}

func (b *BayRegistry) AllPositions() map[model.BreakerID]model.GatePosition {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make(map[model.BreakerID]model.GatePosition, len(b.leaves))
	for id, leaf := range b.leaves {
		out[id] = leaf.SnapshotPosition()
	}
	return out
}

func (b *BayRegistry) MeanOpenPct() (float64, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if len(b.leaves) == 0 {
		return 0, fmt.Errorf("gate registry: no leaves registered")
	}
	var sum float64
	for _, leaf := range b.leaves {
		sum += leaf.SnapshotPosition().OpenPct
	}
	return sum / float64(len(b.leaves)), nil
}
