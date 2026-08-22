// Package telemetry buffers spillway time-series points for dashboards.
package telemetry

import (
	"sync"
	"time"

	"github.com/lacsar712/damgate/internal/model"
)

type Buffer struct {
	mu   sync.Mutex
	buf  []model.TelemetryPoint
	cap  int
	head int
	size int
	seq  uint64
}

func NewBuffer(capacity int) *Buffer {
	if capacity < 8 {
		capacity = 8
	}
	return &Buffer{buf: make([]model.TelemetryPoint, capacity), cap: capacity}
}

func (b *Buffer) Record(metric string, value float64, tags map[string]string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	tagCopy := make(map[string]string, len(tags))
	for k, v := range tags {
		tagCopy[k] = v
	}
	p := model.TelemetryPoint{Metric: metric, Value: value, Tags: tagCopy, At: time.Now().UTC()}
	b.buf[b.head] = p
	b.head = (b.head + 1) % b.cap
	if b.size < b.cap {
		b.size++
	}
	b.seq++
}

func (b *Buffer) Recent(n int) []model.TelemetryPoint {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n <= 0 || b.size == 0 {
		return nil
	}
	if n > b.size {
		n = b.size
	}
	out := make([]model.TelemetryPoint, 0, n)
	start := (b.head - n + b.cap) % b.cap
	for i := 0; i < n; i++ {
		out = append(out, b.buf[(start+i)%b.cap])
	}
	return out
}

func (b *Buffer) Seq() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.seq
}

func (b *Buffer) RecordReservoir(snap model.ReservoirSnapshot) {
	for id, bay := range snap.Bays {
		tags := map[string]string{"bay": string(id)}
		b.Record("reservoir.mean_m", bay.MeanM, tags)
		b.Record("reservoir.setpoint_m", bay.SetpointM, tags)
		b.Record("reservoir.error_m", model.BalanceErrorM(bay), tags)
	}
}

func (b *Buffer) RecordDischarge(res model.HoistResult) {
	v := 0.0
	if res.Emitted {
		v = 1
	}
	tags := map[string]string{"operation": string(res.OperationID)}
	b.Record("hoist.emitted", v, tags)
	b.Record("hoist.applied_kn", res.AppliedKN, tags)
	c := 0.0
	if res.Cancelled {
		c = 1
	}
	b.Record("hoist.cancelled", c, tags)
}

func (b *Buffer) Stats() (size, capacity int, seq uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.size, b.cap, b.seq
}
