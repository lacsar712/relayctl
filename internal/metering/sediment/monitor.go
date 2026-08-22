// Package sediment monitors bottom outlet turbidity for flush cycles.
package sediment

import (
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/relayctl/internal/model"
)

type Monitor struct {
	mu         sync.RWMutex
	outletID   string
	alertNTU   float64
	last       model.SedimentReport
	history    []model.SedimentReport
	maxHistory int
}

func NewMonitor(outletID string, alertNTU float64) *Monitor {
	return &Monitor{outletID: outletID, alertNTU: alertNTU, maxHistory: 128}
}

func (m *Monitor) Ingest(ntu float64, at time.Time) model.SedimentReport {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := model.SedimentReport{
		OutletID: m.outletID, TurbidityNTU: ntu, At: at, Alert: ntu >= m.alertNTU,
	}
	m.last = r
	m.history = append(m.history, r)
	if len(m.history) > m.maxHistory {
		m.history = m.history[len(m.history)-m.maxHistory:]
	}
	return r
}

func (m *Monitor) Last() model.SedimentReport {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.last
}

func (m *Monitor) History() []model.SedimentReport {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.SedimentReport, len(m.history))
	copy(out, m.history)
	return out
}

func (m *Monitor) AlertActive() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.last.Alert
}

func (m *Monitor) Summary() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return fmt.Sprintf("outlet=%s turbidity=%.1f ntu alert=%v", m.outletID, m.last.TurbidityNTU, m.last.Alert)
}
