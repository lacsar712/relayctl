// Package spillway models crest weir discharge channels.
package spillway

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/lacsar712/damgate/internal/model"
)

var (
	ErrChannelClosed = errors.New("spillway: channel closed")
	ErrHeadTooLow    = errors.New("spillway: head too low")
)

type Channel struct {
	mu        sync.RWMutex
	bayID     model.BayID
	openPct   float64
	crestM    float64
	maxCMS    float64
	lastFlow  model.SpillwayReading
}

func NewChannel(bay model.BayID, crestM, maxCMS float64) *Channel {
	return &Channel{bayID: bay, crestM: crestM, maxCMS: maxCMS}
}

func (c *Channel) SetOpenPct(pct float64) error {
	if pct < 0 || pct > 100 {
		return fmt.Errorf("spillway channel: invalid open pct")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.openPct = pct
	return nil
}

// ApplyOpenSequence raises open percentage in ordered steps, honoring cancel between steps.
func (c *Channel) ApplyOpenSequence(ctx context.Context, steps []float64) error {
	if len(steps) == 0 {
		return fmt.Errorf("spillway channel: empty open sequence")
	}
	for i, pct := range steps {
		if i > 0 {
			select {
			case <-ctx.Done():
				return fmt.Errorf("spillway open sequence cancelled at step %d: %w", i, ctx.Err())
			default:
			}
		}
		if err := c.SetOpenPct(pct); err != nil {
			return err
		}
	}
	return nil
}

func (c *Channel) OpenPct() float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.openPct
}

func (c *Channel) EstimateFlow(headM float64, at time.Time) (model.SpillwayReading, error) {
	if headM <= 0 {
		return model.SpillwayReading{}, fmt.Errorf("spillway estimate: %w", ErrHeadTooLow)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.openPct <= 0 {
		return model.SpillwayReading{}, fmt.Errorf("spillway estimate: %w", ErrChannelClosed)
	}
	// Broad-crested weir approximation (m^3/s)
	coef := 1.84 * (c.openPct / 100.0)
	flow := coef * c.bayWidth() * math.Pow(headM, 1.5)
	if flow > c.maxCMS {
		flow = c.maxCMS
	}
	reading := model.SpillwayReading{BayID: c.bayID, FlowCMS: flow, HeadM: headM, At: at}
	c.lastFlow = reading
	return reading, nil
}

func (c *Channel) bayWidth() float64 { return 12.0 }

func (c *Channel) LastReading() model.SpillwayReading {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lastFlow
}

func (c *Channel) SnapshotReading() model.SpillwayReading {
	return c.LastReading()
}
