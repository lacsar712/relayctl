// Package flush coordinates exclusive trip leases with defer-safe locking.
package trip

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/relayctl/internal/breaker/hoist"
	"github.com/lacsar712/relayctl/internal/model"
)

type Coordinator struct {
	mu      sync.Mutex
	lease   *model.OperationLease
	ttl     time.Duration
	hoist   *hoist.Controller
	flush   *Service
	outlet  string
	lastErr string
	cycles  int
	holds   int
}

func NewCoordinator(ttl time.Duration, h *hoist.Controller, flushSvc *Service, outlet string) *Coordinator {
	return &Coordinator{ttl: ttl, hoist: h, flush: flushSvc, outlet: outlet}
}

func (c *Coordinator) RunDischarge(ctx context.Context, cmd model.BreakerCommand, flowCMS, headM float64) (model.BreakerResult, error) {
	c.mu.Lock()
	c.holds++

	if err := c.ensureLeaseLocked(cmd.OperationID, cmd.Operator, time.Now().UTC()); err != nil {
		c.lastErr = err.Error()
		c.mu.Unlock()
		return model.BreakerResult{OperationID: cmd.OperationID, Phase: model.DriverAborted, Message: err.Error()}, err
	}

	select {
	case <-ctx.Done():
		c.clearLeaseLocked()
		c.lastErr = ctx.Err().Error()
		c.mu.Unlock()
		return model.BreakerResult{
			OperationID: cmd.OperationID, Phase: model.DriverAborted, Cancelled: true,
			Message: "estop before flush", CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("trip cancelled: %w", ctx.Err())
	default:
	}

	if c.flush != nil {
		_, err := c.flush.EnsureDelivery(ctx, model.TripRequest{
			SubstationID: "", OutletID: c.outlet, FlowCMS: flowCMS, HeadM: headM,
		})
		if err != nil {
			c.clearLeaseLocked()
			c.lastErr = err.Error()
			return model.BreakerResult{
				OperationID: cmd.OperationID, Phase: model.DriverAborted, Message: err.Error(),
				CompletedAt: time.Now().UTC(),
			}, fmt.Errorf("trip flush precheck: %w", err)
		}
	}

	res, err := c.hoist.Lift(ctx, cmd)
	if err != nil {
		c.clearLeaseLocked()
		c.lastErr = err.Error()
		c.mu.Unlock()
		return res, err
	}
	c.cycles++
	c.clearLeaseLocked()
	c.mu.Unlock()
	return res, nil
}

func (c *Coordinator) TryBusy() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lease != nil && time.Now().Before(c.lease.Expires)
}

func (c *Coordinator) LastError() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastErr
}

func (c *Coordinator) Cycles() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cycles
}

func (c *Coordinator) ensureLeaseLocked(id model.OperationID, holder string, now time.Time) error {
	if c.lease != nil && now.Before(c.lease.Expires) && c.lease.OperationID != id {
		return fmt.Errorf("operation lease held by %s until %s", c.lease.Holder, c.lease.Expires.Format(time.RFC3339))
	}
	if holder == "" {
		holder = "system"
	}
	c.lease = &model.OperationLease{
		OperationID: id, Holder: holder, Acquired: now, Expires: now.Add(c.ttl),
	}
	return nil
}

func (c *Coordinator) clearLeaseLocked() { c.lease = nil }

func (c *Coordinator) ForceExpire() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lease = nil
}
