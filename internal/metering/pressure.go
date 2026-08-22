// Package hydraulics pressure monitoring for circuit breaker servos.
package metering

import (
	"fmt"
	"sync"
	"time"
)

type PressureBank struct {
	mu      sync.RWMutex
	ports   map[string]float64
	updated map[string]time.Time
}

func NewPressureBank() *PressureBank {
	return &PressureBank{ports: make(map[string]float64), updated: make(map[string]time.Time)}
}

func (p *PressureBank) SetPort(name string, kPa float64, at time.Time) error {
	if kPa < 0 {
		return fmt.Errorf("hydraulics pressure: negative kPa")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ports[name] = kPa
	p.updated[name] = at
	return nil
}

func (p *PressureBank) Port(name string) (float64, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	v, ok := p.ports[name]
	return v, ok
}

func (p *PressureBank) Snapshot() map[string]float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make(map[string]float64, len(p.ports))
	for k, v := range p.ports {
		out[k] = v
	}
	return out
}

func (p *PressureBank) ServoReady(minKPa float64) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	v, ok := p.ports["servo-a"]
	if !ok {
		return false
	}
	return v >= minKPa
}
