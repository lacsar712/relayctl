// Package telemetry series aggregation for trend views.
package telemetry

import (
	"sort"
	"time"

	"github.com/lacsar712/relayctl/internal/model"
)

type Series struct {
	Metric string
	Points []model.TelemetryPoint
}

func BuildSeries(points []model.TelemetryPoint, metric string) Series {
	var filtered []model.TelemetryPoint
	for _, p := range points {
		if p.Metric == metric {
			filtered = append(filtered, p)
		}
	}
	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].At.Before(filtered[j].At)
	})
	return Series{Metric: metric, Points: filtered}
}

func MeanValue(points []model.TelemetryPoint) float64 {
	if len(points) == 0 {
		return 0
	}
	var sum float64
	for _, p := range points {
		sum += p.Value
	}
	return sum / float64(len(points))
}

func LatestBefore(points []model.TelemetryPoint, cutoff time.Time) (model.TelemetryPoint, bool) {
	var best model.TelemetryPoint
	found := false
	for _, p := range points {
		if p.At.After(cutoff) {
			continue
		}
		if !found || p.At.After(best.At) {
			best = p
			found = true
		}
	}
	return best, found
}
