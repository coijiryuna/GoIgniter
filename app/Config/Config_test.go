package config

import (
	"strings"
	"testing"
	"time"
)

var configEnvironmentKeys = []string{
	"CI_ENVIRONMENT", "app.baseURL", "app.views_path", "APP_ADDR",
	"server.read_header_timeout_seconds", "server.read_timeout_seconds",
	"server.write_timeout_seconds", "server.idle_timeout_seconds",
	"server.shutdown_timeout_seconds", "server.readiness_check_timeout_seconds",
	"server.metrics_enabled",
	"database.default.DBDriver", "database.default.hostname",
	"database.default.database", "database.default.username",
	"database.default.password", "database.default.port", "database.default.sslmode",
	"database.default.DBPrefix", "database.default.max_open_conns",
	"database.default.max_idle_conns", "database.default.conn_max_lifetime_seconds",
	"DB_DRIVER", "DB_SOURCE", "DB_MAX_OPEN_CONNS", "DB_MAX_IDLE_CONNS",
	"DB_CONN_MAX_LIFETIME_SECONDS",
	"session.driver", "session.cookie_name", "session.expiration",
	"session.cookie_secure", "SESSION_LIFETIME_SECONDS", "SESSION_COOKIE_SECURE",
	"app.forceGlobalSecureRequests", "session.redis_addr", "session.redis_password",
	"session.redis_db", "session.redis_prefix",
	"security.rate_limit_window_seconds", "security.rate_limit_login",
	"security.rate_limit_register", "security.rate_limit_avatar",
	"security.trusted_proxies", "security.shared_state", "security.redis_prefix",
	"security.cors_origins", "security.cors_credentials",
	"security.account_max_failures", "security.account_cooldown_seconds",
	"security.avatar_upload_dir", "security.content_security_policy",
	"security.multipart_max_bytes", "security.avatar_max_bytes",
	"security.avatar_allowed_mime_types", "security.avatar_max_width",
	"security.avatar_max_height", "security.avatar_max_pixels",
	"cache.driver", "cache.redis_addr", "cache.redis_password",
	"cache.redis_db", "cache.redis_prefix",
	"auth.email_verification_required", "auth.email_verification_ttl_seconds",
	"auth.password_reset_ttl_seconds", "auth.access_token_ttl_seconds",
	"auth.mfa_enabled", "auth.mfa_encryption_key",
	"auth.smtp_host", "auth.smtp_port", "auth.smtp_username", "auth.smtp_password", "auth.smtp_from",
	"auth.google_issuer", "auth.google_client_id", "auth.google_client_secret", "auth.google_redirect_url",
	"auth.oidc_issuer", "auth.oidc_client_id", "auth.oidc_client_secret", "auth.oidc_redirect_url",
}

func clearConfigEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range configEnvironmentKeys {
		t.Setenv(key, "")
	}
}

func TestLoadFromEnvironmentUsesTypedDefaults(t *testing.T) {
	clearConfigEnvironment(t)

	config, err := LoadFromEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	if config.Server.Address != ":8080" ||
		config.Server.Options.ReadTimeout != 15*time.Second ||
		config.Server.Options.ShutdownTimeout != 10*time.Second {
		t.Fatalf("unexpected server defaults: %+v", config.Server)
	}
	if config.Database.Configured {
		t.Fatal("database should remain optional when no database settings are present")
	}
	if config.Session.Driver != "memory" || config.Cache.Driver != "memory" {
		t.Fatalf("memory should be the default for session and cache: session=%q cache=%q", config.Session.Driver, config.Cache.Driver)
	}
	if config.Security.LoginRateLimit != 5 || config.Security.AccountMaxFailures != 5 {
		t.Fatalf("unexpected security defaults: %+v", config.Security)
	}
	if config.Auth.EmailVerificationTTL != 24*time.Hour ||
		config.Auth.PasswordResetTTL != time.Hour ||
		config.Auth.AccessTokenTTL != 30*24*time.Hour ||
		config.Auth.Google.Enabled() {
		t.Fatalf("unexpected authentication defaults: %+v", config.Auth)
	}
}

