// Package api serves HTTP endpoints for the relayctl recloser control desk.
package api

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/lacsar712/relayctl/internal/model"
)

type DamController interface {
	Status() model.PlantStatus
	IngestLevel(sample model.CurrentSample) error
	RequestDischarge(cmd model.BreakerCommand, flowCMS, headM float64) (model.BreakerResult, error)
	EmergencyStop() error
	ClearEmergencyStop() error
	BreakerTransition(req model.BreakerTransitionRequest) (model.BreakerTransitionResult, error)
	SetpointSnapshot() model.SetpointSnapshot
	Alarms() []model.AlarmEvent
	Telemetry(n int) []model.TelemetryPoint
}

type Server struct {
	ctrl   DamController
	mux    *http.ServeMux
	static http.Handler
}

func NewServer(ctrl DamController, static http.Handler) *Server {
	s := &Server{ctrl: ctrl, mux: http.NewServeMux(), static: static}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("/v1/status", s.handleStatus)
	s.mux.HandleFunc("/v1/level", s.handleLevel)
	s.mux.HandleFunc("/v1/trip", s.handleDischarge)
	s.mux.HandleFunc("/v1/estop", s.handleEStop)
	s.mux.HandleFunc("/v1/estop/clear", s.handleEStopClear)
	s.mux.HandleFunc("/v1/gate", s.handleGate)
	s.mux.HandleFunc("/v1/reservoir", s.handleSetpoint)
	s.mux.HandleFunc("/v1/alarms", s.handleAlarms)
	s.mux.HandleFunc("/v1/telemetry", s.handleTelemetry)
	s.mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
	})
	if s.static != nil {
		s.mux.Handle("/", s.static)
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.ctrl.Status())
}

func (s *Server) handleLevel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var sample model.CurrentSample
	if err := json.NewDecoder(r.Body).Decode(&sample); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if sample.At.IsZero() {
		sample.At = time.Now().UTC()
	}
	if err := s.ctrl.IngestLevel(sample); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

func (s *Server) handleDischarge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		Command model.BreakerCommand `json:"command"`
		FlowCMS float64            `json:"flowCms"`
		HeadM   float64            `json:"headM"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if body.FlowCMS == 0 {
		body.FlowCMS = 5
	}
	if body.HeadM == 0 {
		body.HeadM = 12
	}
	res, err := s.ctrl.RequestDischarge(body.Command, body.FlowCMS, body.HeadM)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "result": res})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleEStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := s.ctrl.EmergencyStop(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "estop"})
}

func (s *Server) handleEStopClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := s.ctrl.ClearEmergencyStop(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cleared"})
}

func (s *Server) handleGate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req model.BreakerTransitionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	res, err := s.ctrl.BreakerTransition(req)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "result": res})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSetpoint(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.ctrl.SetpointSnapshot())
}

func (s *Server) handleAlarms(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.ctrl.Alarms())
}

func (s *Server) handleTelemetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.ctrl.Telemetry(100))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
