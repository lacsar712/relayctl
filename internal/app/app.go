// Package app wires relayctl recloser subsystems into an operable controller.
package app

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/lacsar712/relayctl/internal/alarm"
	"github.com/lacsar712/relayctl/internal/api"
	"github.com/lacsar712/relayctl/internal/clock"
	"github.com/lacsar712/relayctl/internal/config"
	"github.com/lacsar712/relayctl/internal/trip"
	"github.com/lacsar712/relayctl/internal/fsm"
	"github.com/lacsar712/relayctl/internal/breaker"
	"github.com/lacsar712/relayctl/internal/breaker/hoist"
	"github.com/lacsar712/relayctl/internal/metering"
	"github.com/lacsar712/relayctl/internal/interlock"
	"github.com/lacsar712/relayctl/internal/model"
	"github.com/lacsar712/relayctl/internal/bay"
	"github.com/lacsar712/relayctl/internal/metering/sediment"
	"github.com/lacsar712/relayctl/internal/recloser"
	"github.com/lacsar712/relayctl/internal/store"
	"github.com/lacsar712/relayctl/internal/telemetry"
)

type App struct {
	cfg        config.Config
	book       *bay.Book
	store      *store.SetpointStore
	flushPlant *trip.Plant
	flushSvc   *trip.Service
	emitter    *hoist.CountingEmitter
	hoist      *hoist.Controller
	gateFSM    *fsm.Machine
	radial     *breaker.Radial
	weir       *recloser.WeirBank
	gates      *interlock.Gates
	coord      *trip.Coordinator
	alarms     *alarm.Bus
	telem      *telemetry.Buffer
	sediment   *sediment.Monitor
	pressure   *metering.PressureBank
	clk        clock.Clock
	aux        *AuxPlant
	hold       *interlock.HoldConfirm
	cancel     context.CancelFunc
	rootCtx    context.Context
	mu         sync.Mutex
	flowCMS    float64
	server     *api.Server
}

func New(cfg config.Config) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	book := bay.NewBook(cfg.SubstationID, cfg.BayList(), cfg.DefaultPickupA, cfg.SensorStaleAfter)
	st := store.NewSetpointStore(cfg.SubstationID)
	plant := trip.NewPlant(cfg.TripMinInventoryM3, cfg.TripMinHeadM, cfg.TripMaxHeadM)
	plant.RegisterOutlet(trip.OutletState{ID: "outlet-1", InventoryM3: 2000, HeadM: 15, Online: true})
	flushSvc := trip.NewService(cfg.SubstationID, plant)
	em := hoist.NewCountingEmitter(0)
	h := hoist.NewController(em, cfg.HoistMaxKN, cfg.HoistMaxRateMMPerS)
	gateFSM := fsm.NewMachine(model.BreakerID(cfg.BreakerID), em)
	radial := breaker.NewRadial(model.BreakerID(cfg.BreakerID), cfg.SensorStaleAfter)
	weir := recloser.NewWeirBank()
	for _, bay := range cfg.BayList() {
		ch := recloser.NewChannel(bay, cfg.DefaultPickupA, cfg.MaxLoadMW/float64(len(cfg.BayIDs)))
		weir.Register(ch)
	}
	gates := interlock.NewGates(cfg.InterlockStrict)
	gateFSM.SetEStopCheck(gates.EStop) // hoist emission refuses while e-stop latched
	coord := trip.NewCoordinator(cfg.OperationLeaseTTL, h, flushSvc, "outlet-1")
	root, cancel := context.WithCancel(context.Background())
	clk := clock.Factory(cfg.UseProcessClock, time.Now().UTC())
	aux, err := InitAux(cfg.SubstationID, cfg.JournalPath)
	if err != nil {
		return nil, err
	}
	return &App{
		cfg: cfg, book: book, store: st, flushPlant: plant, flushSvc: flushSvc,
		emitter: em, hoist: h, gateFSM: gateFSM, radial: radial, weir: weir,
		gates: gates, coord: coord, alarms: alarm.NewBus(cfg.AlarmCapacity),
		telem: telemetry.NewBuffer(cfg.TelemetryBuffer),
		sediment: sediment.NewMonitor("outlet-1", cfg.SedimentAlertNTU),
		pressure: metering.NewPressureBank(), clk: clk, aux: aux,
		hold: &interlock.HoldConfirm{}, rootCtx: root, cancel: cancel,
	}, nil
}

func (a *App) Close() error {
	a.cancel()
	return CloseAux(a.aux)
}

func (a *App) Config() config.Config { return a.cfg }

func (a *App) AttachHTTP(static http.Handler) http.Handler {
	a.server = api.NewServer(a, static)
	return a.server.Handler()
}

