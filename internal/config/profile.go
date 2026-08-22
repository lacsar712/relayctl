// Package config profile helpers for multi-dam deployments.
package config

import (
	"fmt"
	"strings"
)

// Profile bundles named overrides for a dam site.
type Profile struct {
	Name      string            `json:"name"`
	Overrides map[string]string `json:"overrides"`
}

// Apply merges string overrides into a copy of Config (duration fields unchanged).
func (p Profile) Apply(base Config) (Config, error) {
	out := base
	if p.Name != "" {
		out.SubstationID = p.Name
	}
	for k, v := range p.Overrides {
		switch strings.ToLower(k) {
		case "listenaddr":
			out.ListenAddr = v
		case "gateid":
			out.BreakerID = v
		case "journalpath":
			out.JournalPath = v
		default:
			return Config{}, fmt.Errorf("unknown profile override %q", k)
		}
	}
	return out, out.Validate()
}

// PresetProfiles returns built-in site profiles.
func PresetProfiles() []Profile {
	return []Profile{
		{Name: "dam-Xiangjiang-1", Overrides: map[string]string{"gateId": "RG-01"}},
		{Name: "dam-Wuling-2", Overrides: map[string]string{"gateId": "RG-02", "listenAddr": ":8091"}},
	}
}
