// Package model helpers for reservoir level balance checks.
package model

import "math"

// WithinDeadband reports whether zone mean is within setpoint deadband.
func WithinDeadband(b BayCurrent, deadbandM float64) bool {
	if b.SensorN == 0 {
		return false
	}
	return math.Abs(b.MeanM-b.SetpointM) <= deadbandM
}

// BalanceErrorM returns signed deviation from setpoint in meters.
func BalanceErrorM(b BayCurrent) float64 {
	return b.MeanM - b.SetpointM
}

// CloneSetpointSnapshot returns a deep copy of a reservoir snapshot.
func CloneSetpointSnapshot(s SetpointSnapshot) SetpointSnapshot {
	out := SetpointSnapshot{
		CapturedAt: s.CapturedAt,
		Mode:       s.Mode,
		SubstationID:      s.SubstationID,
		Bays:       make(map[BayID]BayCurrent, len(s.Bays)),
	}
	for id, b := range s.Bays {
		out.Bays[id] = b
	}
	return out
}

// CloneAlarmEvents returns a shallow copy slice of alarms.
func CloneAlarmEvents(in []AlarmEvent) []AlarmEvent {
	if len(in) == 0 {
		return nil
	}
	out := make([]AlarmEvent, len(in))
	copy(out, in)
	return out
}
