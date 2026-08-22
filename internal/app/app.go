// Package app wires damgate spillway subsystems into an operable controller.
package app

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/lacsar712/damgate/internal/alarm"
	"github.com/lacsar712/damgate/internal/api"
	"github.com/lacsar712/damgate/internal/clock"
	"github.com/lacsar712/damgate/internal/config"
	"github.com/lacsar712/damgate/internal/flush"
	"github.com/lacsar712/damgate/internal/fsm"
	"github.com/lacsar712/damgate/internal/gate"
	"github.com/lacsar712/damgate/internal/hoist"
	"github.com/lacsar712/damgate/internal/hydraulics"
	"github.com/lacsar712/damgate/internal/interlock"
	"github.com/lacsar712/damgate/internal/model"
	"github.com/lacsar712/damgate/internal/reservoir"
	"github.com/lacsar712/damgate/internal/sediment"
	"github.com/lacsar712/damgate/internal/spillway"
	"github.com/lacsar712/damgate/internal/store"
	"github.com/lacsar712/damgate/internal/telemetry"
)

type App struct {
	cfg        config.Config
	book       *reservoir.Book
	store      *store.ReservoirStore
	flushPlant *flush.Plant
	flushSvc   *flush.Service
	emitter    *hoist.CountingEmitter
	hoist      *hoist.Controller
	gateFSM    *fsm.Machine
	radial     *gate.Radial
	weir       *spillway.WeirBank
	gates      *interlock.Gates
	coord      *flush.Coordinator
	alarms     *alarm.Bus
	telem      *telemetry.Buffer
	sediment   *sediment.Monitor
	pressure   *hydraulics.PressureBank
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
	book := reservoir.NewBook(cfg.DamID, cfg.BayList(), cfg.DefaultSetpointM, cfg.SensorStaleAfter)
	st := store.NewReservoirStore(cfg.DamID)
	plant := flush.NewPlant(cfg.FlushMinInventoryM3, cfg.FlushMinHeadM, cfg.FlushMaxHeadM)
	plant.RegisterOutlet(flush.OutletState{ID: "outlet-1", InventoryM3: 2000, HeadM: 15, Online: true})
	flushSvc := flush.NewService(cfg.DamID, plant)
	em := hoist.NewCountingEmitter(0)
	h := hoist.NewController(em, cfg.HoistMaxKN, cfg.HoistMaxRateMMPerS)
	gateFSM := fsm.NewMachine(model.GateID(cfg.GateID), em)
	radial := gate.NewRadial(model.GateID(cfg.GateID), cfg.SensorStaleAfter)
	weir := spillway.NewWeirBank()
	for _, bay := range cfg.BayList() {
		ch := spillway.NewChannel(bay, cfg.DefaultSetpointM, cfg.MaxDischargeCMS/float64(len(cfg.BayIDs)))
		weir.Register(ch)
	}
	gates := interlock.NewGates(cfg.InterlockStrict)
	coord := flush.NewCoordinator(cfg.OperationLeaseTTL, h, flushSvc, "outlet-1")
	root, cancel := context.WithCancel(context.Background())
	clk := clock.Factory(cfg.UseProcessClock, time.Now().UTC())
	aux, err := InitAux(cfg.DamID, cfg.JournalPath)
	if err != nil {
		return nil, err
	}
	return &App{
		cfg: cfg, book: book, store: st, flushPlant: plant, flushSvc: flushSvc,
		emitter: em, hoist: h, gateFSM: gateFSM, radial: radial, weir: weir,
		gates: gates, coord: coord, alarms: alarm.NewBus(cfg.AlarmCapacity),
		telem: telemetry.NewBuffer(cfg.TelemetryBuffer),
		sediment: sediment.NewMonitor("outlet-1", cfg.SedimentAlertNTU),
		pressure: hydraulics.NewPressureBank(), clk: clk, aux: aux,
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
			sample := model.LevelSample{
				BayID: bay, SensorID: model.SensorID(fmt.Sprintf("%s-s%d", bay, i+1)),
				Meters: a.cfg.DefaultSetpointM + float64(i)*0.01, Quality: 0.98, At: now, Source: "seed",
			}
			if err := a.IngestLevel(sample); err != nil {
				return err
			}
		}
	}
	return a.pressure.SetPort("servo-a", 2100, now)
}

func (a *App) IngestLevel(sample model.LevelSample) error {
	if err := a.book.UpdateSensor(sample); err != nil {
		return fmt.Errorf("app ingest level: %w", err)
	}
	bays := a.book.AllBays()
	a.store.ReplaceAll(bays, a.book.Mode())
	snap := a.store.Snapshot(a.clk.Now())
	a.telem.RecordReservoir(snap)
	ok, bad := a.book.Balanced(a.cfg.LevelDeadbandM)
	if !ok {
		a.alarms.RaiseLevelImbalance(a.cfg.DamID, bad)
	} else {
		_ = a.alarms.Clear("LEVEL_IMBALANCE")
	}
	if a.aux != nil && a.aux.Journal != nil {
		_ = a.aux.Journal.Append(string(model.EventLevelIngest), sample)
	}
	return nil
}