func (a *App) SeedSensors(now time.Time) error {
	for _, bay := range a.cfg.BayList() {
		for i := 0; i < a.cfg.SensorPerBay; i++ {
			sample := model.CurrentSample{
				BayID: bay, SensorID: model.SensorID(fmt.Sprintf("%s-s%d", bay, i+1)),
				Meters: a.cfg.DefaultPickupA + float64(i)*0.01, Quality: 0.98, At: now, Source: "seed",
			}
			if err := a.IngestLevel(sample); err != nil {
				return err
			}
		}
	}
	return a.pressure.SetPort("servo-a", 2100, now)
}

func (a *App) IngestLevel(sample model.CurrentSample) error {
	if err := a.book.UpdateSensor(sample); err != nil {
		return fmt.Errorf("app ingest level: %v", err)
	}
	bays := a.book.AllBays()
	a.store.ReplaceAll(bays, a.book.Mode())
	snap := a.store.Snapshot(a.clk.Now())
	a.telem.RecordSetpoint(snap)
	ok, bad := a.book.Balanced(a.cfg.CurrentDeadbandA)
	if !ok {
		a.alarms.RaiseLevelImbalance(a.cfg.SubstationID, bad)
	} else {
		_ = a.alarms.Clear("LEVEL_IMBALANCE")
	}
	if a.aux != nil && a.aux.Journal != nil {
		_ = a.aux.Journal.Append(string(model.EventLevelIngest), sample)
	}
	return nil
}

func (a *App) Status() model.PlantStatus {
	now := a.clk.Now()
	snap := a.SetpointSnapshot()
	a.mu.Lock()
	flow := a.flowCMS
	a.mu.Unlock()
	return model.PlantStatus{
		SubstationID: a.cfg.SubstationID, Mode: a.book.Mode(), Setpoint: snap,
		BreakerPhase: a.gateFSM.Phase(), DriverPhase: a.hoist.Phase(),
		TripHealthy: a.flushSvc.Healthy("outlet-1"),
		InterlockOK:  a.gates.LastDecision().Allowed || a.gates.LastDecision().Code == "",
		ActiveAlarms: a.alarms.ActiveCount(), LoadMW: flow, UpdatedAt: now,
	}
}

func (a *App) SetpointSnapshot() model.SetpointSnapshot {
	return a.store.Snapshot(a.clk.Now())
}

func (a *App) Alarms() []model.AlarmEvent { return a.alarms.ListActive() }

func (a *App) Telemetry(n int) []model.TelemetryPoint { return a.telem.Recent(n) }

func (a *App) EmergencyStop() error {
	a.gates.SetEStop(true)
	a.book.SetMode(model.PlantModeEStop)
	a.hoist.Abort()
	a.alarms.RaiseEStop(a.cfg.SubstationID)
	a.cancel()
	if a.aux != nil && a.aux.Journal != nil {
		_ = a.aux.Journal.Append(string(model.EventEStop), "engaged")
	}
	return nil
}

func (a *App) ClearEmergencyStop() error {
	a.gates.SetEStop(false)
	a.book.SetMode(model.PlantModeStandby)
	a.hoist.Idle()
	_ = a.alarms.Clear("ESTOP")
	a.mu.Lock()
	a.rootCtx, a.cancel = context.WithCancel(context.Background())
	a.mu.Unlock()
	return nil
}

func (a *App) activeCtx() context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.rootCtx
}

