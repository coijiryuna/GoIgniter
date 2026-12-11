package config

import (
	"time"

	"goigniter/system"
)

type HoneypotConfig struct {
	Enabled   bool
	FieldName string
	MinTime   time.Duration
}

func loadHoneypotConfig() (HoneypotConfig, error) {
	enabled, err := envBool("honeypot.enabled", true)
	if err != nil {
		return HoneypotConfig{}, err
	}

	if !enabled {
		return HoneypotConfig{Enabled: false}, nil
	}

	minTimeSeconds, err := envInt("honeypot.min_time_seconds", 3)
	if err != nil {
		return HoneypotConfig{}, err
	}

	return HoneypotConfig{
		Enabled:   true,
		FieldName: envValue("honeypot.field_name", "honeypot"),
		MinTime:   time.Duration(minTimeSeconds) * time.Second,
	}, nil
}

func (c HoneypotConfig) New() *system.Honeypot {
	if !c.Enabled {
		return nil
	}
	cfg := system.DefaultHoneypotConfig()
	cfg.Enabled = true
	cfg.FieldName = c.FieldName
	return system.NewHoneypot(cfg)
}