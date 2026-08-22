package fsm_test

import (
	"context"
	"testing"

	"github.com/lacsar712/relayctl/internal/breaker/hoist"
	"github.com/lacsar712/relayctl/internal/fsm"
	"github.com/lacsar712/relayctl/internal/model"
)

func TestBreakerTransition(t *testing.T) {
	em := hoist.NewCountingEmitter(0)
	m := fsm.NewMachine(model.BreakerID("b1"), em)
	res, err := m.Transition(context.Background(), model.BreakerTransitionRequest{To: model.BreakerOpening})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Accepted {
		t.Fatalf("expected accepted: %+v", res)
	}
}
