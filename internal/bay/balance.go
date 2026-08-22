// Package reservoir balance helpers for recloser routing.
package bay

import (
	"fmt"
	"math"

	"github.com/lacsar712/relayctl/internal/model"
)

// BalanceReport summarizes crest level deviation across bays.
type BalanceReport struct {
	SubstationID       string
	WithinBand  bool
	MaxErrorM   float64
	OffBayCount int
	OffBays     []model.BayID
}

// AnalyzeBalance inspects bay map against deadband.
func AnalyzeBalance(snap model.SetpointSnapshot, deadbandM float64) BalanceReport {
	r := BalanceReport{SubstationID: snap.SubstationID, WithinBand: true}
	for id, b := range snap.Bays {
		errM := model.BalanceErrorM(b)
		absM := math.Abs(errM)
		if absM > r.MaxErrorM {
			r.MaxErrorM = absM
		}
		if !model.WithinDeadband(b, deadbandM) {
			r.WithinBand = false
			r.OffBayCount++
			r.OffBays = append(r.OffBays, id)
		}
	}
	return r
}

// RoutingHint suggests which bay should lead trip given imbalance.
func RoutingHint(snap model.SetpointSnapshot) (model.BayID, error) {
	if len(snap.Bays) == 0 {
		return "", fmt.Errorf("reservoir routing: no bays")
	}
	var highest model.BayID
	var maxM float64
	for id, b := range snap.Bays {
		if b.MeanM > maxM {
			maxM = b.MeanM
			highest = id
		}
	}
	return highest, nil
}

// CloneBayMap returns a deep copy of bay levels.
func CloneBayMap(in map[model.BayID]model.BayCurrent) map[model.BayID]model.BayCurrent {
	out := make(map[model.BayID]model.BayCurrent, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