func (a *App) RequestDischarge(cmd model.BreakerCommand, flowCMS, headM float64) (model.BreakerResult, error) {
	if cmd.IssuedAt.IsZero() {
		cmd.IssuedAt = a.clk.Now()
	}
	if err := a.EnsureServoReady(1800); err != nil {
		return model.BreakerResult{
			OperationID: cmd.OperationID, Phase: model.DriverAborted,
			Message: metering.Classify(err), CompletedAt: a.clk.Now(),
		}, err
	}
	snap := a.SetpointSnapshot()
	flushOK := a.flushSvc.Healthy("outlet-1")
	decision := a.gates.Evaluate(snap, a.cfg.CurrentDeadbandA, flushOK)
	if !decision.Allowed {
		a.alarms.Raise("INTERLOCK", fmt.Sprintf("%s: %v", decision.Code, decision.Reasons), a.cfg.SubstationID, model.SeverityCritical)
		if a.aux != nil && a.aux.Journal != nil {
			_ = a.aux.Journal.Append(string(model.EventInterlockDeny), decision)
		}
		return model.BreakerResult{
			OperationID: cmd.OperationID, Phase: model.DriverAborted, Message: decision.Code,
			CompletedAt: a.clk.Now(),
		}, fmt.Errorf("interlock denied: %s", decision.Code)
	}
	if err := metering.ValidateDischarge(flowCMS, a.cfg.MaxLoadMW); err != nil {
		return model.BreakerResult{
			OperationID: cmd.OperationID, Phase: model.DriverAborted, Message: metering.Classify(err),
			CompletedAt: a.clk.Now(),
		}, fmt.Errorf("trip validate: %w", err)
	}
	a.book.SetMode(model.PlantModeDischarge)
	ctx := a.activeCtx()
	res, err := a.coord.RunDischarge(ctx, cmd, flowCMS, headM)
	a.telem.RecordDischarge(res)
	if err != nil {
		if trip.Classify(err) == "starved" {
			a.alarms.RaiseTripStarved(a.cfg.SubstationID, "outlet-1")
		}
		return res, err
	}
	a.mu.Lock()
	a.flowCMS = flowCMS
	a.mu.Unlock()
	_ = a.alarms.Clear("INTERLOCK")
	_ = a.alarms.Clear("FLUSH_STARVED")
	if a.aux != nil && a.aux.Journal != nil {
		_ = a.aux.Journal.Append(string(model.EventDischarge), res)
	}
	return res, nil
}

func (a *App) BreakerTransition(req model.BreakerTransitionRequest) (model.BreakerTransitionResult, error) {
	if req.At.IsZero() {
		req.At = a.clk.Now()
	}
	a.book.SetMode(model.PlantModeHold)
	res, err := a.gateFSM.Transition(a.activeCtx(), req)
	if err == nil && res.Accepted {
		pct := gateOpenPctForPhase(res.Phase)
		_ = a.radial.UpdateOpenPct(pct, req.At)
	}
	if a.aux != nil && a.aux.Journal != nil {
		_ = a.aux.Journal.Append(string(model.EventGateTransit), res)
	}
	return res, err
}

func gateOpenPctForPhase(p model.BreakerPhase) float64 {
	switch p {
	case model.BreakerClosed:
		return 0
	case model.BreakerOpening:
		return 40
	case model.BreakerOpen:
		return 100
	case model.BreakerClosing:
		return 60
	default:
		return 0
	}
}

func (a *App) EmitterCount() int64 { return a.emitter.Count() }
func (a *App) TripPlant() *trip.Plant { return a.flushPlant }
func (a *App) TripService() *trip.Service { return a.flushSvc }
func (a *App) Coordinator() *trip.Coordinator { return a.coord }
func (a *App) Book() *bay.Book { return a.book }
func (a *App) Gates() *interlock.Gates { return a.gates }
func (a *App) GateMachine() *fsm.Machine { return a.gateFSM }
func (a *App) Weir() *recloser.WeirBank { return a.weir }
func (a *App) SyncStoreFromBook() { a.store.ReplaceAll(a.book.AllBays(), a.book.Mode()) }
func (a *App) IngestSediment(ntu float64) {
	r := a.sediment.Ingest(ntu, a.clk.Now())
	if r.Alert {
		a.alarms.RaiseSediment(a.cfg.SubstationID, ntu)
	}
}
func (a *App) ProcessClock() clock.Clock { return a.clk }

// EnsureServoReady wraps aux pressure check for recoverable low-pressure classification.
func (a *App) EnsureServoReady(minKPa float64) error {
	if a.aux == nil {
		return nil
	}
	if err := a.aux.EnsureServoPressure(minKPa); err != nil {
		return fmt.Errorf("app servo ready: %w", err)
	}
	return nil
}

// OpenHoldConfirm starts the under-trip confirm window on the process clock.
func (a *App) OpenHoldConfirm() {
	a.hold.Open(a.clk.Now(), a.cfg.HoldOpenWindow)
}

// HoldConfirmClosed reports whether the confirm window closed using the process clock.
func (a *App) HoldConfirmClosed() bool {
	return a.hold.IsClosed(a.clk.Now())
}

// ApplySpillwaySequence steps bay open percentages through the weir channel.
func (a *App) ApplySpillwaySequence(ctx context.Context, bay model.BayID, steps []float64) error {
	ch, err := a.weir.ChannelForBay(bay)
	if err != nil {
		return err
	}
	return ch.ApplyOpenSequence(ctx, steps)
}

// SetServoPressure updates an aux pressure port for readiness checks.
func (a *App) SetServoPressure(name string, kPa float64) error {
	if a.aux == nil || a.aux.Pressure == nil {
		return fmt.Errorf("aux pressure unavailable")
	}
	return a.aux.Pressure.SetPort(name, kPa, a.clk.Now())
}
