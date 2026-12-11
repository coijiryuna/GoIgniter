package config

import (
	"goigniter/system"
)

type RequestSizeConfig struct {
	MaxBytes int64
}

func loadRequestSizeConfig() (RequestSizeConfig, error) {
	maxBytes, err := envInt("request_size.max_bytes", 1048576)
	if err != nil {
		return RequestSizeConfig{}, err
	}
	return RequestSizeConfig{
		MaxBytes: int64(maxBytes),
	}, nil
}

func (c RequestSizeConfig) New() *system.RequestSizeLimiter {
	if c.MaxBytes <= 0 {
		c.MaxBytes = 1 << 20
	}
	return system.NewRequestSizeLimiter(c.MaxBytes)
}