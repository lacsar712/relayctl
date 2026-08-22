// Package interlock evaluates pre-trip recloser safety gates.
package interlock

import (
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/relayctl/internal/model"
)

type Gates struct {
	mu            sync.RWMutex
	estop         bool
	trashRackClear bool
	servoReady    bool
	powerOK       bool
	flushOK       bool
	strict        bool
	lastEval      time.Time
	lastDecision  model.InterlockDecision
}

func NewGates(strict bool) *Gates {
	return &Gates{trashRackClear: true, servoReady: true, powerOK: true, flushOK: true, strict: strict}
}

func (g *Gates) SetEStop(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.estop = v
}

func (g *Gates) EStop() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.estop
}

func (g *Gates) SetTrashRackClear(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.trashRackClear = v
}

func (g *Gates) SetServoReady(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.servoReady = v
}

func (g *Gates) SetPowerOK(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.powerOK = v
}

func (g *Gates) SetTripOK(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.flushOK = v
}

func (g *Gates) Evaluate(snap model.SetpointSnapshot, deadbandM float64, flushHealthy bool) model.InterlockDecision {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lastEval = time.Now().UTC()
	d := model.InterlockDecision{Allowed: true, Code: "OK"}

	if g.estop {
		d.Allowed = false
		d.Code = "ESTOP"
		d.Reasons = append(d.Reasons, "emergency stop latched")
	}
	if !g.powerOK {
		d.Allowed = false
		d.Code = "POWER"
		d.Reasons = append(d.Reasons, "main hoist power not ready")
	}
	if !g.servoReady {
		d.Allowed = false
		d.Code = "SERVO"
		d.Reasons = append(d.Reasons, "circuit breaker servo not ready")
	}
	if g.strict && !g.trashRackClear {
		d.Allowed = false
		d.Code = "TRASH_RACK"
		d.Reasons = append(d.Reasons, "trash rack blocked")
	}
	if g.strict && !g.flushOK {
		d.Allowed = false
		d.Code = "FLUSH"
		d.Reasons = append(d.Reasons, "bottom outlet flush not ready")
	}
	if !flushHealthy {
		d.Allowed = false
		d.Code = "FLUSH_HEALTH"
		d.Reasons = append(d.Reasons, "flush circuit unhealthy")
	}
	if snap.Mode == model.PlantModeEStop {
		d.Allowed = false
		d.Code = "DAM_ESTOP"
		d.Reasons = append(d.Reasons, "dam mode estop")
	}
	for id, b := range snap.Bays {
		if b.SensorN == 0 {
			d.Allowed = false
			d.Code = "SENSOR"
			d.Reasons = append(d.Reasons, fmt.Sprintf("bay %s has no sensors", id))
			continue
		}
		if !model.WithinDeadband(b, deadbandM) {
			d.Allowed = false
			d.Code = "LEVEL"
			d.Reasons = append(d.Reasons, fmt.Sprintf("bay %s off setpoint by %.2fm", id, model.BalanceErrorM(b)))
		}
	}
	if len(snap.Bays) == 0 {
		d.Allowed = false
		d.Code = "EMPTY"
		d.Reasons = append(d.Reasons, "no reservoir bays available")
	}
	g.lastDecision = d
	return d
}

func (g *Gates) LastDecision() model.InterlockDecision {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.lastDecision
}

func (g *Gates) SnapshotGates() map[string]bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return map[string]bool{
		"estop": g.estop, "trashRackClear": g.trashRackClear, "servoReady": g.servoReady,
		"powerOK": g.powerOK, "flushOK": g.flushOK, "strict": g.strict,
	}
}
