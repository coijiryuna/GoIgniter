package config

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"goigniter/system"
)

type RedisConfig struct {
	Address  string
	Password string
	Database int
	Prefix   string
}

func (config RedisConfig) SystemOptions() system.RedisConnectionOptions {
	return system.RedisConnectionOptions{
		Address:  config.Address,
		Password: config.Password,
		Database: config.Database,
	}
}

type SessionConfig struct {
	Driver     string
	CookieName string
	Lifetime   time.Duration
	Secure     bool
	Redis      RedisConfig
}

func loadSessionConfig() (SessionConfig, error) {
	driver := strings.ToLower(strings.TrimSpace(envValue("session.driver", "memory")))
	if driver != "memory" && driver != "redis" {
		return SessionConfig{}, fmt.Errorf("configuration session.driver must be Memory or Redis")
	}
	lifetime, err := envDurationSeconds("SESSION_LIFETIME_SECONDS", 24*time.Hour, "session.expiration")
	if err != nil {
		return SessionConfig{}, err
	}
	secure, err := envBool("app.forceGlobalSecureRequests", false)
	if err != nil {
		return SessionConfig{}, err
	}
	secure, err = envBool("session.cookie_secure", secure)
	if err != nil {
		return SessionConfig{}, err
	}
	secure, err = envBool("SESSION_COOKIE_SECURE", secure)
	if err != nil {
		return SessionConfig{}, err
	}
	redisDB, err := envNonNegativeInt("session.redis_db", 0)
	if err != nil {
		return SessionConfig{}, err
	}
	cookieName := strings.TrimSpace(envValue("session.cookie_name", "gi_session"))
	if cookieName == "" || (&http.Cookie{Name: cookieName}).Valid() != nil {
		return SessionConfig{}, fmt.Errorf("configuration session.cookie_name is invalid")
	}
	return SessionConfig{
		Driver:     driver,
		CookieName: cookieName,
		Lifetime:   lifetime,
		Secure:     secure,
		Redis: RedisConfig{
			Address:  envValue("session.redis_addr", "127.0.0.1:6379"),
			Password: envValue("session.redis_password", ""),
			Database: redisDB,
			Prefix:   envValue("session.redis_prefix", "goigniter:session:"),
		},
	}, nil
}

func (config SessionConfig) SystemOptions() system.ServerSessionOptions {
	return system.ServerSessionOptions{
		Driver:      config.Driver,
		CookieName:  config.CookieName,
		Lifetime:    config.Lifetime,
		Secure:      config.Secure,
		Redis:       config.Redis.SystemOptions(),
		RedisPrefix: config.Redis.Prefix,
	}
}
