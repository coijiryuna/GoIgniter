package config

import (
	"goigniter/system"
)

type CompressionConfig struct {
	Enabled bool
	Level   int
}

func loadCompressionConfig() (CompressionConfig, error) {
	enabled, err := envBool("compression.enabled", false)
	if err != nil {
		return CompressionConfig{}, err
	}

	level, err := envInt("compression.level", 6)
	if err != nil {
		return CompressionConfig{}, err
	}

	if level < 1 || level > 9 {
		level = 6
	}

	return CompressionConfig{
		Enabled: enabled,
		Level:   level,
	}, nil
}

func (c CompressionConfig) New() *system.CompressionMiddleware {
	if !c.Enabled {
		return nil
	}
	return system.NewCompressionMiddleware(c.Level)
}