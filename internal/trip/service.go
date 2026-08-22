// Package flush service façade with cross-package error wrapping.
package trip

import (
	"context"
	"fmt"

	"github.com/lacsar712/relayctl/internal/model"
)

type Service struct {
	plant *Plant
	damID string
}

func NewService(damID string, plant *Plant) *Service {
	return &Service{plant: plant, damID: damID}
}

func (s *Service) EnsureDelivery(ctx context.Context, req model.TripRequest) (model.TripDelivery, error) {
	select {
	case <-ctx.Done():
		return model.TripDelivery{}, fmt.Errorf("flush service cancelled: %w", ctx.Err())
	default:
	}
	if req.SubstationID == "" {
		req.SubstationID = s.damID
	}
	d, err := s.plant.Deliver(ctx, req)
	if err != nil {
		return model.TripDelivery{}, fmt.Errorf("flush service dam=%s: %w", s.damID, err)
	}
	return d, nil
}

func (s *Service) Healthy(outletID string) bool {
	inv, err := s.plant.Inventory(outletID)
	if err != nil {
		return false
	}
	return inv >= s.plant.MinInventoryM3()
}

func (s *Service) Plant() *Plant { return s.plant }
