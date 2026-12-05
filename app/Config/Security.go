package config

import (
	"fmt"
	"net"
	"strings"
	"time"

	"goigniter/system"
)

type SecurityConfig struct {
	RateLimitWindow        time.Duration
	LoginRateLimit         int
	RegisterRateLimit      int
	AvatarRateLimit        int
	TrustedProxies         string
	TrustedProxyNetworks   []*net.IPNet
	SharedState            string
	SharedRedis            RedisConfig
	SharedRedisPrefix      string
	CORSOrigins            string
	CORSCredentials        bool
	MultipartMaxBytes      int64
	AccountMaxFailures     int
	AccountCooldown        time.Duration
	AvatarUploadDirectory  string
	AvatarMaxBytes         int64
	AvatarAllowedMIMETypes []string
	AvatarMaxWidth         int
	AvatarMaxHeight        int
	AvatarMaxPixels        int64
	ContentSecurityPolicy  string
}

func loadSecurityConfig(sessionRedis RedisConfig) (SecurityConfig, error) {
	window, err := envDurationSeconds("security.rate_limit_window_seconds", time.Minute)
	if err != nil {
		return SecurityConfig{}, err
	}
	loginLimit, err := envInt("security.rate_limit_login", 5)
	if err != nil {
		return SecurityConfig{}, err
	}
	registerLimit, err := envInt("security.rate_limit_register", 3)
	if err != nil {
		return SecurityConfig{}, err
	}
	avatarLimit, err := envInt("security.rate_limit_avatar", 10)
	if err != nil {
		return SecurityConfig{}, err
	}
	accountFailures, err := envInt("security.account_max_failures", 5)
	if err != nil {
		return SecurityConfig{}, err
	}
	accountCooldown, err := envDurationSeconds("security.account_cooldown_seconds", 15*time.Minute)
	if err != nil {
		return SecurityConfig{}, err
	}
	corsCredentials, err := envBool("security.cors_credentials", false)
	if err != nil {
		return SecurityConfig{}, err
	}
	avatarMaxBytes, err := envInt("security.avatar_max_bytes", 5<<20)
	if err != nil {
		return SecurityConfig{}, err
	}
	if avatarMaxBytes > int(^uint(0)>>1)-(1<<20) {
		return SecurityConfig{}, fmt.Errorf("configuration security.avatar_max_bytes is too large")
	}
	multipartMaxBytes, err := envInt("security.multipart_max_bytes", avatarMaxBytes+(1<<20))
	if err != nil {
		return SecurityConfig{}, err
	}
	if multipartMaxBytes <= avatarMaxBytes {
		return SecurityConfig{}, fmt.Errorf("configuration security.multipart_max_bytes must exceed security.avatar_max_bytes")
	}
	avatarMaxWidth, err := envInt("security.avatar_max_width", 4096)
	if err != nil {
		return SecurityConfig{}, err
	}
	avatarMaxHeight, err := envInt("security.avatar_max_height", 4096)
	if err != nil {
		return SecurityConfig{}, err
	}
	avatarMaxPixels, err := envInt("security.avatar_max_pixels", 16<<20)
	if err != nil {
		return SecurityConfig{}, err
	}
	avatarAllowedMIMETypes, err := parseAvatarMIMETypes(envValue("security.avatar_allowed_mime_types", ""))
	if err != nil {
		return SecurityConfig{}, err
	}

	trustedProxies := strings.TrimSpace(envValue("security.trusted_proxies", ""))
	trustedProxyNetworks, err := system.ParseTrustedProxies(trustedProxies)
	if err != nil {
		return SecurityConfig{}, fmt.Errorf("configuration security.trusted_proxies: %w", err)
	}
	corsOrigins := strings.TrimSpace(envValue("security.cors_origins", ""))
	if corsCredentials && hasWildcardOrigin(corsOrigins) {
		return SecurityConfig{}, fmt.Errorf("configuration security.cors_origins cannot use * with credentials")
	}
	sharedState := strings.ToLower(strings.TrimSpace(envValue("security.shared_state", "memory")))
	if sharedState != "memory" && sharedState != "redis" {
		return SecurityConfig{}, fmt.Errorf("configuration security.shared_state must be Memory or Redis")
	}
	contentSecurityPolicy := strings.TrimSpace(envValue("security.content_security_policy", ""))
	if strings.ContainsAny(contentSecurityPolicy, "\r\n") {
		return SecurityConfig{}, fmt.Errorf("configuration security.content_security_policy cannot contain line breaks")
	}
	return SecurityConfig{
		RateLimitWindow:        window,
		LoginRateLimit:         loginLimit,
		RegisterRateLimit:      registerLimit,
		AvatarRateLimit:        avatarLimit,
		TrustedProxies:         trustedProxies,
		TrustedProxyNetworks:   trustedProxyNetworks,
		SharedState:            sharedState,
		SharedRedis:            sessionRedis,
		SharedRedisPrefix:      envValue("security.redis_prefix", "goigniter:security:"),
		CORSOrigins:            corsOrigins,
		CORSCredentials:        corsCredentials,
		MultipartMaxBytes:      int64(multipartMaxBytes),
		AccountMaxFailures:     accountFailures,
		AccountCooldown:        accountCooldown,
		AvatarUploadDirectory:  envValue("security.avatar_upload_dir", "writable/uploads/avatars"),
		AvatarMaxBytes:         int64(avatarMaxBytes),
		AvatarAllowedMIMETypes: avatarAllowedMIMETypes,
		AvatarMaxWidth:         avatarMaxWidth,
		AvatarMaxHeight:        avatarMaxHeight,
		AvatarMaxPixels:        int64(avatarMaxPixels),
		ContentSecurityPolicy:  contentSecurityPolicy,
	}, nil
}

func parseAvatarMIMETypes(value string) ([]string, error) {
	if strings.TrimSpace(value) == "" {
		return []string{"image/jpeg", "image/png"}, nil
	}
	allowed := make([]string, 0, 2)
	seen := make(map[string]struct{})
	for _, entry := range strings.Split(value, ",") {
		mimeType := strings.ToLower(strings.TrimSpace(entry))
		if mimeType != "image/jpeg" && mimeType != "image/png" {
			return nil, fmt.Errorf("configuration security.avatar_allowed_mime_types only supports image/jpeg and image/png")
		}
		if _, exists := seen[mimeType]; exists {
			continue
		}
		seen[mimeType] = struct{}{}
		allowed = append(allowed, mimeType)
	}
	if len(allowed) == 0 {
		return nil, fmt.Errorf("configuration security.avatar_allowed_mime_types must not be empty")
	}
	return allowed, nil
}

func hasWildcardOrigin(origins string) bool {
	for _, origin := range strings.Split(origins, ",") {
		if strings.TrimSpace(origin) == "*" {
			return true
		}
	}
	return false
}