func TestLoadFromEnvironmentMapsAppSettingsToSystemOptions(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("app.baseURL", "https://app.example.test:9443/")
	t.Setenv("database.default.DBDriver", "MySQLi")
	t.Setenv("database.default.hostname", "db.example.test")
	t.Setenv("database.default.database", "goigniter_test")
	t.Setenv("database.default.username", "test_user")
	t.Setenv("database.default.password", "test_only_password")
	t.Setenv("database.default.port", "3307")
	t.Setenv("database.default.DBPrefix", "app_")
	t.Setenv("database.default.max_open_conns", "20")
	t.Setenv("database.default.max_idle_conns", "0")
	t.Setenv("DB_DRIVER", "postgres")
	t.Setenv("DB_SOURCE", "postgres://ignored")
	t.Setenv("APP_ADDR", ":9444")
	t.Setenv("SESSION_COOKIE_SECURE", "true")
	t.Setenv("security.trusted_proxies", "10.10.0.0/16")
	t.Setenv("security.content_security_policy", "default-src 'self'; img-src 'self' data:")
	t.Setenv("security.avatar_max_bytes", "2097152")
	t.Setenv("security.avatar_allowed_mime_types", "image/png")
	t.Setenv("security.avatar_max_width", "2048")
	t.Setenv("security.avatar_max_height", "1024")
	t.Setenv("security.avatar_max_pixels", "2000000")
	t.Setenv("cache.driver", "Redis")
	t.Setenv("session.redis_addr", "redis.example.test:6380")
	t.Setenv("session.redis_password", "redis_test_password")
	t.Setenv("session.redis_db", "2")
	t.Setenv("auth.email_verification_required", "true")
	t.Setenv("auth.mfa_enabled", "true")
	t.Setenv("auth.mfa_encryption_key", "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	t.Setenv("auth.smtp_host", "smtp.example.test")
	t.Setenv("auth.smtp_username", "mailer")
	t.Setenv("auth.smtp_password", "test-only-password")
	t.Setenv("auth.smtp_from", "noreply@example.test")
	t.Setenv("auth.google_client_id", "google-client")
	t.Setenv("auth.google_client_secret", "google-secret")
	t.Setenv("auth.oidc_issuer", "https://issuer.example.test")
	t.Setenv("auth.oidc_client_id", "oidc-client")
	t.Setenv("auth.oidc_client_secret", "oidc-secret")

	config, err := LoadFromEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	if config.Server.Address != ":9444" || !config.Session.Secure {
		t.Fatalf("explicit app settings were not mapped: server=%+v session=%+v", config.Server, config.Session)
	}
	if !config.Database.Configured ||
		config.Database.Options.Driver != "mysql" ||
		config.Database.Options.TablePrefix != "app_" ||
		config.Database.Options.MaxOpenConns != 20 ||
		config.Database.Options.MaxIdleConns != 0 ||
		!strings.Contains(config.Database.Options.DSN, "db.example.test:3307") {
		t.Fatalf("CI-style database settings were not mapped correctly: %+v", config.Database)
	}
	if config.Cache.Driver != "redis" ||
		config.Cache.Redis.Address != "redis.example.test:6380" ||
		config.Cache.Redis.Database != 2 ||
		config.Cache.Redis.Password != "redis_test_password" {
		t.Fatalf("cache should inherit Redis connection settings: %+v", config.Cache)
	}
	if len(config.Security.TrustedProxyNetworks) != 1 {
		t.Fatalf("trusted proxy CIDR was not parsed: %+v", config.Security.TrustedProxyNetworks)
	}
	if config.Security.ContentSecurityPolicy != "default-src 'self'; img-src 'self' data:" ||
		config.Security.AvatarMaxBytes != 2<<20 ||
		config.Security.MultipartMaxBytes != (3<<20) ||
		config.Security.AvatarMaxWidth != 2048 ||
		config.Security.AvatarMaxHeight != 1024 ||
		config.Security.AvatarMaxPixels != 2_000_000 ||
		len(config.Security.AvatarAllowedMIMETypes) != 1 ||
		config.Security.AvatarAllowedMIMETypes[0] != "image/png" {
		t.Fatalf("upload or CSP configuration was not mapped correctly: %+v", config.Security)
	}
	if !config.Auth.EmailVerificationRequired ||
		!config.Auth.MFAEnabled ||
		len(config.Auth.MFAEncryptionKey) != 32 ||
		config.Auth.SMTP.Host != "smtp.example.test" ||
		!config.Auth.Google.Enabled() ||
		config.Auth.Google.RedirectURL != "https://app.example.test:9443/auth/oauth/google/callback" ||
		!config.Auth.OIDC.Enabled() ||
		config.Auth.OIDC.IssuerURL != "https://issuer.example.test" {
		t.Fatalf("Shield configuration was not mapped correctly: %+v", config.Auth)
	}
}

func TestLoadFromEnvironmentRejectsInvalidSettings(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		value string
	}{
		{name: "invalid boolean", key: "server.metrics_enabled", value: "sometimes"},
		{name: "invalid proxy", key: "security.trusted_proxies", value: "not-a-cidr"},
		{name: "wildcard credentials", key: "security.cors_origins", value: "*"},
		{name: "unsupported session store", key: "session.driver", value: "disk"},
		{name: "invalid session cookie", key: "session.cookie_name", value: "bad name"},
		{name: "unsupported avatar MIME type", key: "security.avatar_allowed_mime_types", value: "image/svg+xml"},
		{name: "multipart limit below avatar limit", key: "security.multipart_max_bytes", value: "100"},
		{name: "CSP line break", key: "security.content_security_policy", value: "default-src 'self'\nscript-src *"},
		{name: "invalid MFA encryption key", key: "auth.mfa_encryption_key", value: "not-base64"},
		{name: "incomplete Google OAuth credentials", key: "auth.google_client_id", value: "client-only"},
		{name: "incomplete database", key: "database.default.DBDriver", value: "mysql"},
		{name: "invalid database port", key: "database.default.DBDriver", value: "mysql"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			clearConfigEnvironment(t)
			t.Setenv(testCase.key, testCase.value)
			if testCase.name == "wildcard credentials" {
				t.Setenv("security.cors_credentials", "true")
			}
			if testCase.name == "invalid database port" {
				t.Setenv("database.default.hostname", "localhost")
				t.Setenv("database.default.database", "app")
				t.Setenv("database.default.username", "user")
				t.Setenv("database.default.port", "port")
			}
			if _, err := LoadFromEnvironment(); err == nil {
				t.Fatal("invalid configuration should return an error")
			}
		})
	}
}

func TestCacheConfigCreatesMemoryCacheWithoutReadingEnvironment(t *testing.T) {
	clearConfigEnvironment(t)
	config, err := LoadFromEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	cache, err := config.Cache.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cache.Close(); err != nil {
			t.Errorf("close cache created from app config: %v", err)
		}
	})
	if err := cache.Set("config", "injected", time.Minute); err != nil {
		t.Fatal(err)
	}
	value, found, err := cache.Get("config")
	if err != nil || !found || value != "injected" {
		t.Fatalf("cache from app config did not round-trip: value=%v found=%v err=%v", value, found, err)
	}
}
