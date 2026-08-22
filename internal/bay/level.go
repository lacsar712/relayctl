// Package reservoir maintains crest level book from sensor ingest.
package bay

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/lacsar712/relayctl/internal/model"
)

var (
	ErrUnknownBay   = errors.New("reservoir: unknown bay")
	ErrStaleSample  = errors.New("reservoir: stale sample")
	ErrInvalidLevel = errors.New("reservoir: invalid level")
)

type Book struct {
	mu        sync.RWMutex
	damID     string
	bays      map[model.BayID]*bayAgg
	mode      model.PlantMode
	setpointM float64
	staleAfter time.Duration
}

type bayAgg struct {
	id        model.BayID
	setpointM float64
	sensors   map[model.SensorID]model.CurrentSample
	updatedAt time.Time
}

func NewBook(damID string, bayIDs []model.BayID, setpointM float64, staleAfter time.Duration) *Book {
	b := &Book{
		damID: damID, bays: make(map[model.BayID]*bayAgg), mode: model.PlantModeStandby,
		setpointM: setpointM, staleAfter: staleAfter,
	}
	for _, id := range bayIDs {
		b.bays[id] = &bayAgg{id: id, setpointM: setpointM, sensors: make(map[model.SensorID]model.CurrentSample)}
	}
	return b
}

func (b *Book) UpdateSensor(sample model.CurrentSample) error {
	if sample.Meters <= 0 || sample.Meters > 400 {
		return fmt.Errorf("reservoir ingest: %w", ErrInvalidLevel)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	agg, ok := b.bays[sample.BayID]
	if !ok {
		return fmt.Errorf("reservoir ingest: %w", ErrUnknownBay)
	}
	if !sample.At.IsZero() && time.Since(sample.At) > b.staleAfter {
		return fmt.Errorf("reservoir ingest: %w", ErrStaleSample)
	}
	agg.sensors[sample.SensorID] = sample
	agg.updatedAt = sample.At
	return nil
}

func (b *Book) AllBays() map[model.BayID]model.BayCurrent {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make(map[model.BayID]model.BayCurrent, len(b.bays))
	for id, agg := range b.bays {
		out[id] = agg.aggregate()
	}
	return out
}

func (b *Book) Mode() model.PlantMode {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.mode
}

func (b *Book) SetMode(m model.PlantMode) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.mode = m
}

func (b *Book) Balanced(deadbandM float64) (bool, []model.BayID) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	var bad []model.BayID
	for id, agg := range b.bays {
		bl := agg.aggregate()
		if !model.WithinDeadband(bl, deadbandM) {
			bad = append(bad, id)
		}
	}
	return len(bad) == 0, bad
}

func (a *bayAgg) aggregate() model.BayCurrent {
	if len(a.sensors) == 0 {
		return model.BayCurrent{BayID: a.id, SetpointM: a.setpointM, UpdatedAt: a.updatedAt}
	}
	var sum, min, max float64
	min = math.MaxFloat64
	n := 0
	for _, s := range a.sensors {
		sum += s.Meters
		if s.Meters < min {
			min = s.Meters
		}
		if s.Meters > max {
			max = s.Meters
		}
		n++
	}
	return model.BayCurrent{
		BayID: a.id, MeanM: sum / float64(n), MinM: min, MaxM: max,
		SensorN: n, SetpointM: a.setpointM, UpdatedAt: a.updatedAt,
	}
}
