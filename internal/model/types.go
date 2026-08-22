// Package model holds shared hydroelectric spillway gate domain types.
package model

import "time"

// BayID identifies a spillway bay.
type BayID string

// SensorID identifies a reservoir level transducer.
type SensorID string

// GateID identifies a radial gate leaf.
type GateID string

// OperationID identifies a hoist/flush command cycle.
type OperationID string

// DamMode is the operating mode of the spillway plant.
type DamMode string

const (
	DamModeStandby   DamMode = "standby"
	DamModeDischarge DamMode = "discharge"
	DamModeFlush     DamMode = "flush"
	DamModeHold      DamMode = "hold"
	DamModeEStop     DamMode = "estop"
)

// GatePhase is the radial gate finite-state machine phase.
type GatePhase string

const (
	GateClosed   GatePhase = "closed"
	GateOpening  GatePhase = "opening"
	GateOpen     GatePhase = "open"
	GateClosing  GatePhase = "closing"
	GateFault    GatePhase = "fault"
	GateIdle     GatePhase = "idle"
)

// HoistPhase tracks hydraulic hoist group lifecycle.
type HoistPhase string

const (
	HoistIdle      HoistPhase = "idle"
	HoistArming    HoistPhase = "arming"
	HoistLifting   HoistPhase = "lifting"
	HoistHolding   HoistPhase = "holding"
	HoistAborted   HoistPhase = "aborted"
)

// AlarmSeverity classifies operator-facing alarms.
type AlarmSeverity string

const (
	SeverityInfo     AlarmSeverity = "info"
	SeverityWarn     AlarmSeverity = "warn"
	SeverityCritical AlarmSeverity = "critical"
)

// LevelSample is one reservoir crest level reading.
type LevelSample struct {
	BayID    BayID     `json:"bayId"`
	SensorID SensorID  `json:"sensorId"`
	Meters   float64   `json:"meters"`
	At       time.Time `json:"at"`
	Quality  float64   `json:"quality"`
	Source   string    `json:"source"`
}

// BayLevel aggregates sensors into a bay setpoint view.
type BayLevel struct {
	BayID        BayID     `json:"bayId"`
	MeanM        float64   `json:"meanM"`
	MinM         float64   `json:"minM"`
	MaxM         float64   `json:"maxM"`
	SensorN      int       `json:"sensorN"`
	SetpointM    float64   `json:"setpointM"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// ReservoirSnapshot is a deep-copied view of all bay levels.
type ReservoirSnapshot struct {
	Bays       map[BayID]BayLevel `json:"bays"`
	CapturedAt time.Time          `json:"capturedAt"`
	Mode       DamMode            `json:"mode"`
	DamID      string             `json:"damId"`
}

// HoistCommand is a request to apply lift force / stroke.
type HoistCommand struct {
	OperationID OperationID `json:"operationId"`
	TargetKN    float64     `json:"targetKN"`
	StrokeMM    float64     `json:"strokeMM"`
	RateMMPerS  float64     `json:"rateMmPerS"`
	IssuedAt    time.Time   `json:"issuedAt"`
	Operator    string      `json:"operator"`
}

// HoistResult records whether a hoist side effect was emitted.
type HoistResult struct {
	OperationID OperationID `json:"operationId"`
	Phase       HoistPhase  `json:"phase"`
	AppliedKN   float64     `json:"appliedKN"`
	Emitted     bool        `json:"emitted"`
	Cancelled   bool        `json:"cancelled"`
	Message     string      `json:"message"`
	CompletedAt time.Time   `json:"completedAt"`
}

// FlushRequest asks the bottom outlet for sediment flush delivery.
type FlushRequest struct {
	DamID     string  `json:"damId"`
	FlowCMS   float64 `json:"flowCms"`
	HeadM     float64 `json:"headM"`
	OutletID  string  `json:"outletId"`
	Priority  int     `json:"priority"`
}

// FlushDelivery is a successful flush pump cycle outcome.
type FlushDelivery struct {
	OutletID  string    `json:"outletId"`
	FlowCMS   float64   `json:"flowCms"`
	Duration  time.Duration `json:"duration"`
	Completed time.Time `json:"completed"`
}

// GateTransitionRequest is an FSM transition request.
type GateTransitionRequest struct {
	GateID   GateID    `json:"gateId"`
	From     GatePhase `json:"from"`
	To       GatePhase `json:"to"`
	Operator string    `json:"operator"`
	At       time.Time `json:"at"`
}

// GateTransitionResult records FSM outcome.
type GateTransitionResult struct {
	GateID        GateID    `json:"gateId"`
	Phase         GatePhase `json:"phase"`
	Accepted      bool      `json:"accepted"`
	HoistEmitted  bool      `json:"hoistEmitted"`
	Reason        string    `json:"reason"`
}

// InterlockDecision is the outcome of spillway safety evaluation.
type InterlockDecision struct {
	Allowed bool     `json:"allowed"`
	Code    string   `json:"code"`
	Reasons []string `json:"reasons"`
}

// OperationLease tracks exclusive discharge cycle ownership.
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
	DamID     string        `json:"damId"`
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

// DamStatus is the operator-facing plant summary.
type DamStatus struct {
	DamID        string            `json:"damId"`
	Mode         DamMode           `json:"mode"`
	Reservoir    ReservoirSnapshot `json:"reservoir"`
	GatePhase    GatePhase         `json:"gatePhase"`
	HoistPhase   HoistPhase        `json:"hoistPhase"`
	FlushHealthy bool              `json:"flushHealthy"`
	InterlockOK  bool              `json:"interlockOk"`
	ActiveAlarms int               `json:"activeAlarms"`
	DischargeCMS float64           `json:"dischargeCms"`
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

// GatePosition is radial gate opening percentage.
type GatePosition struct {
	GateID     GateID    `json:"gateId"`
	OpenPct    float64   `json:"openPct"`
	LimitLow   bool      `json:"limitLow"`
	LimitHigh  bool      `json:"limitHigh"`
	UpdatedAt  time.Time `json:"updatedAt"`
}
