package config

import (
	"fmt"

	shield "goigniter/app/Shield"
	"goigniter/system"
)

// FiltersConfig declares filter aliases and global execution groups for the app.
type FiltersConfig struct {
	Aliases      map[string]system.Filter
	GlobalBefore []string
	GlobalAfter  []string
}

// DefaultFilters returns the application filter aliases and default global filters.
func DefaultFilters(appConfig Config, sharedStore system.SharedRateLimitStore) FiltersConfig {
	authService := shield.NewService(appConfig.Auth, nil)
	trustedProxies := appConfig.Security.TrustedProxyNetworks
	loginLimiter := system.NewRateLimitFilter(appConfig.Security.LoginRateLimit, appConfig.Security.RateLimitWindow)
	registerLimiter := system.NewRateLimitFilter(appConfig.Security.RegisterRateLimit, appConfig.Security.RateLimitWindow)
	avatarLimiter := system.NewRateLimitFilter(appConfig.Security.AvatarRateLimit, appConfig.Security.RateLimitWindow)
	loginLimiter.Namespace = "login"
	registerLimiter.Namespace = "register"
	avatarLimiter.Namespace = "avatar"

	aliases := map[string]system.Filter{
		"auth":         shield.AuthFilter{Service: authService},
		"session-auth": system.AuthFilter{},
		"csrf":         &system.CSRFFilter{MaxMultipartBytes: appConfig.Security.MultipartMaxBytes},
		"security-headers": system.SecurityHeadersFilter{
			ContentSecurityPolicy: appConfig.Security.ContentSecurityPolicy,
		},
		"rate:login":    loginLimiter,
		"rate:register": registerLimiter,
		"rate:avatar":   avatarLimiter,
	}
	for _, permission := range []string{"users.view", "users.create", "users.edit", "users.delete"} {
		aliases["permission:"+permission] = shield.PermissionFilter{
			Service:    authService,
			Permission: permission,
		}
	}
	for _, group := range []string{"user", "admin", "superadmin"} {
		aliases["group:"+group] = shield.GroupFilter{Service: authService, Group: group}
	}
	for _, limiter := range []*system.RateLimitFilter{loginLimiter, registerLimiter, avatarLimiter} {
		limiter.TrustedProxies = trustedProxies
		limiter.SharedStore = sharedStore
	}

	before := []string{"security-headers", "csrf"}
	after := []string{"csrf"}
	if appConfig.Security.CORSOrigins != "" {
		aliases["cors"] = &system.CorsFilter{
			AllowOrigins:     appConfig.Security.CORSOrigins,
			AllowCredentials: appConfig.Security.CORSCredentials,
		}
		before = []string{"security-headers", "cors", "csrf"}
		after = append([]string{"cors"}, after...)
	}

	return FiltersConfig{
		Aliases:      aliases,
		GlobalBefore: before,
		GlobalAfter:  after,
	}
}

// Register installs aliases and global filter groups on the router.
func (filters FiltersConfig) Register(router *system.Router) error {
	if router == nil {
		return fmt.Errorf("filter router is required")
	}
	for name, filter := range filters.Aliases {
		if name == "" || filter == nil {
			return fmt.Errorf("filter alias name and implementation are required")
		}
	}
	for _, name := range filters.GlobalBefore {
		if _, exists := filters.Aliases[name]; !exists {
			return fmt.Errorf("global before filter %q has no alias", name)
		}
	}
	for _, name := range filters.GlobalAfter {
		if _, exists := filters.Aliases[name]; !exists {
			return fmt.Errorf("global after filter %q has no alias", name)
		}
	}
	for name, filter := range filters.Aliases {
		router.RegisterFilter(name, filter)
	}
	for _, name := range filters.GlobalBefore {
		router.RegisterGlobalBeforeFilter(name)
	}
	for _, name := range filters.GlobalAfter {
		router.RegisterGlobalAfterFilter(name)
	}
	return nil
}
