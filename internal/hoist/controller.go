// Package hoist provides hydraulic lift side-effect emission for radial gates.
package hoist

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lacsar712/damgate/internal/model"
)

var (
	ErrHoistOverrun   = errors.New("hoist: target overrun")
	ErrHoistCancelled = errors.New("hoist: operation cancelled")
	ErrHoistArming    = errors.New("hoist: arming failed")
)

// Emitter emits hoist side effects when the gate FSM permits.
type Emitter interface {
	Emit(ctx context.Context, cmd model.HoistCommand) error
}

// CountingEmitter records emissions for diagnostics.
type CountingEmitter struct {
	mu    sync.Mutex
	count int64
	last  model.HoistCommand
}

// NewCountingEmitter creates a hoist emitter.
func NewCountingEmitter(seed int64) *CountingEmitter {
	return &CountingEmitter{count: seed}
}

// Emit applies a hoist pulse when context is live.
func (e *CountingEmitter) Emit(ctx context.Context, cmd model.HoistCommand) error {
	select {
	case <-ctx.Done():
		return fmt.Errorf("hoist emit: %w", ctx.Err())
	default:
	}
	if cmd.TargetKN <= 0 {
		return fmt.Errorf("hoist emit: %w", ErrHoistArming)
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
func (e *CountingEmitter) LastCommand() model.HoistCommand {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.last
}

// Controller drives hoist lifecycle for discharge operations.
type Controller struct {
	mu      sync.Mutex
	emitter Emitter
	maxKN   float64
	maxRate float64
	phase   model.HoistPhase
	cycles  int64
	aborted atomic.Bool
}

// NewController builds a hoist controller.
func NewController(em Emitter, maxKN, maxRate float64) *Controller {
	return &Controller{emitter: em, maxKN: maxKN, maxRate: maxRate, phase: model.HoistIdle}
}

// Phase returns current hoist phase.
func (c *Controller) Phase() model.HoistPhase {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.phase
}

// Lift runs a hoist cycle respecting context cancellation.
func (c *Controller) Lift(ctx context.Context, cmd model.HoistCommand) (model.HoistResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if cmd.TargetKN > c.maxKN {
		c.phase = model.HoistAborted
		return model.HoistResult{
			OperationID: cmd.OperationID, Phase: model.HoistAborted,
			Message: "over max kn", CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hoist lift: %w", ErrHoistOverrun)
	}

	select {
	case <-ctx.Done():
		c.phase = model.HoistAborted
		return model.HoistResult{
			OperationID: cmd.OperationID, Phase: model.HoistAborted, Cancelled: true,
			Message: ctx.Err().Error(), CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hoist lift: %w", ErrHoistCancelled)
	default:
	}

	c.phase = model.HoistArming
	if c.emitter == nil {
		return model.HoistResult{
			OperationID: cmd.OperationID, Phase: model.HoistAborted,
			Message: "no emitter", CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hoist lift: %w", ErrHoistArming)
	}

	c.phase = model.HoistLifting
	if err := c.emitter.Emit(ctx, cmd); err != nil {
		c.phase = model.HoistAborted
		return model.HoistResult{
			OperationID: cmd.OperationID, Phase: model.HoistAborted,
			Message: err.Error(), CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hoist lift emit: %w", err)
	}

	c.phase = model.HoistHolding
	c.cycles++
	return model.HoistResult{
		OperationID: cmd.OperationID, Phase: model.HoistHolding,
		AppliedKN: cmd.TargetKN, Emitted: true, CompletedAt: time.Now().UTC(),
		Message: "ok",
	}, nil
}

// Abort forces aborted phase.
func (c *Controller) Abort() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.phase = model.HoistAborted
	c.aborted.Store(true)
}

// Idle resets to idle.
func (c *Controller) Idle() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.phase = model.HoistIdle
	c.aborted.Store(false)
}

// Cycles returns successful lift count.
func (c *Controller) Cycles() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cycles
}
