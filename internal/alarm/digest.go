// Package alarm digest compiles active alarms for shift handover.
package alarm

import (
	"fmt"
	"strings"
	"time"

	"github.com/lacsar712/relayctl/internal/model"
)

type Digest struct {
	GeneratedAt time.Time
	Active      []model.AlarmEvent
	Summary     string
}

func BuildDigest(events []model.AlarmEvent) Digest {
	var parts []string
	for _, ev := range events {
		parts = append(parts, fmt.Sprintf("[%s] %s", ev.Severity, ev.Message))
	}
	summary := "no active alarms"
	if len(parts) > 0 {
		summary = strings.Join(parts, "; ")
	}
	return Digest{GeneratedAt: time.Now().UTC(), Active: model.CloneAlarmEvents(events), Summary: summary}
}

func CriticalCount(events []model.AlarmEvent) int {
	n := 0
	for _, ev := range events {
		if ev.Severity == model.SeverityCritical {
			n++
		}
	}
	return n
}