func (a *App) Status() model.DamStatus {
	now := a.clk.Now()
	snap := a.ReservoirSnapshot()
	a.mu.Lock()
	flow := a.flowCMS
	a.mu.Unlock()
	return model.DamStatus{
		DamID: a.cfg.DamID, Mode: a.book.Mode(), Reservoir: snap,
		GatePhase: a.gateFSM.Phase(), HoistPhase: a.hoist.Phase(),
		FlushHealthy: a.flushSvc.Healthy("outlet-1"),
		InterlockOK:  a.gates.LastDecision().Allowed || a.gates.LastDecision().Code == "",
		ActiveAlarms: a.alarms.ActiveCount(), DischargeCMS: flow, UpdatedAt: now,
	}
}

func (a *App) ReservoirSnapshot() model.ReservoirSnapshot {
	return a.store.Snapshot(a.clk.Now())
}

func (a *App) Alarms() []model.AlarmEvent { return a.alarms.ListActive() }

func (a *App) Telemetry(n int) []model.TelemetryPoint { return a.telem.Recent(n) }

func (a *App) EmergencyStop() error {
	a.gates.SetEStop(true)
	a.book.SetMode(model.DamModeEStop)
	a.hoist.Abort()
	a.alarms.RaiseEStop(a.cfg.DamID)
	a.cancel()
	if a.aux != nil && a.aux.Journal != nil {
		_ = a.aux.Journal.Append(string(model.EventEStop), "engaged")
	}
	return nil
}

func (a *App) ClearEmergencyStop() error {
	a.gates.SetEStop(false)
	a.book.SetMode(model.DamModeStandby)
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

func (a *App) RequestDischarge(cmd model.HoistCommand, flowCMS, headM float64) (model.HoistResult, error) {
	if cmd.IssuedAt.IsZero() {
		cmd.IssuedAt = a.clk.Now()
	}
	if err := a.EnsureServoReady(1800); err != nil {
		return model.HoistResult{
			OperationID: cmd.OperationID, Phase: model.HoistAborted,
			Message: hydraulics.Classify(err), CompletedAt: a.clk.Now(),
		}, err
	}
	snap := a.ReservoirSnapshot()
	flushOK := a.flushSvc.Healthy("outlet-1")
	decision := a.gates.Evaluate(snap, a.cfg.LevelDeadbandM, flushOK)
	if !decision.Allowed {
		a.alarms.Raise("INTERLOCK", fmt.Sprintf("%s: %v", decision.Code, decision.Reasons), a.cfg.DamID, model.SeverityCritical)
		if a.aux != nil && a.aux.Journal != nil {
			_ = a.aux.Journal.Append(string(model.EventInterlockDeny), decision)
		}
		return model.HoistResult{
			OperationID: cmd.OperationID, Phase: model.HoistAborted, Message: decision.Code,
			CompletedAt: a.clk.Now(),
		}, fmt.Errorf("interlock denied: %s", decision.Code)
	}
	if err := hydraulics.ValidateDischarge(flowCMS, a.cfg.MaxDischargeCMS); err != nil {
		return model.HoistResult{
			OperationID: cmd.OperationID, Phase: model.HoistAborted, Message: hydraulics.Classify(err),
			CompletedAt: a.clk.Now(),
		}, fmt.Errorf("discharge validate: %w", err)
	}
	a.book.SetMode(model.DamModeDischarge)
	ctx := a.activeCtx()
	res, err := a.coord.RunDischarge(ctx, cmd, flowCMS, headM)
	a.telem.RecordDischarge(res)
	if err != nil {
		if flush.Classify(err) == "starved" {
			a.alarms.RaiseFlushStarved(a.cfg.DamID, "outlet-1")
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

func (a *App) GateTransition(req model.GateTransitionRequest) (model.GateTransitionResult, error) {
	if req.At.IsZero() {
		req.At = a.clk.Now()
	}
	a.book.SetMode(model.DamModeHold)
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

func gateOpenPctForPhase(p model.GatePhase) float64 {
	switch p {
	case model.GateClosed:
		return 0
	case model.GateOpening:
		return 40
	case model.GateOpen:
		return 100
	case model.GateClosing:
		return 60
	default:
		return 0
	}
}

func (a *App) EmitterCount() int64 { return a.emitter.Count() }
func (a *App) FlushPlant() *flush.Plant { return a.flushPlant }
func (a *App) FlushService() *flush.Service { return a.flushSvc }
func (a *App) Coordinator() *flush.Coordinator { return a.coord }
func (a *App) Book() *reservoir.Book { return a.book }
func (a *App) Gates() *interlock.Gates { return a.gates }
func (a *App) GateMachine() *fsm.Machine { return a.gateFSM }
func (a *App) Weir() *spillway.WeirBank { return a.weir }
func (a *App) SyncStoreFromBook() { a.store.ReplaceAll(a.book.AllBays(), a.book.Mode()) }
func (a *App) IngestSediment(ntu float64) {
	r := a.sediment.Ingest(ntu, a.clk.Now())
	if r.Alert {
		a.alarms.RaiseSediment(a.cfg.DamID, ntu)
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

// OpenHoldConfirm starts the under-discharge confirm window on the process clock.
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
