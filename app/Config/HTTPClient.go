package config

import (
	"time"

	"goigniter/system"
)

type HTTPClientConfig struct {
	Enabled   bool
	Timeout   time.Duration
	Retries   int
	RetryWait time.Duration
	BaseURL   string
	Headers   map[string]string
}

func loadHTTPClientConfig() (HTTPClientConfig, error) {
	enabled, err := envBool("http_client.enabled", false)
	if err != nil {
		return HTTPClientConfig{}, err
	}

	if !enabled {
		return HTTPClientConfig{Enabled: false}, nil
	}

	timeoutSeconds, err := envInt("http_client.timeout_seconds", 30)
	if err != nil {
		return HTTPClientConfig{}, err
	}

	retries, err := envInt("http_client.retries", 3)
	if err != nil {
		return HTTPClientConfig{}, err
	}

	retryWaitSeconds, err := envInt("http_client.retry_wait_seconds", 1)
	if err != nil {
		return HTTPClientConfig{}, err
	}

	return HTTPClientConfig{
		Enabled:   true,
		Timeout:   time.Duration(timeoutSeconds) * time.Second,
		Retries:   retries,
		RetryWait: time.Duration(retryWaitSeconds) * time.Second,
		BaseURL:   envValue("http_client.base_url", ""),
	}, nil
}

func (c HTTPClientConfig) New() *system.HTTPClient {
	if !c.Enabled {
		return nil
	}

	opts := []system.HTTPClientOption{
		system.WithTimeout(c.Timeout),
		system.WithRetries(c.Retries),
		system.WithRetryWait(c.RetryWait),
	}
	if c.BaseURL != "" {
		opts = append(opts, system.WithBaseURL(c.BaseURL))
	}
	for k, v := range c.Headers {
		opts = append(opts, system.WithHeader(k, v))
	}
	return system.NewHTTPClient(opts...)
}