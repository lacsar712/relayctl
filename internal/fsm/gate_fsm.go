// Package fsm implements radial gate FSM with hoist side effects.
package fsm

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/damgate/internal/hoist"
	"github.com/lacsar712/damgate/internal/model"
)

var allowed = map[model.GatePhase]map[model.GatePhase]bool{
	model.GateIdle:    {model.GateOpening: true, model.GateFault: true},
	model.GateClosed:  {model.GateOpening: true, model.GateFault: true},
	model.GateOpening: {model.GateOpen: true, model.GateFault: true, model.GateClosed: true},
	model.GateOpen:    {model.GateClosing: true, model.GateFault: true},
	model.GateClosing: {model.GateClosed: true, model.GateFault: true},
	model.GateFault:   {model.GateClosed: true, model.GateIdle: true},
}

var hoistOnTransition = map[model.GatePhase]map[model.GatePhase]bool{
	model.GateClosed:  {model.GateOpening: true},
	model.GateOpening: {model.GateOpen: true},
	model.GateOpen:    {model.GateClosing: true},
	model.GateClosing: {model.GateClosed: true},
}

type Machine struct {
	mu      sync.Mutex
	gateID  model.GateID
	phase   model.GatePhase
	emitter hoist.Emitter
	history []string
}

func NewMachine(gateID model.GateID, emitter hoist.Emitter) *Machine {
	return &Machine{gateID: gateID, phase: model.GateClosed, emitter: emitter}
}

func (m *Machine) Phase() model.GatePhase {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.phase
}

func CanTransition(from, to model.GatePhase) bool {
	next, ok := allowed[from]
	if !ok {
		return false
	}
	return next[to]
}

func (m *Machine) Transition(ctx context.Context, req model.GateTransitionRequest) (model.GateTransitionResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if req.GateID != "" && req.GateID != m.gateID {
		return model.GateTransitionResult{GateID: m.gateID, Phase: m.phase, Accepted: false, Reason: "gate id mismatch"},
			fmt.Errorf("gate id mismatch")
	}
	from := m.phase
	to := req.To
	if req.From != "" && req.From != from {
		return model.GateTransitionResult{GateID: m.gateID, Phase: m.phase, Accepted: false,
			Reason: fmt.Sprintf("expected from=%s have=%s", req.From, from)}, fmt.Errorf("from-phase mismatch")
	}
	if from == to {
		return model.GateTransitionResult{GateID: m.gateID, Phase: m.phase, Accepted: true, Reason: "noop"}, nil
	}
	if !CanTransition(from, to) {
		m.history = append(m.history, fmt.Sprintf("reject %s->%s", from, to))
		return model.GateTransitionResult{GateID: m.gateID, Phase: m.phase, Accepted: false, HoistEmitted: false,
			Reason: fmt.Sprintf("illegal transition %s -> %s", from, to)},
			fmt.Errorf("illegal gate transition %s -> %s", from, to)
	}

	shouldHoist := hoistOnTransition[from][to]
	emitted := false
	if shouldHoist && m.emitter != nil {
		cmd := model.HoistCommand{
			OperationID: model.OperationID(fmt.Sprintf("gate-%s-%s", m.gateID, to)),
			TargetKN: 800, StrokeMM: 15, RateMMPerS: 2, IssuedAt: time.Now().UTC(), Operator: req.Operator,
		}
		if cmd.Operator == "" {
			cmd.Operator = "gate-fsm"
		}
		if err := m.emitter.Emit(context.Background(), cmd); err != nil {
			return model.GateTransitionResult{GateID: m.gateID, Phase: m.phase, Accepted: false, Reason: err.Error()}, err
		}
		emitted = true
	}

	m.phase = to
	m.history = append(m.history, fmt.Sprintf("%s->%s hoist=%v", from, to, emitted))
	return model.GateTransitionResult{GateID: m.gateID, Phase: m.phase, Accepted: true, HoistEmitted: emitted, Reason: "ok"}, nil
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
	m.phase = model.GateClosed
}

func (m *Machine) SetGateID(id model.GateID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gateID = id
	m.phase = model.GateClosed
}
