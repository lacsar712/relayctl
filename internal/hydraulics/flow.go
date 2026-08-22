// Package hydraulics computes spillway flow and pressure envelopes.
package hydraulics

import (
	"errors"
	"fmt"
	"math"

	"github.com/lacsar712/damgate/internal/model"
)

var (
	ErrFlowExceeded  = errors.New("hydraulics: flow exceeded")
	ErrHeadViolation = errors.New("hydraulics: head violation")
	ErrPressureLow   = errors.New("hydraulics: pressure too low")
)

type Envelope struct {
	MaxCMS   float64
	MinHeadM float64
	MaxHeadM float64
}

func ValidateDischarge(flowCMS, maxCMS float64) error {
	if flowCMS > maxCMS {
		return fmt.Errorf("hydraulics validate: %w", ErrFlowExceeded)
	}
	return nil
}

func ValidateHead(headM float64, env Envelope) error {
	if headM < env.MinHeadM || headM > env.MaxHeadM {
		return fmt.Errorf("hydraulics validate head %.2f: %w", headM, ErrHeadViolation)
	}
	return nil
}

func CrestPressureKPa(headM, tailM float64) (float64, error) {
	delta := headM - tailM
	if delta < 0 {
		return 0, fmt.Errorf("hydraulics crest pressure: %w", ErrPressureLow)
	}
	return 9.81 * delta, nil
}

func CombineBayFlows(readings []model.SpillwayReading) float64 {
	var sum float64
	for _, r := range readings {
		sum += r.FlowCMS
	}
	return sum
}

func RatingCurve(headM, widthM, coef float64) float64 {
	if headM <= 0 {
		return 0
	}
	return coef * widthM * math.Pow(headM, 1.5)
}

func Classify(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrFlowExceeded) {
		return "flow_exceeded"
	}
	if errors.Is(err, ErrHeadViolation) {
		return "head_violation"
	}
	if errors.Is(err, ErrPressureLow) {
		return "pressure_low"
	}
	return "unknown"
}
