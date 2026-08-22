// Package flush drives bottom outlet sediment flush circuits.
package flush

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/damgate/internal/model"
)

var (
	ErrFlushStarved = errors.New("flush inventory starved")
	ErrFlushHead    = errors.New("flush head out of band")
	ErrFlushOutlet  = errors.New("flush outlet offline")
	ErrFlushBlocked = errors.New("flush line blocked")
)

type OutletState struct {
	ID          string
	InventoryM3 float64
	HeadM       float64
	Online      bool
	Blocked     bool
	LastDeliver time.Time
}

type Plant struct {
	mu         sync.Mutex
	outlets    map[string]*OutletState
	minInvM3   float64
	minHeadM   float64
	maxHeadM   float64
	deliveries int
}

func NewPlant(minInvM3, minHeadM, maxHeadM float64) *Plant {
	return &Plant{
		outlets:  make(map[string]*OutletState),
		minInvM3: minInvM3, minHeadM: minHeadM, maxHeadM: maxHeadM,
	}
}

func (p *Plant) RegisterOutlet(o OutletState) {
	p.mu.Lock()
	defer p.mu.Unlock()
	cp := o
	p.outlets[o.ID] = &cp
}

func (p *Plant) Deliver(ctx context.Context, req model.FlushRequest) (model.FlushDelivery, error) {
	select {
	case <-ctx.Done():
		return model.FlushDelivery{}, fmt.Errorf("flush deliver cancelled: %w", ctx.Err())
	default:
	}
	if req.OutletID == "" {
		return model.FlushDelivery{}, fmt.Errorf("flush request: outlet required")
	}
	if req.FlowCMS <= 0 {
		return model.FlushDelivery{}, fmt.Errorf("flush request: flow required")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	o, ok := p.outlets[req.OutletID]
	if !ok {
		return model.FlushDelivery{}, fmt.Errorf("outlet %s: %w", req.OutletID, ErrFlushOutlet)
	}
	if !o.Online {
		return model.FlushDelivery{}, fmt.Errorf("outlet %s offline: %w", req.OutletID, ErrFlushOutlet)
	}
	if o.Blocked {
		return model.FlushDelivery{}, fmt.Errorf("outlet %s blocked: %w", req.OutletID, ErrFlushBlocked)
	}
	head := req.HeadM
	if head == 0 {
		head = o.HeadM
	}
	if head < p.minHeadM || head > p.maxHeadM {
		return model.FlushDelivery{}, fmt.Errorf("outlet %s head %.2f: %w", req.OutletID, head, ErrFlushHead)
	}
	need := req.FlowCMS * 10
	if o.InventoryM3 < p.minInvM3 || o.InventoryM3 < need {
		return model.FlushDelivery{}, fmt.Errorf("outlet %s inventory %.1f need %.1f: %w", req.OutletID, o.InventoryM3, need, ErrFlushStarved)
	}
	o.InventoryM3 -= need
	o.LastDeliver = time.Now().UTC()
	p.deliveries++
	return model.FlushDelivery{
		OutletID: req.OutletID, FlowCMS: req.FlowCMS, Duration: 10 * time.Second, Completed: o.LastDeliver,
	}, nil
}

func (p *Plant) Inventory(outletID string) (float64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	o, ok := p.outlets[outletID]
	if !ok {
		return 0, fmt.Errorf("outlet %s: %w", outletID, ErrFlushOutlet)
	}
	return o.InventoryM3, nil
}

func (p *Plant) SetInventory(outletID string, m3 float64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	o, ok := p.outlets[outletID]
	if !ok {
		return fmt.Errorf("outlet %s: %w", outletID, ErrFlushOutlet)
	}
	o.InventoryM3 = m3
	return nil
}

func (p *Plant) MinInventoryM3() float64 { return p.minInvM3 }

func (p *Plant) Deliveries() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.deliveries
}

func Classify(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrFlushStarved) {
		return "starved"
	}
	if errors.Is(err, ErrFlushHead) {
		return "head"
	}
	return "unknown"
}
