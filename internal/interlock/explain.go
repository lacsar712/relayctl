// Package interlock explain helpers for operator desk.
package interlock

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lacsar712/damgate/internal/model"
	"github.com/lacsar712/damgate/internal/reservoir"
)

func Explain(decision model.InterlockDecision) string {
	if decision.Allowed {
		return "interlock permit granted"
	}
	if len(decision.Reasons) == 0 {
		return fmt.Sprintf("interlock denied: %s", decision.Code)
	}
	return fmt.Sprintf("interlock denied [%s]: %s", decision.Code, strings.Join(decision.Reasons, "; "))
}

func DenialCodes(decision model.InterlockDecision) []string {
	if decision.Allowed {
		return nil
	}
	return []string{decision.Code}
}

func IsCritical(decision model.InterlockDecision) bool {
	switch decision.Code {
	case "ESTOP", "DAM_ESTOP", "POWER", "SERVO":
		return true
	default:
		return false
	}
}

// ClassifyIngest maps ingest failures to operator codes; stale samples stay identifiable.
func ClassifyIngest(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, reservoir.ErrStaleSample) {
		return "stale_sample"
	}
	if errors.Is(err, reservoir.ErrInvalidLevel) {
		return "invalid_level"
	}
	if errors.Is(err, reservoir.ErrUnknownBay) {
		return "unknown_bay"
	}
	return "ingest_unknown"
}
