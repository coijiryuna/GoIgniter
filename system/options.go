package system

import (
	"errors"
	"strings"
	"time"
)

// ServerOptions configures the HTTP server without coupling it to an env format.
type ServerOptions struct {
	ReadHeaderTimeout     time.Duration
	ReadTimeout           time.Duration
	WriteTimeout          time.Duration
	IdleTimeout           time.Duration
	ShutdownTimeout       time.Duration
	ReadinessCheckTimeout time.Duration
	MetricsEnabled        bool
}

func DefaultServerOptions() ServerOptions {
	return ServerOptions{
		ReadHeaderTimeout:     5 * time.Second,
		ReadTimeout:           15 * time.Second,
		WriteTimeout:          30 * time.Second,
		IdleTimeout:           60 * time.Second,
		ShutdownTimeout:       10 * time.Second,
		ReadinessCheckTimeout: 2 * time.Second,
	}
}

func (options ServerOptions) validate() error {
	if options.ReadHeaderTimeout <= 0 ||
		options.ReadTimeout <= 0 ||
		options.WriteTimeout <= 0 ||
		options.IdleTimeout <= 0 ||
		options.ShutdownTimeout <= 0 ||
		options.ReadinessCheckTimeout <= 0 {
		return errors.New("server timeouts must be positive")
	}
	return nil
}

// RedisConnectionOptions contains connection details shared by Redis-backed stores.
type RedisConnectionOptions struct {
	Address  string
	Password string
	Database int
}

func (options RedisConnectionOptions) validate() error {
	if strings.TrimSpace(options.Address) == "" {
		return errors.New("Redis address is required")
	}
	if options.Database < 0 {
		return errors.New("Redis database must not be negative")
	}
	return nil
}

// ServerSessionOptions configures the default server-side session manager.
type ServerSessionOptions struct {
	Driver      string
	CookieName  string
	Lifetime    time.Duration
	Secure      bool
	Redis       RedisConnectionOptions
	RedisPrefix string
}
