package app

import (
	"fmt"
	"time"

	"github.com/lacsar712/damgate/internal/gate"
	"github.com/lacsar712/damgate/internal/hydraulics"
	"github.com/lacsar712/damgate/internal/journal"
)

type AuxPlant struct {
	Registry *gate.BayRegistry
	Pressure *hydraulics.PressureBank
	Journal  *journal.Writer
}

func InitAux(damID, journalPath string) (*AuxPlant, error) {
	reg := gate.NewBayRegistry()
	pb := hydraulics.NewPressureBank()
	_ = pb.SetPort("servo-a", 2000, time.Now().UTC())
	_ = pb.SetPort("servo-b", 1980, time.Now().UTC())
	var jw *journal.Writer
	var err error
	if journalPath != "" {
		jw, err = journal.Open(journalPath, damID, 128)
		if err != nil {
			return nil, err
		}
	}
	return &AuxPlant{Registry: reg, Pressure: pb, Journal: jw}, nil
}

func CloseAux(a *AuxPlant) error {
	if a == nil || a.Journal == nil {
		return nil
	}
	return a.Journal.Close()
}

func (a *AuxPlant) ConditionSpillway() error {
	if !a.Pressure.ServoReady(1500) {
		return fmt.Errorf("radial gate servo: %w", hydraulics.ErrPressureLow)
	}
	return nil
}

// EnsureServoPressure checks servo readiness and preserves ErrPressureLow for recovery.
func (a *AuxPlant) EnsureServoPressure(minKPa float64) error {
	if a == nil || a.Pressure == nil {
		return fmt.Errorf("aux pressure bank missing")
	}
	if !a.Pressure.ServoReady(minKPa) {
		return fmt.Errorf("aux servo pressure: %w", hydraulics.ErrPressureLow)
	}
	return nil
}

func (a *AuxPlant) RegisterGate(r *gate.Radial) {
	a.Registry.Register(r)
}
