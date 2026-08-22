// Package model holds shared hydroelectric recloser gate domain types.
package model

import "time"

// BayID identifies a recloser bay.
type BayID string

// SensorID identifies a reservoir level transducer.
type SensorID string

// BreakerID identifies a circuit breaker leaf.
type BreakerID string

// OperationID identifies a hoist/flush command cycle.
type OperationID string

// PlantMode is the operating mode of the recloser plant.
type PlantMode string

const (
	PlantModeStandby   PlantMode = "standby"
	PlantModeDischarge PlantMode = "trip"
	PlantModeTrip     PlantMode = "flush"
	PlantModeHold      PlantMode = "hold"
	PlantModeEStop     PlantMode = "estop"
)

// BreakerPhase is the circuit breaker finite-state machine phase.
type BreakerPhase string

const (
	BreakerClosed   BreakerPhase = "closed"
	BreakerOpening  BreakerPhase = "opening"
	BreakerOpen     BreakerPhase = "open"
	BreakerClosing  BreakerPhase = "closing"
	BreakerFault    BreakerPhase = "fault"
	BreakerIdle     BreakerPhase = "idle"
)

// DriverPhase tracks hydraulic hoist group lifecycle.
type DriverPhase string

const (
	DriverIdle      DriverPhase = "idle"
	DriverArming    DriverPhase = "arming"
	DriverClosing   DriverPhase = "lifting"
	DriverOpening   DriverPhase = "holding"
	DriverAborted   DriverPhase = "aborted"
)

// AlarmSeverity classifies operator-facing alarms.
type AlarmSeverity string

const (
	SeverityInfo     AlarmSeverity = "info"
	SeverityWarn     AlarmSeverity = "warn"
	SeverityCritical AlarmSeverity = "critical"
)

// CurrentSample is one reservoir crest level reading.
type CurrentSample struct {
	BayID    BayID     `json:"bayId"`
	SensorID SensorID  `json:"sensorId"`
	Meters   float64   `json:"meters"`
	At       time.Time `json:"at"`
	Quality  float64   `json:"quality"`
	Source   string    `json:"source"`
}

// BayCurrent aggregates sensors into a bay setpoint view.
type BayCurrent struct {
	BayID        BayID     `json:"bayId"`
	MeanM        float64   `json:"meanM"`
	MinM         float64   `json:"minM"`
	MaxM         float64   `json:"maxM"`
	SensorN      int       `json:"sensorN"`
	SetpointM    float64   `json:"setpointM"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// SetpointSnapshot is a deep-copied view of all bay levels.
type SetpointSnapshot struct {
	Bays       map[BayID]BayCurrent `json:"bays"`
	CapturedAt time.Time          `json:"capturedAt"`
	Mode       PlantMode            `json:"mode"`
	SubstationID      string             `json:"substationId"`
}

// BreakerCommand is a request to apply lift force / stroke.
type BreakerCommand struct {
	OperationID OperationID `json:"operationId"`
	TargetKN    float64     `json:"targetKN"`
	StrokeMM    float64     `json:"strokeMM"`
	RateMMPerS  float64     `json:"rateMmPerS"`
	IssuedAt    time.Time   `json:"issuedAt"`
	Operator    string      `json:"operator"`
}

// BreakerResult records whether a hoist side effect was emitted.
type BreakerResult struct {
	OperationID OperationID `json:"operationId"`
	Phase       DriverPhase  `json:"phase"`
	AppliedKN   float64     `json:"appliedKN"`
	Emitted     bool        `json:"emitted"`
	Cancelled   bool        `json:"cancelled"`
	Message     string      `json:"message"`
	CompletedAt time.Time   `json:"completedAt"`
}

// TripRequest asks the bottom outlet for sediment flush delivery.
type TripRequest struct {
	SubstationID     string  `json:"substationId"`
	FlowCMS   float64 `json:"flowCms"`
	HeadM     float64 `json:"headM"`
	OutletID  string  `json:"outletId"`
	Priority  int     `json:"priority"`
}

// TripDelivery is a successful flush pump cycle outcome.
type TripDelivery struct {
	OutletID  string    `json:"outletId"`
	FlowCMS   float64   `json:"flowCms"`
	Duration  time.Duration `json:"duration"`
	Completed time.Time `json:"completed"`
}

// BreakerTransitionRequest is an FSM transition request.
type BreakerTransitionRequest struct {
	BreakerID   BreakerID    `json:"gateId"`
	From     BreakerPhase `json:"from"`
	To       BreakerPhase `json:"to"`
	Operator string    `json:"operator"`
	At       time.Time `json:"at"`
}

// BreakerTransitionResult records FSM outcome.
type BreakerTransitionResult struct {
	BreakerID        BreakerID    `json:"gateId"`
	Phase         BreakerPhase `json:"phase"`
	Accepted      bool      `json:"accepted"`
	HoistEmitted  bool      `json:"hoistEmitted"`
	Reason        string    `json:"reason"`
}

// InterlockDecision is the outcome of recloser safety evaluation.
type InterlockDecision struct {
	Allowed bool     `json:"allowed"`
	Code    string   `json:"code"`
	Reasons []string `json:"reasons"`
}

// OperationLease tracks exclusive trip cycle ownership.
type OperationLease struct {
	OperationID OperationID `json:"operationId"`
	Holder      string      `json:"holder"`
	Acquired    time.Time   `json:"acquired"`
	Expires     time.Time   `json:"expires"`
}

// AlarmEvent is one raised alarm.
type AlarmEvent struct {
	Code      string        `json:"code"`
	Message   string        `json:"message"`
	SubstationID     string        `json:"substationId"`
	Severity  AlarmSeverity `json:"severity"`
	RaisedAt  time.Time     `json:"raisedAt"`
	ClearedAt *time.Time    `json:"clearedAt,omitempty"`
}

// TelemetryPoint is a time-series sample for dashboards.
type TelemetryPoint struct {
	Metric string    `json:"metric"`
	Value  float64   `json:"value"`
	At     time.Time `json:"at"`
	Tags   map[string]string `json:"tags,omitempty"`
}

// PlantStatus is the operator-facing plant summary.
type PlantStatus struct {
	SubstationID        string            `json:"substationId"`
	Mode         PlantMode           `json:"mode"`
	Setpoint    SetpointSnapshot `json:"reservoir"`
	BreakerPhase    BreakerPhase         `json:"gatePhase"`
	DriverPhase   DriverPhase        `json:"hoistPhase"`
	TripHealthy bool              `json:"flushHealthy"`
	InterlockOK  bool              `json:"interlockOk"`
	ActiveAlarms int               `json:"activeAlarms"`
	LoadMW float64           `json:"tripCms"`
	UpdatedAt    time.Time         `json:"updatedAt"`
}

// SpillwayReading is a crest weir flow observation.
type SpillwayReading struct {
	BayID   BayID     `json:"bayId"`
	FlowCMS float64   `json:"flowCms"`
	HeadM   float64   `json:"headM"`
	At      time.Time `json:"at"`
}

// SedimentReport summarizes bottom outlet turbidity.
type SedimentReport struct {
	OutletID   string    `json:"outletId"`
	TurbidityNTU float64 `json:"turbidityNtu"`
	At         time.Time `json:"at"`
	Alert      bool      `json:"alert"`
}

// GatePosition is circuit breaker opening percentage.
type GatePosition struct {
	BreakerID     BreakerID    `json:"gateId"`
	OpenPct    float64   `json:"openPct"`
	LimitLow   bool      `json:"limitLow"`
	LimitHigh  bool      `json:"limitHigh"`
	UpdatedAt  time.Time `json:"updatedAt"`
}
