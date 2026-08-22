// Package hoist provides hydraulic lift side-effect emission for circuit breakers.
package hoist

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lacsar712/relayctl/internal/model"
)

var (
	ErrHoistOverrun   = errors.New("hoist: target overrun")
	ErrHoistCancelled = errors.New("hoist: operation cancelled")
	ErrDriverArming    = errors.New("hoist: arming failed")
)

// Emitter emits hoist side effects when the gate FSM permits.
type Emitter interface {
	Emit(ctx context.Context, cmd model.BreakerCommand) error
}

// CountingEmitter records emissions for diagnostics.
type CountingEmitter struct {
	mu     sync.Mutex
	count  int64
	last   model.BreakerCommand
	estop  atomic.Bool
}

// NewCountingEmitter creates a hoist emitter.
func NewCountingEmitter(seed int64) *CountingEmitter {
	return &CountingEmitter{count: seed}
}

// LatchEStop latches the emergency-stop flag so subsequent Emit calls are
// refused regardless of context. ClearEStop releases the latch.
func (e *CountingEmitter) LatchEStop() { e.estop.Store(true) }
func (e *CountingEmitter) ClearEStop() { e.estop.Store(false) }
func (e *CountingEmitter) EStopLatched() bool { return e.estop.Load() }

// Emit applies a hoist pulse when context is live and e-stop is not latched.
func (e *CountingEmitter) Emit(ctx context.Context, cmd model.BreakerCommand) error {
	if e.estop.Load() {
		return fmt.Errorf("hoist emit: %w", ErrHoistCancelled)
	}
	select {
	case <-ctx.Done():
		return fmt.Errorf("hoist emit: %w", ctx.Err())
	default:
	}
	if cmd.TargetKN <= 0 {
		return fmt.Errorf("hoist emit: %w", ErrDriverArming)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.count++
	e.last = cmd
	return nil
}

// Count returns emission count.
func (e *CountingEmitter) Count() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.count
}

// LastCommand returns the most recent command copy.
func (e *CountingEmitter) LastCommand() model.BreakerCommand {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.last
}

// Controller drives hoist lifecycle for trip operations.
type Controller struct {
	mu      sync.Mutex
	emitter Emitter
	maxKN   float64
	maxRate float64
	phase   model.DriverPhase
	cycles  int64
	aborted atomic.Bool
}

// NewController builds a hoist controller.
func NewController(em Emitter, maxKN, maxRate float64) *Controller {
	return &Controller{emitter: em, maxKN: maxKN, maxRate: maxRate, phase: model.DriverIdle}
}

// Phase returns current hoist phase.
func (c *Controller) Phase() model.DriverPhase {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.phase
}

// Lift runs a hoist cycle respecting context cancellation and the abort latch.
func (c *Controller) Lift(ctx context.Context, cmd model.BreakerCommand) (model.BreakerResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.aborted.Load() {
		c.phase = model.DriverAborted
		return model.BreakerResult{
			OperationID: cmd.OperationID, Phase: model.DriverAborted, Cancelled: true,
			Message: "hoist aborted (emergency stop)", CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hoist lift: %w", ErrHoistCancelled)
	}

	if cmd.TargetKN > c.maxKN {
		c.phase = model.DriverAborted
		return model.BreakerResult{
			OperationID: cmd.OperationID, Phase: model.DriverAborted,
			Message: "over max kn", CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hoist lift: %w", ErrHoistOverrun)
	}

	select {
	case <-ctx.Done():
		c.phase = model.DriverAborted
		return model.BreakerResult{
			OperationID: cmd.OperationID, Phase: model.DriverAborted, Cancelled: true,
			Message: ctx.Err().Error(), CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hoist lift: %w", ErrHoistCancelled)
	default:
	}

	c.phase = model.DriverArming
	if c.emitter == nil {
		return model.BreakerResult{
			OperationID: cmd.OperationID, Phase: model.DriverAborted,
			Message: "no emitter", CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hoist lift: %w", ErrDriverArming)
	}

	c.phase = model.DriverClosing
	if err := c.emitter.Emit(ctx, cmd); err != nil {
		c.phase = model.DriverAborted
		return model.BreakerResult{
			OperationID: cmd.OperationID, Phase: model.DriverAborted,
			Message: err.Error(), CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hoist lift emit: %w", err)
	}

	c.phase = model.DriverOpening
	c.cycles++
	return model.BreakerResult{
		OperationID: cmd.OperationID, Phase: model.DriverOpening,
		AppliedKN: cmd.TargetKN, Emitted: true, CompletedAt: time.Now().UTC(),
		Message: "ok",
	}, nil
}

// Abort forces aborted phase and latches e-stop on the underlying emitter so
// both dispatch paths (Coordinator.Lift and FSM-driven Emit) are broken at the
// emission boundary rather than only at the controller.
func (c *Controller) Abort() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.phase = model.DriverAborted
	c.aborted.Store(true)
	if ce, ok := c.emitter.(*CountingEmitter); ok {
		ce.LatchEStop()
	}
}

// Idle resets to idle and releases the e-stop latch on the emitter.
func (c *Controller) Idle() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.phase = model.DriverIdle
	c.aborted.Store(false)
	if ce, ok := c.emitter.(*CountingEmitter); ok {
		ce.ClearEStop()
	}
}

// Cycles returns successful lift count.
func (c *Controller) Cycles() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cycles
}
