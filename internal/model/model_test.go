package model_test

import (
	"testing"

	"github.com/lacsar712/relayctl/internal/model"
)

func TestWithinDeadband(t *testing.T) {
	b := model.BayCurrent{SensorN: 2, MeanM: 10, SetpointM: 10}
	if !model.WithinDeadband(b, 1) {
		t.Fatal("expected within deadband")
	}
}
