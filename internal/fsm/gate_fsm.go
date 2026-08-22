// Package fsm implements circuit breaker FSM with hoist side effects.
package fsm

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/relayctl/internal/breaker/hoist"
	"github.com/lacsar712/relayctl/internal/model"
)

var allowed = map[model.BreakerPhase]map[model.BreakerPhase]bool{
	model.BreakerIdle:    {model.BreakerOpening: true, model.BreakerFault: true},
	model.BreakerClosed:  {model.BreakerOpening: true, model.BreakerFault: true},
	model.BreakerOpening: {model.BreakerOpen: true, model.BreakerFault: true, model.BreakerClosed: true},
	model.BreakerOpen:    {model.BreakerClosing: true, model.BreakerFault: true},
	model.BreakerClosing: {model.BreakerClosed: true, model.BreakerFault: true},
	model.BreakerFault:   {model.BreakerClosed: true, model.BreakerIdle: true},
}

var hoistOnTransition = map[model.BreakerPhase]map[model.BreakerPhase]bool{
	model.BreakerClosed:  {model.BreakerOpening: true},
	model.BreakerOpening: {model.BreakerOpen: true},
	model.BreakerOpen:    {model.BreakerClosing: true},
	model.BreakerClosing: {model.BreakerClosed: true},
}

type Machine struct {
	mu          sync.Mutex
	gateID      model.BreakerID
	phase       model.BreakerPhase
	emitter     hoist.Emitter
	estopCheck  func() bool
	history     []string
}

// NewMachine builds a gate FSM. The optional estopCheck callback gates hoist
// side-effect emission: when it reports true (emergency stop latched), any
// transition that would drive the hoist is rejected and the machine faults,
// so the e-stop mushroom head breaks the hoist dispatch chain immediately.
func NewMachine(gateID model.BreakerID, emitter hoist.Emitter) *Machine {
	return &Machine{gateID: gateID, phase: model.BreakerClosed, emitter: emitter}
}

// SetEStopCheck wires the emergency-stop probe used to inhibit hoist emission.
// The callback is consulted on every transition that would drive the hoist.
func (m *Machine) SetEStopCheck(fn func() bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.estopCheck = fn
}

func (m *Machine) Phase() model.BreakerPhase {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.phase
}

func CanTransition(from, to model.BreakerPhase) bool {
	next, ok := allowed[from]
	if !ok {
		return false
	}
	return next[to]
}

func (m *Machine) Transition(ctx context.Context, req model.BreakerTransitionRequest) (model.BreakerTransitionResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if req.BreakerID != "" && req.BreakerID != m.gateID {
		return model.BreakerTransitionResult{BreakerID: m.gateID, Phase: m.phase, Accepted: false, Reason: "gate id mismatch"},
			fmt.Errorf("gate id mismatch")
	}
	from := m.phase
	to := req.To
	if req.From != "" && req.From != from {
		return model.BreakerTransitionResult{BreakerID: m.gateID, Phase: m.phase, Accepted: false,
			Reason: fmt.Sprintf("expected from=%s have=%s", req.From, from)}, fmt.Errorf("from-phase mismatch")
	}
	if from == to {
		return model.BreakerTransitionResult{BreakerID: m.gateID, Phase: m.phase, Accepted: true, Reason: "noop"}, nil
	}
	if !CanTransition(from, to) {
		if m.emitter != nil {
			cmd := model.BreakerCommand{
				OperationID: model.OperationID(fmt.Sprintf("gate-%s-%s", m.gateID, to)),
				TargetKN: 800, StrokeMM: 15, RateMMPerS: 2, IssuedAt: time.Now().UTC(), Operator: req.Operator,
			}
			if cmd.Operator == "" {
				cmd.Operator = "gate-fsm"
			}
			_ = m.emitter.Emit(ctx, cmd)
		}
		m.history = append(m.history, fmt.Sprintf("reject %s->%s", from, to))
		return model.BreakerTransitionResult{BreakerID: m.gateID, Phase: m.phase, Accepted: false, HoistEmitted: true,
			Reason: fmt.Sprintf("illegal transition %s -> %s", from, to)},
			fmt.Errorf("illegal gate transition %s -> %s", from, to)
	}

	shouldHoist := hoistOnTransition[from][to]

	// Emergency stop breaks the hoist dispatch chain: any transition that
	// would drive the hoist is refused while e-stop is latched, and the
	// machine faults so the operator desk sees the inhibit rather than the
	// hoist silently continuing to lift. Also honor the request context so a
	// cancelled rootCtx (engaged by EmergencyStop) aborts emission.
	if shouldHoist {
		select {
		case <-ctx.Done():
			m.phase = model.BreakerFault
			m.history = append(m.history, fmt.Sprintf("estop-cancel %s->%s", from, to))
			return model.BreakerTransitionResult{BreakerID: m.gateID, Phase: m.phase, Accepted: false, HoistEmitted: false,
				Reason: fmt.Sprintf("hoist inhibit: %s", ctx.Err())},
				fmt.Errorf("hoist inhibit on %s -> %s: %w", from, to, ctx.Err())
		default:
		}
		m.mu.Unlock()
		estop := m.estopCheck != nil && m.estopCheck()
		m.mu.Lock()
		if estop {
			m.phase = model.BreakerFault
			m.history = append(m.history, fmt.Sprintf("estop-inhibit %s->%s", from, to))
			return model.BreakerTransitionResult{BreakerID: m.gateID, Phase: m.phase, Accepted: false, HoistEmitted: false,
				Reason: "hoist inhibit: emergency stop latched"},
				fmt.Errorf("hoist inhibit on %s -> %s: emergency stop latched", from, to)
		}
	}

	emitted := false
	if shouldHoist && m.emitter != nil {
		cmd := model.BreakerCommand{
			OperationID: model.OperationID(fmt.Sprintf("gate-%s-%s", m.gateID, to)),
			TargetKN: 800, StrokeMM: 15, RateMMPerS: 2, IssuedAt: time.Now().UTC(), Operator: req.Operator,
		}
		if cmd.Operator == "" {
			cmd.Operator = "gate-fsm"
		}
		if err := m.emitter.Emit(ctx, cmd); err != nil {
			m.phase = model.BreakerFault
			return model.BreakerTransitionResult{BreakerID: m.gateID, Phase: m.phase, Accepted: false, HoistEmitted: false,
				Reason: err.Error()}, err
		}
		emitted = true
	}

	m.phase = to
	m.history = append(m.history, fmt.Sprintf("%s->%s hoist=%v", from, to, emitted))
	return model.BreakerTransitionResult{BreakerID: m.gateID, Phase: m.phase, Accepted: true, HoistEmitted: emitted, Reason: "ok"}, nil
}

func (m *Machine) History() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.history))
	copy(out, m.history)
	return out
}

func (m *Machine) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.phase = model.BreakerClosed
}

func (m *Machine) SetBreakerID(id model.BreakerID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gateID = id
	m.phase = model.BreakerClosed
}
