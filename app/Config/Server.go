package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"goigniter/system"
)

type ServerConfig struct {
	Address string
	Options system.ServerOptions
}

func loadServerConfig(app AppConfig) (ServerConfig, error) {
	defaults := system.DefaultServerOptions()
	readHeaderTimeout, err := envDurationSeconds("server.read_header_timeout_seconds", defaults.ReadHeaderTimeout)
	if err != nil {
		return ServerConfig{}, err
	}
	readTimeout, err := envDurationSeconds("server.read_timeout_seconds", defaults.ReadTimeout)
	if err != nil {
		return ServerConfig{}, err
	}
	writeTimeout, err := envDurationSeconds("server.write_timeout_seconds", defaults.WriteTimeout)
	if err != nil {
		return ServerConfig{}, err
	}
	idleTimeout, err := envDurationSeconds("server.idle_timeout_seconds", defaults.IdleTimeout)
	if err != nil {
		return ServerConfig{}, err
	}
	shutdownTimeout, err := envDurationSeconds("server.shutdown_timeout_seconds", defaults.ShutdownTimeout)
	if err != nil {
		return ServerConfig{}, err
	}
	readinessTimeout, err := envDurationSeconds("server.readiness_check_timeout_seconds", defaults.ReadinessCheckTimeout)
	if err != nil {
		return ServerConfig{}, err
	}
	metricsEnabled, err := envBool("server.metrics_enabled", false)
	if err != nil {
		return ServerConfig{}, err
	}

	address := strings.TrimSpace(envValue("APP_ADDR", ""))
	if address == "" {
		configuredBaseURL := strings.TrimSpace(os.Getenv("app.baseURL"))
		if configuredBaseURL == "" {
			address = ":8080"
		} else {
			parsed, parseErr := url.Parse(app.BaseURL)
			if parseErr != nil {
				return ServerConfig{}, fmt.Errorf("configuration app.baseURL: %w", parseErr)
			}
			if _, _, splitErr := net.SplitHostPort(parsed.Host); splitErr == nil {
				address = parsed.Host
			} else {
				address = ":8080"
			}
		}
	}
	if err := validateListenAddress(address); err != nil {
		return ServerConfig{}, fmt.Errorf("configuration APP_ADDR: %w", err)
	}
	return ServerConfig{
		Address: address,
		Options: system.ServerOptions{
			ReadHeaderTimeout:     readHeaderTimeout,
			ReadTimeout:           readTimeout,
			WriteTimeout:          writeTimeout,
			IdleTimeout:           idleTimeout,
			ShutdownTimeout:       shutdownTimeout,
			ReadinessCheckTimeout: readinessTimeout,
			MetricsEnabled:        metricsEnabled,
		},
	}, nil
}

func envDurationSeconds(key string, fallback time.Duration, aliases ...string) (time.Duration, error) {
	seconds, err := envInt(key, int(fallback/time.Second), aliases...)
	if err != nil {
		return 0, err
	}
	maxSeconds := int64((1<<63 - 1) / int64(time.Second))
	if int64(seconds) > maxSeconds {
		return 0, fmt.Errorf("configuration %s is too large", key)
	}
	return time.Duration(seconds) * time.Second, nil
}

func validateListenAddress(address string) error {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("must be a host:port address: %w", err)
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 0 || portNumber > 65535 {
		return fmt.Errorf("port must be a number from 0 to 65535")
	}
	return nil
}
