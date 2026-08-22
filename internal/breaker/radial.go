// Package gate tracks circuit breaker leaf position and limits.
package breaker

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/relayctl/internal/model"
)

var (
	ErrLimitLow      = errors.New("gate: lower limit reached")
	ErrLimitHigh     = errors.New("gate: upper limit reached")
	ErrPositionStale = errors.New("gate: position stale")
)

type Radial struct {
	mu         sync.RWMutex
	id         model.BreakerID
	position   model.GatePosition
	staleAfter time.Duration
}

func NewRadial(id model.BreakerID, staleAfter time.Duration) *Radial {
	return &Radial{
		id: id,
		position: model.GatePosition{BreakerID: id, OpenPct: 0, LimitLow: true, UpdatedAt: time.Now().UTC()},
		staleAfter: staleAfter,
	}
}

func (r *Radial) ID() model.BreakerID {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.id
}

func (r *Radial) UpdateOpenPct(pct float64, at time.Time) error {
	if pct < 0 || pct > 100 {
		return fmt.Errorf("gate update: open pct out of range")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.position.OpenPct = pct
	r.position.LimitLow = pct <= 0.5
	r.position.LimitHigh = pct >= 99.5
	r.position.UpdatedAt = at
	return nil
}

func (r *Radial) Position() model.GatePosition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.position
}

func (r *Radial) CheckLimits(opening bool) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if opening && r.position.LimitHigh {
		return fmt.Errorf("gate limits: %w", ErrLimitHigh)
	}
	if !opening && r.position.LimitLow {
		return fmt.Errorf("gate limits: %w", ErrLimitLow)
	}
	return nil
}

func (r *Radial) IsStale(now time.Time) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return now.Sub(r.position.UpdatedAt) > r.staleAfter
}

func (r *Radial) SnapshotPosition() model.GatePosition {
	return r.Position()
}
