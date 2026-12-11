package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	shield "goigniter/app/Shield"
	"goigniter/system"
)

type Config struct {
	App            AppConfig
	Server         ServerConfig
	Database       DatabaseConfig
	Session        SessionConfig
	Security       SecurityConfig
	Auth           shield.Config
	Cache          CacheConfig
	ResponseCache  ResponseCacheConfig
	Queue          QueueConfig
	HTTPClient     HTTPClientConfig
	Honeypot       HoneypotConfig
	Throttler      ThrottlerConfig
	Paginator      PaginatorConfig
	Localization   LocalizationConfig
	Compression    CompressionConfig
	RequestSize    RequestSizeConfig
	Templates      TemplateConfig
}

type AppConfig struct {
	Environment string
	BaseURL     string
}

type TemplateConfig struct {
	Directory string
}

func Load() (Config, error) {
	if _, err := LoadEnvironment(".env"); err != nil {
		return Config{}, err
	}
	return LoadFromEnvironment()
}

func LoadEnvironment(filename string) (bool, error) {
	err := system.LoadEnv(filename)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load environment file: %w", err)
	}
	return true, nil
}

func LoadFromEnvironment() (Config, error) {
	appConfig, err := loadAppConfig()
	if err != nil {
		return Config{}, err
	}
	serverConfig, err := loadServerConfig(appConfig)
	if err != nil {
		return Config{}, err
	}
	databaseConfig, err := loadDatabaseConfig()
	if err != nil {
		return Config{}, err
	}
	sessionConfig, err := loadSessionConfig()
	if err != nil {
		return Config{}, err
	}
	securityConfig, err := loadSecurityConfig(sessionConfig.Redis)
	if err != nil {
		return Config{}, err
	}
	authConfig, err := loadShieldConfig(appConfig)
	if err != nil {
		return Config{}, err
	}
	cacheConfig, err := loadCacheConfig(sessionConfig.Redis)
	if err != nil {
		return Config{}, err
	}
	responseCacheConfig, err := loadResponseCacheConfig(sessionConfig.Redis)
	if err != nil {
		return Config{}, err
	}
	queueConfig, err := loadQueueConfig(sessionConfig.Redis)
	if err != nil {
		return Config{}, err
	}
	httpClientConfig, err := loadHTTPClientConfig()
	if err != nil {
		return Config{}, err
	}
	honeypotConfig, err := loadHoneypotConfig()
	if err != nil {
		return Config{}, err
	}
	throttlerConfig, err := loadThrottlerConfig()
	if err != nil {
		return Config{}, err
	}
	paginatorConfig, err := loadPaginatorConfig()
	if err != nil {
		return Config{}, err
	}
	localizationConfig, err := loadLocalizationConfig()
	if err != nil {
		return Config{}, err
	}
	compressionConfig, err := loadCompressionConfig()
	if err != nil {
		return Config{}, err
	}
	requestSizeConfig, err := loadRequestSizeConfig()
	if err != nil {
		return Config{}, err
	}

	return Config{
		App:            appConfig,
		Server:         serverConfig,
		Database:       databaseConfig,
		Session:        sessionConfig,
		Security:       securityConfig,
		Auth:           authConfig,
		Cache:          cacheConfig,
		ResponseCache:  responseCacheConfig,
		Queue:          queueConfig,
		HTTPClient:     httpClientConfig,
		Honeypot:       honeypotConfig,
		Throttler:      throttlerConfig,
		Paginator:      paginatorConfig,
		Localization:   localizationConfig,
		Compression:    compressionConfig,
		RequestSize:    requestSizeConfig,
		Templates:      TemplateConfig{Directory: envValue("app.views_path", "app/Views")},
	}, nil
}

func envValue(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int, aliases ...string) (int, error) {
	for _, candidate := range append([]string{key}, aliases...) {
		value := strings.TrimSpace(os.Getenv(candidate))
		if value == "" {
			continue
		}
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= 0 {
			return 0, fmt.Errorf("configuration %s must be a positive integer", candidate)
		}
		return parsed, nil
	}
	return fallback, nil
}

func envBool(key string, fallback bool, aliases ...string) (bool, error) {
	for _, candidate := range append([]string{key}, aliases...) {
		value := strings.TrimSpace(os.Getenv(candidate))
		if value == "" {
			continue
		}
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return false, fmt.Errorf("configuration %s must be true or false", candidate)
		}
		return parsed, nil
	}
	return fallback, nil
}

func envNonNegativeInt(key string, fallback int, aliases ...string) (int, error) {
	for _, candidate := range append([]string{key}, aliases...) {
		value := strings.TrimSpace(os.Getenv(candidate))
		if value == "" {
			continue
		}
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			return 0, fmt.Errorf("configuration %s must be a non-negative integer", candidate)
		}
		return parsed, nil
	}
	return fallback, nil
}

func loadAppConfig() (AppConfig, error) {
	baseURL := envValue("app.baseURL", "http://localhost:8080/")
	if err := system.ValidateBaseURL(baseURL); err != nil {
		return AppConfig{}, fmt.Errorf("configuration app.baseURL: %w", err)
	}
	environment := strings.TrimSpace(envValue("CI_ENVIRONMENT", "development"))
	if environment == "" {
		return AppConfig{}, fmt.Errorf("configuration CI_ENVIRONMENT cannot be empty")
	}
	return AppConfig{
		Environment: environment,
		BaseURL:     strings.TrimSpace(baseURL),
	}, nil
}
