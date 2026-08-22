package protection

import "github.com/lacsar712/relayctl/internal/interlock"

type Relay struct{ gates *interlock.Gates }

func NewRelay(g *interlock.Gates) *Relay { return &Relay{gates: g} }

func (r *Relay) Ready() bool { return r.gates != nil && !r.gates.EStop() }
