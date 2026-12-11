package config

import (
	"time"

	"goigniter/system"
)

type ThrottlerConfig struct {
	Enabled  bool
	Rate     int
	Interval time.Duration
	Burst    int
}

func loadThrottlerConfig() (ThrottlerConfig, error) {
	enabled, err := envBool("throttler.enabled", false)
	if err != nil {
		return ThrottlerConfig{}, err
	}

	if !enabled {
		return ThrottlerConfig{Enabled: false}, nil
	}

	rate, err := envInt("throttler.rate", 10)
	if err != nil {
		return ThrottlerConfig{}, err
	}

	intervalSeconds, err := envInt("throttler.interval_seconds", 60)
	if err != nil {
		return ThrottlerConfig{}, err
	}

	burst, err := envInt("throttler.burst", 10)
	if err != nil {
		return ThrottlerConfig{}, err
	}

	return ThrottlerConfig{
		Enabled:  true,
		Rate:     rate,
		Interval: time.Duration(intervalSeconds) * time.Second,
		Burst:    burst,
	}, nil
}

func (c ThrottlerConfig) New() *system.Throttler {
	if !c.Enabled {
		return nil
	}
	return system.NewThrottler(c.Rate, c.Interval, c.Burst)
}