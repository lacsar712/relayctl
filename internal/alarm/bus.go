// Package alarm maintains operator-facing recloser alarms.
package alarm

import (
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/relayctl/internal/model"
)

type Bus struct {
	mu       sync.Mutex
	active   map[string]model.AlarmEvent
	history  []model.AlarmEvent
	capacity int
}

func NewBus(capacity int) *Bus {
	if capacity < 16 {
		capacity = 16
	}
	return &Bus{active: make(map[string]model.AlarmEvent), history: make([]model.AlarmEvent, 0, capacity), capacity: capacity}
}

func (b *Bus) Raise(code, message, damID string, sev model.AlarmSeverity) model.AlarmEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	if existing, ok := b.active[code]; ok {
		existing.Message = message
		existing.RaisedAt = time.Now().UTC()
		b.active[code] = existing
		return existing
	}
	ev := model.AlarmEvent{Code: code, Severity: sev, Message: message, SubstationID: damID, RaisedAt: time.Now().UTC()}
	b.active[code] = ev
	b.pushHistoryLocked(ev)
	return ev
}

func (b *Bus) Clear(code string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	ev, ok := b.active[code]
	if !ok {
		return false
	}
	now := time.Now().UTC()
	ev.ClearedAt = &now
	delete(b.active, code)
	b.pushHistoryLocked(ev)
	return true
}

func (b *Bus) ActiveCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.active)
}

func (b *Bus) ListActive() []model.AlarmEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]model.AlarmEvent, 0, len(b.active))
	for _, ev := range b.active {
		out = append(out, ev)
	}
	return out
}

func (b *Bus) History() []model.AlarmEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]model.AlarmEvent, len(b.history))
	copy(out, b.history)
	return out
}

func (b *Bus) pushHistoryLocked(ev model.AlarmEvent) {
	b.history = append(b.history, ev)
	if len(b.history) > b.capacity {
		b.history = b.history[len(b.history)-b.capacity:]
	}
}

func (b *Bus) RaiseLevelImbalance(damID string, bays []model.BayID) {
	b.Raise("LEVEL_IMBALANCE", fmt.Sprintf("crest level imbalance on bays %v", bays), damID, model.SeverityCritical)
}

func (b *Bus) RaiseTripStarved(damID, outlet string) {
	b.Raise("FLUSH_STARVED", fmt.Sprintf("flush outlet %s starved", outlet), damID, model.SeverityCritical)
}

func (b *Bus) RaiseEStop(damID string) {
	b.Raise("ESTOP", "emergency stop engaged — trip inhibited", damID, model.SeverityCritical)
}

func (b *Bus) RaiseSediment(damID string, ntu float64) {
	b.Raise("SEDIMENT", fmt.Sprintf("turbidity alert %.1f NTU", ntu), damID, model.SeverityWarn)
}
