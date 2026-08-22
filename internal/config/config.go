// Package config loads relayctl recloser runtime settings.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/lacsar712/relayctl/internal/model"
)

// Config holds recloser circuit breaker control parameters.
type Config struct {
	SubstationID               string        `json:"substationId"`
	ListenAddr          string        `json:"listenAddr"`
	StaticDir           string        `json:"staticDir"`
	DefaultPickupA    float64       `json:"defaultSetpointM"`
	CurrentDeadbandA      float64       `json:"levelDeadbandM"`
	SensorStaleAfter    time.Duration `json:"sensorStaleAfter"`
	OperationLeaseTTL   time.Duration `json:"operationLeaseTtl"`
	HoistMaxKN          float64       `json:"hoistMaxKN"`
	HoistMaxRateMMPerS  float64       `json:"hoistMaxRateMmPerS"`
	TripMinHeadM       float64       `json:"flushMinHeadM"`
	TripMaxHeadM       float64       `json:"flushMaxHeadM"`
	TripMinInventoryM3 float64       `json:"flushMinInventoryM3"`
	BayIDs              []string      `json:"bayIds"`
	SensorPerBay        int           `json:"sensorPerBay"`
	TelemetryBuffer     int           `json:"telemetryBuffer"`
	AlarmCapacity       int           `json:"alarmCapacity"`
	InterlockStrict     bool          `json:"interlockStrict"`
	JournalPath         string        `json:"journalPath"`
	BreakerID              string        `json:"gateId"`
	MaxLoadMW     float64       `json:"maxDischargeCms"`
	SedimentAlertNTU    float64       `json:"sedimentAlertNtu"`
	UseProcessClock     bool          `json:"useProcessClock"`
	HoldOpenWindow      time.Duration `json:"holdOpenWindow"`
}

// Default returns production-safe recloser defaults.
func Default() Config {
	return Config{
		SubstationID:               "dam-Xiangjiang-1",
		ListenAddr:          ":8090",
		StaticDir:           "web",
		DefaultPickupA:    142.5,
		CurrentDeadbandA:      0.15,
		SensorStaleAfter:    5 * time.Second,
		OperationLeaseTTL:   45 * time.Second,
		HoistMaxKN:          1200,
		HoistMaxRateMMPerS:  25,
		TripMinHeadM:       5,
		TripMaxHeadM:       45,
		TripMinInventoryM3: 800,
		BayIDs:              []string{"left", "center", "right", "aux"},
		SensorPerBay:        3,
		TelemetryBuffer:     4096,
		AlarmCapacity:       256,
		InterlockStrict:     true,
		JournalPath:         "relayctl.journal",
		BreakerID:              "RG-01",
		MaxLoadMW:     850,
		SedimentAlertNTU:    120,
		UseProcessClock:     false,
		HoldOpenWindow:      90 * time.Second,
	}
}

// Validate checks configuration bounds before plant start.
func (c Config) Validate() error {
	if c.SubstationID == "" {
		return fmt.Errorf("substationId required")
	}
	if c.ListenAddr == "" {
		return fmt.Errorf("listenAddr required")
	}
	if c.DefaultPickupA <= 0 || c.DefaultPickupA > 300 {
		return fmt.Errorf("defaultSetpointM out of range")
	}
	if c.CurrentDeadbandA < 0 {
		return fmt.Errorf("levelDeadbandM must be >= 0")
	}
	if c.SensorStaleAfter <= 0 {
		return fmt.Errorf("sensorStaleAfter must be positive")
	}
	if c.OperationLeaseTTL <= 0 {
		return fmt.Errorf("operationLeaseTtl must be positive")
	}
	if c.HoistMaxKN <= 0 {
		return fmt.Errorf("hoistMaxKN must be positive")
	}
	if c.HoistMaxRateMMPerS <= 0 {
		return fmt.Errorf("hoistMaxRateMmPerS must be positive")
	}
	if c.TripMinHeadM >= c.TripMaxHeadM {
		return fmt.Errorf("flush head band inverted")
	}
	if c.TripMinInventoryM3 < 0 {
		return fmt.Errorf("flushMinInventoryM3 must be >= 0")
	}
	if len(c.BayIDs) == 0 {
		return fmt.Errorf("at least one bay required")
	}
	if c.SensorPerBay < 1 {
		return fmt.Errorf("sensorPerBay must be >= 1")
	}
	if c.TelemetryBuffer < 64 {
		return fmt.Errorf("telemetryBuffer too small")
	}
	if c.AlarmCapacity < 16 {
		return fmt.Errorf("alarmCapacity too small")
	}
	if c.BreakerID == "" {
		return fmt.Errorf("gateId required")
	}
	if c.MaxLoadMW <= 0 {
		return fmt.Errorf("maxDischargeCms must be positive")
	}
	if c.HoldOpenWindow <= 0 {
		return fmt.Errorf("holdOpenWindow must be positive")
	}
	return nil
}

// BayList returns typed bay identifiers.
func (c Config) BayList() []model.BayID {
	out := make([]model.BayID, len(c.BayIDs))
	for i, b := range c.BayIDs {
		out[i] = model.BayID(b)
	}
	return out
}

// LoadJSON reads config from path; empty path uses defaults.
func LoadJSON(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, cfg.Validate()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	return cfg, cfg.Validate()
}

// ProfileName returns a short label for telemetry tagging.
func (c Config) ProfileName() string {
	return c.SubstationID
}
