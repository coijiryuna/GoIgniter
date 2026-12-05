package config

import (
	"fmt"
	"strings"

	"goigniter/system"
)

type DatabaseConfig struct {
	Configured bool
	Options    system.DatabaseOptions
}

func loadDatabaseConfig() (DatabaseConfig, error) {
	defaults := system.DefaultDatabaseOptions("", "")
	maxOpen, err := envInt("database.default.max_open_conns", defaults.MaxOpenConns, "DB_MAX_OPEN_CONNS")
	if err != nil {
		return DatabaseConfig{}, err
	}
	maxIdle, err := envNonNegativeInt("database.default.max_idle_conns", defaults.MaxIdleConns, "DB_MAX_IDLE_CONNS")
	if err != nil {
		return DatabaseConfig{}, err
	}
	if maxIdle > maxOpen {
		return DatabaseConfig{}, fmt.Errorf("configuration database.default.max_idle_conns cannot exceed max_open_conns")
	}
	lifetime, err := envDurationSeconds("database.default.conn_max_lifetime_seconds", defaults.ConnMaxLifetime, "DB_CONN_MAX_LIFETIME_SECONDS")
	if err != nil {
		return DatabaseConfig{}, err
	}

	settings := system.DatabaseDSNSettings{
		Driver:         envValue("database.default.DBDriver", ""),
		Hostname:       envValue("database.default.hostname", ""),
		Database:       envValue("database.default.database", ""),
		Username:       envValue("database.default.username", ""),
		Password:       envValue("database.default.password", ""),
		Port:           envValue("database.default.port", ""),
		SSLMode:        envValue("database.default.sslmode", "require"),
		FallbackDriver: envValue("DB_DRIVER", ""),
		FallbackDSN:    envValue("DB_SOURCE", ""),
	}
	hasDatabaseSettings := false
	for _, value := range []string{
		settings.Driver, settings.Hostname, settings.Database, settings.Username,
		settings.Password, settings.Port, settings.FallbackDriver, settings.FallbackDSN,
	} {
		if strings.TrimSpace(value) != "" {
			hasDatabaseSettings = true
			break
		}
	}

	options := system.DatabaseOptions{
		TablePrefix:     envValue("database.default.DBPrefix", ""),
		MaxOpenConns:    maxOpen,
		MaxIdleConns:    maxIdle,
		ConnMaxLifetime: lifetime,
	}
	if !hasDatabaseSettings {
		return DatabaseConfig{Options: options}, nil
	}
	driver, dsn, err := system.BuildDatabaseDSN(settings)
	if err != nil {
		return DatabaseConfig{}, fmt.Errorf("database configuration: %w", err)
	}
	options.Driver = driver
	options.DSN = dsn
	return DatabaseConfig{Configured: true, Options: options}, nil
}

func DatabaseConfigFromEnvironment() (DatabaseConfig, error) {
	return loadDatabaseConfig()
}
