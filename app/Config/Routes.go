package config

import (
	controllers "goigniter/app/Controllers"
	shield "goigniter/app/Shield"
	documentation "goigniter/docs"
	"goigniter/system"
)

// Routes explicitly registers application routes.
func Routes(router *system.Router) {
	RegisterRoutes(router, Config{})
}

func RegisterRoutes(router *system.Router, appConfig Config) {
	home := &controllers.HomeController{}
	newAuthController := func(provider string) *controllers.AuthController {
		return &controllers.AuthController{
			Service:       shield.NewService(appConfig.Auth, nil),
			OAuthProvider: provider,
		}
	}
	adminAuthHandler := func(action func(*controllers.AuthController)) func(*system.BaseController) {
		return func(base *system.BaseController) {
			auth := newAuthController("")
			auth.BaseController = *base
			action(auth)
		}
	}
	avatarDirectory := appConfig.Security.AvatarUploadDirectory
	if avatarDirectory == "" {
		avatarDirectory = "writable/uploads/avatars"
	}
	profile := &controllers.ProfileController{
		AvatarUploadDirectory: avatarDirectory,
		Storage:               system.LocalUploadStorage{Directory: avatarDirectory},
		AvatarPolicy: controllers.AvatarUploadPolicy{
			MaxBytes:         appConfig.Security.AvatarMaxBytes,
			AllowedMIMETypes: appConfig.Security.AvatarAllowedMIMETypes,
			MaxWidth:         appConfig.Security.AvatarMaxWidth,
			MaxHeight:        appConfig.Security.AvatarMaxHeight,
			MaxPixels:        appConfig.Security.AvatarMaxPixels,
		},
	}

	router.Get("/", func(base *system.BaseController) {
		home.BaseController = *base
		home.Index()
	})

	router.Get("/docs", func(base *system.BaseController) {
		documentation.ServeIndex(base.Writer, base.Request)
	})
	router.Get("/index_id.html", func(base *system.BaseController) {
		documentation.ServeIndonesian(base.Writer, base.Request)
	})
	router.Get("/index.html", func(base *system.BaseController) {
		documentation.ServeIndex(base.Writer, base.Request)
	})

	router.Get("/users/:id", func(base *system.BaseController) {
		home.BaseController = *base
		home.Show(base.Param("id"))
	})

	router.Get("/login", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.ShowLogin()
	})

	router.Get("/register", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.ShowRegister()
	})

	router.Post("/login", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.Login()
	}, "rate:login")

	router.Post("/register", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.Register()
	}, "rate:register")

	router.Post("/logout", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.Logout()
	}, "session-auth")

	router.Get("/auth/verify", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.VerifyEmail()
	})

	router.Post("/auth/verification", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.ResendVerification()
	}, "rate:register")

	router.Post("/auth/forgot-password", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.ForgotPassword()
	}, "rate:register")

	router.Get("/auth/reset-password", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.ShowResetPassword()
	})

	router.Post("/auth/reset-password", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.ResetPassword()
	}, "rate:register")

	router.Post("/auth/tokens", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.CreateAccessToken()
	}, "session-auth")

	router.Post("/auth/tokens/revoke", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.RevokeAccessToken()
	}, "session-auth")

	router.Get("/auth/groups", adminAuthHandler((*controllers.AuthController).ListGroups), "auth", "group:superadmin", "permission:users.edit")
	router.Post("/auth/groups", adminAuthHandler((*controllers.AuthController).CreateGroup), "auth", "group:superadmin", "permission:users.edit")
	router.Get("/auth/permissions", adminAuthHandler((*controllers.AuthController).ListPermissions), "auth", "group:superadmin", "permission:users.edit")
	router.Post("/auth/permissions", adminAuthHandler((*controllers.AuthController).CreatePermission), "auth", "group:superadmin", "permission:users.edit")
	router.Post("/auth/users/:id/groups", adminAuthHandler((*controllers.AuthController).AssignUserGroup), "auth", "group:superadmin", "permission:users.edit")
	router.Post("/auth/users/:id/groups/revoke", adminAuthHandler((*controllers.AuthController).RevokeUserGroup), "auth", "group:superadmin", "permission:users.edit")
	router.Post("/auth/groups/permissions", adminAuthHandler((*controllers.AuthController).AssignGroupPermission), "auth", "group:superadmin", "permission:users.edit")
	router.Post("/auth/groups/permissions/revoke", adminAuthHandler((*controllers.AuthController).RevokeGroupPermission), "auth", "group:superadmin", "permission:users.edit")
	router.Post("/auth/users/:id/permissions", adminAuthHandler((*controllers.AuthController).AssignUserPermission), "auth", "group:superadmin", "permission:users.edit")
	router.Post("/auth/users/:id/permissions/revoke", adminAuthHandler((*controllers.AuthController).RevokeUserPermission), "auth", "group:superadmin", "permission:users.edit")

	router.Get("/api/me", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.APIUser()
	}, "auth")

	router.Get("/account/security", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.ShowSecurity()
	}, "session-auth")

	router.Post("/auth/mfa/verify", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.VerifyMFA()
	}, "rate:login")

	if appConfig.Auth.MFAEnabled {
		router.Post("/auth/mfa/enroll", func(base *system.BaseController) {
			auth := newAuthController("")
			auth.BaseController = *base
			auth.BeginMFAEnrollment()
		}, "session-auth")
		router.Post("/auth/mfa/confirm", func(base *system.BaseController) {
			auth := newAuthController("")
			auth.BaseController = *base
			auth.ConfirmMFAEnrollment()
		}, "session-auth")
		router.Post("/auth/mfa/disable", func(base *system.BaseController) {
			auth := newAuthController("")
			auth.BaseController = *base
			auth.DisableMFA()
		}, "session-auth")
	}

	if appConfig.Auth.Google.Enabled() {
		router.Get("/auth/oauth/google", func(base *system.BaseController) {
			auth := newAuthController("google")
			auth.BaseController = *base
			auth.StartOAuth()
		})
		router.Get("/auth/oauth/google/callback", func(base *system.BaseController) {
			auth := newAuthController("google")
			auth.BaseController = *base
			auth.OAuthCallback()
		})
	}
	if appConfig.Auth.OIDC.Enabled() {
		router.Get("/auth/oauth/oidc", func(base *system.BaseController) {
			auth := newAuthController("oidc")
			auth.BaseController = *base
			auth.StartOAuth()
		})
		router.Get("/auth/oauth/oidc/callback", func(base *system.BaseController) {
			auth := newAuthController("oidc")
			auth.BaseController = *base
			auth.OAuthCallback()
		})
	}

	router.Post("/users", func(base *system.BaseController) {
		auth := newAuthController("")
		auth.BaseController = *base
		auth.Register()
	}, "auth", "permission:users.create")

	router.Get("/profile", func(base *system.BaseController) {
		profile.BaseController = *base
		profile.Show()
	}, "session-auth")

	router.Post("/profile/avatar", func(base *system.BaseController) {
		profile.BaseController = *base
		profile.UpdateAvatar()
	}, "session-auth", "rate:avatar")

	router.Get("/profile/avatar", func(base *system.BaseController) {
		profile.BaseController = *base
		profile.Avatar()
	}, "session-auth")
}
