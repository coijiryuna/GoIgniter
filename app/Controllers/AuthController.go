package controllers

import (
	"errors"
	"goigniter/app/Shield"
	"goigniter/system"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// AuthController exposes Shield-compatible authentication endpoints.
type AuthController struct {
	system.BaseController
	Service       *shield.Service
	OAuthProvider string
}

var registrationRequestRules = map[string]system.FieldRules{
	"name": {
		Label:     "Nama",
		Required:  true,
		MaxBytes:  255,
		TrimSpace: true,
	},
	"email": {
		Label:     "Email",
		Required:  true,
		Email:     true,
		MaxBytes:  255,
		TrimSpace: true,
	},
	"password": {
		Label:    "Password",
		Required: true,
		MinBytes: 12,
		MaxBytes: 72,
	},
}

func (a *AuthController) ShowLogin() {
	_ = a.RenderView("login.html", map[string]any{
		"CSRFToken":          system.CSRFTokenFromRequest(a.Request),
		"MFAChallenge":       a.Request.URL.Query().Get("mfa") == "required",
		"EmailVerification":  a.service().Config.EmailVerificationRequired,
		"GoogleOAuthEnabled": a.service().Config.Google.Enabled(),
		"OIDCOAuthEnabled":   a.service().Config.OIDC.Enabled(),
		"Notice":             loginNotice(a.Request.URL.Query().Get("notice")),
		"Error":              loginError(a.Request.URL.Query().Get("error")),
	})
}

func (a *AuthController) ShowRegister() {
	_ = a.RenderView("register.html", map[string]any{
		"CSRFToken":   system.CSRFTokenFromRequest(a.Request),
		"Error":       registrationError(a.Request.URL.Query().Get("error")),
		"Name":        "",
		"Email":       "",
		"FormError":   "",
		"FieldErrors": map[string]string{},
	})
}

func (a *AuthController) Register() {
	validator := system.NewValidator()
	values, err := validator.ValidateRequest(a.Request, registrationRequestRules)
	if err != nil {
		a.respondValidation(http.StatusBadRequest, system.ValidationErrors{
			Form:   "Format permintaan tidak valid atau tidak didukung.",
			Fields: map[string]string{},
		}, nil)
		return
	}
	if !validator.Passes() {
		a.respondValidation(http.StatusUnprocessableEntity, validator.Result(), values)
		return
	}

	user, verificationToken, err := a.service().Register(
		values["name"],
		values["email"],
		values["password"],
	)
	if err != nil {
		if strings.Contains(err.Error(), "email address") || strings.Contains(err.Error(), "password") || strings.Contains(err.Error(), "name") {
			a.respond(http.StatusBadRequest, map[string]string{"error": err.Error()}, "/register?error=invalid")
			return
		}
		slog.Error("register: Shield registration failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		a.respond(http.StatusServiceUnavailable, map[string]string{"error": "Registrasi gagal sementara"}, "/register?error=unavailable")
		return
	}
	if a.service().Config.EmailVerificationRequired {
		if err := a.service().SendVerificationToken(user, verificationToken); err != nil {
			slog.Error("register: verification email failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
			a.respond(http.StatusServiceUnavailable, map[string]string{"error": "Akun dibuat, tetapi email verifikasi belum dapat dikirim"}, "/login?notice=email_retry")
			return
		}
	}

	notice := "/login?notice=registered"
	if a.service().Config.EmailVerificationRequired {
		notice = "/login?notice=check_email"
	}
	a.respond(http.StatusCreated, map[string]string{"message": "Registrasi berhasil"}, notice)
}

func (a *AuthController) Login() {
	email := strings.TrimSpace(a.Request.FormValue("email"))
	password := a.Request.FormValue("password")
	if email == "" || password == "" {
		a.respond(http.StatusBadRequest, map[string]string{"error": "Email dan password wajib diisi"}, "/login?error=credentials")
		return
	}
	attempts := system.DefaultAuthAttemptProtector()
	blocked, cooldown, err := attempts.Check(email)
	if err != nil {
		slog.Error("login: cooldown store unavailable", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		a.respond(http.StatusServiceUnavailable, map[string]string{"error": "Layanan sementara tidak tersedia"}, "/login?error=unavailable")
		return
	}
	if blocked {
		a.Writer.Header().Set("Retry-After", strconv.Itoa(int(cooldown.Seconds())+1))
		a.respond(http.StatusTooManyRequests, map[string]string{"error": "Terlalu banyak percobaan. Coba lagi nanti."}, "/login?error=rate_limit")
		return
	}

	user, mfaRequired, err := a.service().AuthenticatePassword(email, password)
	if errors.Is(err, shield.ErrInvalidCredentials) {
		if recordErr := attempts.RecordFailureChecked(email); recordErr != nil {
			slog.Error("login: cooldown update failed", "request_id", system.RequestIDFromRequest(a.Request), "error", recordErr)
			a.respond(http.StatusServiceUnavailable, map[string]string{"error": "Layanan sementara tidak tersedia"}, "/login?error=unavailable")
			return
		}
		a.respond(http.StatusUnauthorized, map[string]string{"error": "Email atau password salah"}, "/login?error=login")
		return
	}
	if err != nil {
		slog.Error("login: Shield authentication failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		a.respond(http.StatusServiceUnavailable, map[string]string{"error": "Layanan sementara tidak tersedia"}, "/login?error=unavailable")
		return
	}
	if a.service().Config.EmailVerificationRequired && !user.EmailVerified {
		a.respond(http.StatusForbidden, map[string]string{"error": "Verifikasi email diperlukan sebelum login"}, "/login?error=verification")
		return
	}
	if err := attempts.ResetChecked(email); err != nil {
		slog.Error("login: cooldown reset failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		a.respond(http.StatusServiceUnavailable, map[string]string{"error": "Layanan sementara tidak tersedia"}, "/login?error=unavailable")
		return
	}

	sessions := system.DefaultServerSessions()
	if err := sessions.Regenerate(a.Writer, a.Request); err != nil {
		a.respond(http.StatusInternalServerError, map[string]string{"error": "Gagal membuat sesi"}, "/login?error=unavailable")
		return
	}
	if mfaRequired {
		if err := sessions.Set(a.Writer, a.Request, "pending_mfa_user_id", strconv.FormatInt(user.ID, 10)); err != nil {
			a.respond(http.StatusInternalServerError, map[string]string{"error": "Gagal menyimpan status login"}, "/login?error=unavailable")
			return
		}
		a.respond(http.StatusAccepted, map[string]any{"message": "Masukkan kode autentikator", "mfa_required": true}, "/login?mfa=required")
		return
	}
	if err := sessions.Set(a.Writer, a.Request, "user_id", strconv.FormatInt(user.ID, 10)); err != nil {
		a.respond(http.StatusInternalServerError, map[string]string{"error": "Gagal menyimpan sesi"}, "/login?error=unavailable")
		return
	}
	a.respond(http.StatusOK, map[string]string{"message": "Login berhasil", "user": user.Name}, "/profile")
}

func (a *AuthController) Logout() {
	if err := system.DefaultServerSessions().Destroy(a.Writer, a.Request); err != nil {
		slog.Error("logout: session destruction failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		_ = a.JSON(http.StatusInternalServerError, map[string]string{"error": "Gagal mengakhiri sesi"})
		return
	}
	a.respond(http.StatusOK, map[string]string{"message": "Logout berhasil"}, "/login?notice=logged_out")
}

func (a *AuthController) VerifyEmail() {
	if err := a.service().VerifyEmail(a.Request.URL.Query().Get("token")); err != nil {
		if errors.Is(err, shield.ErrInvalidToken) {
			_ = a.JSON(http.StatusBadRequest, map[string]string{"error": "Tautan verifikasi tidak valid atau kedaluwarsa"})
			return
		}
		slog.Error("email verification failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		_ = a.JSON(http.StatusServiceUnavailable, map[string]string{"error": "Verifikasi email gagal sementara"})
		return
	}
	http.Redirect(a.Writer, a.Request, "/login?notice=verified", http.StatusSeeOther)
}

func (a *AuthController) ResendVerification() {
	err := a.service().SendVerificationEmail(a.Request.FormValue("email"))
	if errors.Is(err, shield.ErrInvalidCredentials) || err == nil {
		a.respond(http.StatusOK, map[string]string{"message": "Jika akun tersedia, email verifikasi akan dikirim"}, "/login?notice=email_sent")
		return
	}
	slog.Error("verification email request failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
	a.respond(http.StatusServiceUnavailable, map[string]string{"error": "Email verifikasi belum dapat dikirim"}, "/login?error=unavailable")
}

func (a *AuthController) ForgotPassword() {
	err := a.service().SendPasswordResetEmail(a.Request.FormValue("email"))
	if errors.Is(err, shield.ErrInvalidCredentials) || err == nil {
		a.respond(http.StatusOK, map[string]string{"message": "Jika akun tersedia, instruksi reset akan dikirim"}, "/login?notice=email_sent")
		return
	}
	slog.Error("password reset email request failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
	a.respond(http.StatusServiceUnavailable, map[string]string{"error": "Email reset belum dapat dikirim"}, "/login?error=unavailable")
}

func (a *AuthController) ShowResetPassword() {
	_ = a.RenderView("reset_password.html", map[string]any{
		"CSRFToken": system.CSRFTokenFromRequest(a.Request),
		"Token":     a.Request.URL.Query().Get("token"),
		"Error":     resetError(a.Request.URL.Query().Get("error")),
	})
}

func (a *AuthController) ResetPassword() {
	if err := a.service().ResetPassword(a.Request.FormValue("token"), a.Request.FormValue("password")); err != nil {
		if errors.Is(err, shield.ErrInvalidToken) || strings.Contains(err.Error(), "password") {
			redirect := "/auth/reset-password?error=invalid&token=" + url.QueryEscape(a.Request.FormValue("token"))
			a.respond(http.StatusBadRequest, map[string]string{"error": err.Error()}, redirect)
			return
		}
		slog.Error("password reset failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		redirect := "/auth/reset-password?error=unavailable&token=" + url.QueryEscape(a.Request.FormValue("token"))
		a.respond(http.StatusServiceUnavailable, map[string]string{"error": "Reset password gagal sementara"}, redirect)
		return
	}
	a.respond(http.StatusOK, map[string]string{"message": "Password berhasil diperbarui"}, "/login?notice=password_reset")
}

func (a *AuthController) VerifyMFA() {
	sessions := system.DefaultServerSessions()
	pendingValue, exists, err := sessions.Get(a.Request, "pending_mfa_user_id")
	if err != nil || !exists {
		a.respond(http.StatusUnauthorized, map[string]string{"error": "Sesi MFA tidak tersedia"}, "/login?error=mfa")
		return
	}
	userID, err := strconv.ParseInt(pendingValue, 10, 64)
	if err != nil || userID < 1 {
		a.respond(http.StatusUnauthorized, map[string]string{"error": "Sesi MFA tidak valid"}, "/login?error=mfa")
		return
	}
	valid, err := a.service().VerifyMFA(userID, a.Request.FormValue("code"))
	if err != nil {
		slog.Error("MFA verification failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		_ = a.JSON(http.StatusServiceUnavailable, map[string]string{"error": "Layanan MFA sementara tidak tersedia"})
		return
	}
	if !valid {
		a.respond(http.StatusUnauthorized, map[string]string{"error": "Kode MFA tidak valid"}, "/login?mfa=required&error=mfa")
		return
	}
	if err := sessions.Regenerate(a.Writer, a.Request); err != nil {
		_ = a.JSON(http.StatusInternalServerError, map[string]string{"error": "Gagal membuat sesi"})
		return
	}
	if err := sessions.Set(a.Writer, a.Request, "user_id", strconv.FormatInt(userID, 10)); err != nil {
		_ = a.JSON(http.StatusInternalServerError, map[string]string{"error": "Gagal menyimpan sesi"})
		return
	}
	a.respond(http.StatusOK, map[string]string{"message": "Login berhasil"}, "/profile")
}

func (a *AuthController) BeginMFAEnrollment() {
	userID, ok := a.sessionUserID()
	if !ok {
		_ = a.JSON(http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	user, err := a.service().GetUserByID(userID)
	if err != nil {
		slog.Error("MFA enrollment user lookup failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		_ = a.JSON(http.StatusServiceUnavailable, map[string]string{"error": "Layanan sementara tidak tersedia"})
		return
	}
	secret, otpURL, err := a.service().BeginMFAEnrollment(userID, user.Email, a.Request.FormValue("current_code"))
	if err != nil {
		slog.Error("MFA enrollment failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		if strings.Contains(err.Error(), "current authenticator code is required") {
			a.respond(http.StatusBadRequest, map[string]string{"error": err.Error()}, "/account/security?error=mfa_current")
			return
		}
		a.respond(http.StatusServiceUnavailable, map[string]string{"error": "MFA tidak tersedia"}, "/account/security?error=mfa_setup")
		return
	}
	if a.acceptsHTML() {
		a.Writer.Header().Set("Cache-Control", "no-store")
		_ = a.RenderView("mfa_enrollment.html", map[string]string{
			"CSRFToken": system.CSRFTokenFromRequest(a.Request),
			"Secret":    secret,
			"OTPURL":    otpURL,
		})
		return
	}
	_ = a.JSON(http.StatusOK, map[string]string{"secret": secret, "otpauth_url": otpURL})
}

func (a *AuthController) ConfirmMFAEnrollment() {
	userID, ok := a.sessionUserID()
	if !ok {
		_ = a.JSON(http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	codes, err := a.service().ConfirmMFAEnrollment(userID, a.Request.FormValue("code"))
	if err != nil {
		a.respond(http.StatusBadRequest, map[string]string{"error": err.Error()}, "/account/security?error=mfa_confirm")
		return
	}
	if a.acceptsHTML() {
		a.Writer.Header().Set("Cache-Control", "no-store")
		_ = a.RenderView("mfa_recovery.html", map[string]any{
			"CSRFToken": system.CSRFTokenFromRequest(a.Request),
			"Codes":     codes,
		})
		return
	}
	_ = a.JSON(http.StatusOK, map[string]any{"message": "MFA aktif", "recovery_codes": codes})
}

func (a *AuthController) DisableMFA() {
	userID, ok := a.sessionUserID()
	if !ok {
		_ = a.JSON(http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	if err := a.service().DisableMFA(userID, a.Request.FormValue("code")); err != nil {
		a.respond(http.StatusBadRequest, map[string]string{"error": err.Error()}, "/account/security?error=mfa_disable")
		return
	}
	a.respond(http.StatusOK, map[string]string{"message": "MFA dinonaktifkan"}, "/account/security?notice=mfa_disabled")
}

func (a *AuthController) CreateAccessToken() {
	userID, ok := a.sessionUserID()
	if !ok {
		_ = a.JSON(http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	scopes := strings.Split(a.Request.FormValue("scopes"), ",")
	token, err := a.service().CreateAccessToken(userID, a.Request.FormValue("name"), scopes)
	if err != nil {
		_ = a.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	_ = a.JSON(http.StatusCreated, map[string]any{"token": token.Value, "expires_at": token.ExpiresAt})
}

func (a *AuthController) RevokeAccessToken() {
	userID, ok := a.sessionUserID()
	if !ok {
		_ = a.JSON(http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	if err := a.service().RevokeAccessToken(userID, a.Request.FormValue("token")); err != nil {
		_ = a.JSON(http.StatusBadRequest, map[string]string{"error": "Token tidak valid"})
		return
	}
	_ = a.JSON(http.StatusOK, map[string]string{"message": "Token dicabut"})
}

func (a *AuthController) ListGroups() {
	groups, err := a.service().ListGroups()
	if err != nil {
		a.authorizationFailure("list groups", err)
		return
	}
	_ = a.JSON(http.StatusOK, map[string]any{"groups": groups})
}

func (a *AuthController) CreateGroup() {
	if err := a.service().CreateGroup(a.Request.FormValue("name"), a.Request.FormValue("description")); err != nil {
		a.authorizationFailure("create group", err)
		return
	}
	_ = a.JSON(http.StatusCreated, map[string]string{"message": "Grup dibuat"})
}

func (a *AuthController) ListPermissions() {
	permissions, err := a.service().ListPermissions()
	if err != nil {
		a.authorizationFailure("list permissions", err)
		return
	}
	_ = a.JSON(http.StatusOK, map[string]any{"permissions": permissions})
}

func (a *AuthController) CreatePermission() {
	if err := a.service().CreatePermission(a.Request.FormValue("name"), a.Request.FormValue("description")); err != nil {
		a.authorizationFailure("create permission", err)
		return
	}
	_ = a.JSON(http.StatusCreated, map[string]string{"message": "Permission dibuat"})
}

func (a *AuthController) AssignUserGroup() {
	userID, ok := a.pathUserID()
	if !ok {
		_ = a.JSON(http.StatusBadRequest, map[string]string{"error": "ID user tidak valid"})
		return
	}
	if err := a.service().AddUserToGroup(userID, a.Request.FormValue("group")); err != nil {
		a.authorizationFailure("assign user group", err)
		return
	}
	_ = a.JSON(http.StatusOK, map[string]string{"message": "Grup ditambahkan"})
}

func (a *AuthController) RevokeUserGroup() {
	userID, ok := a.pathUserID()
	if !ok {
		_ = a.JSON(http.StatusBadRequest, map[string]string{"error": "ID user tidak valid"})
		return
	}
	if err := a.service().RemoveUserFromGroup(userID, a.Request.FormValue("group")); err != nil {
		a.authorizationFailure("remove user group", err)
		return
	}
	_ = a.JSON(http.StatusOK, map[string]string{"message": "Grup dihapus"})
}

func (a *AuthController) AssignGroupPermission() {
	if err := a.service().GrantPermissionToGroup(a.Request.FormValue("group"), a.Request.FormValue("permission")); err != nil {
		a.authorizationFailure("assign group permission", err)
		return
	}
	_ = a.JSON(http.StatusOK, map[string]string{"message": "Permission ditambahkan"})
}

func (a *AuthController) RevokeGroupPermission() {
	if err := a.service().RevokePermissionFromGroup(a.Request.FormValue("group"), a.Request.FormValue("permission")); err != nil {
		a.authorizationFailure("revoke group permission", err)
		return
	}
	_ = a.JSON(http.StatusOK, map[string]string{"message": "Permission dihapus"})
}

func (a *AuthController) AssignUserPermission() {
	userID, ok := a.pathUserID()
	if !ok {
		_ = a.JSON(http.StatusBadRequest, map[string]string{"error": "ID user tidak valid"})
		return
	}
	if err := a.service().GrantPermissionToUser(userID, a.Request.FormValue("permission")); err != nil {
		a.authorizationFailure("assign user permission", err)
		return
	}
	_ = a.JSON(http.StatusOK, map[string]string{"message": "Permission ditambahkan"})
}

func (a *AuthController) RevokeUserPermission() {
	userID, ok := a.pathUserID()
	if !ok {
		_ = a.JSON(http.StatusBadRequest, map[string]string{"error": "ID user tidak valid"})
		return
	}
	if err := a.service().RevokePermissionFromUser(userID, a.Request.FormValue("permission")); err != nil {
		a.authorizationFailure("revoke user permission", err)
		return
	}
	_ = a.JSON(http.StatusOK, map[string]string{"message": "Permission dihapus"})
}

func (a *AuthController) StartOAuth() {
	authURL, err := a.service().BeginOAuth(a.OAuthProvider, a.Writer, a.Request)
	if err != nil {
		slog.Error("OAuth start failed", "provider", a.OAuthProvider, "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		_ = a.JSON(http.StatusServiceUnavailable, map[string]string{"error": "OAuth provider tidak tersedia"})
		return
	}
	http.Redirect(a.Writer, a.Request, authURL, http.StatusTemporaryRedirect)
}

func (a *AuthController) OAuthCallback() {
	user, err := a.service().OAuthCallback(a.OAuthProvider, a.Writer, a.Request)
	if err != nil {
		slog.Error("OAuth callback failed", "provider", a.OAuthProvider, "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		_ = a.JSON(http.StatusUnauthorized, map[string]string{"error": "Login OAuth gagal"})
		return
	}
	enabled, err := a.service().IsMFAEnabled(user.ID)
	if err != nil {
		_ = a.JSON(http.StatusServiceUnavailable, map[string]string{"error": "Layanan MFA sementara tidak tersedia"})
		return
	}
	if enabled {
		sessions := system.DefaultServerSessions()
		if err := sessions.Regenerate(a.Writer, a.Request); err != nil {
			_ = a.JSON(http.StatusInternalServerError, map[string]string{"error": "Gagal membuat sesi"})
			return
		}
		if err := sessions.Set(a.Writer, a.Request, "pending_mfa_user_id", strconv.FormatInt(user.ID, 10)); err != nil {
			_ = a.JSON(http.StatusInternalServerError, map[string]string{"error": "Gagal menyimpan status login"})
			return
		}
		http.Redirect(a.Writer, a.Request, "/login?mfa=required", http.StatusSeeOther)
		return
	}
	if err := system.DefaultServerSessions().Regenerate(a.Writer, a.Request); err != nil {
		_ = a.JSON(http.StatusInternalServerError, map[string]string{"error": "Gagal membuat sesi"})
		return
	}
	if err := system.DefaultServerSessions().Set(a.Writer, a.Request, "user_id", strconv.FormatInt(user.ID, 10)); err != nil {
		_ = a.JSON(http.StatusInternalServerError, map[string]string{"error": "Gagal menyimpan sesi"})
		return
	}
	http.Redirect(a.Writer, a.Request, "/profile", http.StatusSeeOther)
}

func (a *AuthController) APIUser() {
	principal, exists := shield.PrincipalFromRequest(a.Request)
	if !exists {
		_ = a.JSON(http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	user, err := a.service().GetUserByID(principal.UserID)
	if err != nil {
		_ = a.JSON(http.StatusServiceUnavailable, map[string]string{"error": "Layanan sementara tidak tersedia"})
		return
	}
	_ = a.JSON(http.StatusOK, map[string]any{"id": user.ID, "name": user.Name, "email": user.Email})
}

func (a *AuthController) ShowSecurity() {
	userID, ok := a.sessionUserID()
	if !ok {
		_ = a.JSON(http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	enabled, err := a.service().IsMFAEnabled(userID)
	if err != nil {
		slog.Error("MFA status lookup failed", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		_ = a.JSON(http.StatusServiceUnavailable, map[string]string{"error": "Layanan MFA sementara tidak tersedia"})
		return
	}
	_ = a.RenderView("security.html", map[string]any{
		"CSRFToken":     system.CSRFTokenFromRequest(a.Request),
		"MFAConfigured": a.service().Config.MFAEnabled,
		"MFAActive":     enabled,
		"Notice":        securityNotice(a.Request.URL.Query().Get("notice")),
		"Error":         securityError(a.Request.URL.Query().Get("error")),
	})
}

func (a *AuthController) sessionUserID() (int64, bool) {
	value, exists, err := system.DefaultServerSessions().Get(a.Request, "user_id")
	if err != nil || !exists {
		return 0, false
	}
	userID, err := strconv.ParseInt(value, 10, 64)
	return userID, err == nil && userID > 0
}

func (a *AuthController) pathUserID() (int64, bool) {
	userID, err := strconv.ParseInt(a.BaseController.Param("id"), 10, 64)
	return userID, err == nil && userID > 0
}

func (a *AuthController) authorizationFailure(operation string, err error) {
	message := err.Error()
	if strings.HasPrefix(message, "invalid ") ||
		strings.Contains(message, "does not exist") ||
		strings.Contains(message, "required") {
		_ = a.JSON(http.StatusBadRequest, map[string]string{"error": "Data grup atau permission tidak valid"})
		return
	}
	slog.Error("Shield authorization management failed", "operation", operation, "request_id", system.RequestIDFromRequest(a.Request), "error", err)
	_ = a.JSON(http.StatusServiceUnavailable, map[string]string{"error": "Layanan otorisasi sementara tidak tersedia"})
}

func (a *AuthController) service() *shield.Service {
	if a.Service == nil {
		a.Service = shield.NewService(shield.Config{}, nil)
	}
	if a.Request == nil {
		return a.Service
	}
	return a.Service.WithContext(a.Request.Context())
}

func (a *AuthController) respond(status int, payload any, redirect string) {
	if redirect != "" && a.acceptsHTML() {
		http.Redirect(a.Writer, a.Request, redirect, http.StatusSeeOther)
		return
	}
	_ = a.JSON(status, payload)
}

func (a *AuthController) respondValidation(status int, validation system.ValidationErrors, values map[string]string) {
	if validation.Fields == nil {
		validation.Fields = map[string]string{}
	}
	if a.acceptsHTML() {
		a.Writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		a.Writer.Header().Set("Cache-Control", "no-store")
		a.Writer.WriteHeader(status)
		if err := a.RenderView("register.html", map[string]any{
			"CSRFToken":   system.CSRFTokenFromRequest(a.Request),
			"Name":        values["name"],
			"Email":       values["email"],
			"FormError":   validation.Form,
			"FieldErrors": validation.Fields,
		}); err != nil {
			slog.Error("register: failed to render validation response", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
		}
		return
	}
	if err := a.JSON(status, validation); err != nil {
		slog.Error("register: failed to encode validation response", "request_id", system.RequestIDFromRequest(a.Request), "error", err)
	}
}

func (a *AuthController) acceptsHTML() bool {
	return strings.Contains(a.Request.Header.Get("Accept"), "text/html")
}

func loginNotice(code string) string {
	switch code {
	case "registered":
		return "Registrasi berhasil. Silakan login."
	case "verified":
		return "Email berhasil diverifikasi. Silakan login."
	case "check_email":
		return "Akun dibuat. Periksa email untuk verifikasi sebelum login."
	case "email_sent":
		return "Jika akun tersedia, instruksi akan dikirim melalui email."
	case "password_reset":
		return "Password berhasil diperbarui. Silakan login."
	case "logged_out":
		return "Anda telah logout."
	case "email_retry":
		return "Akun dibuat, tetapi email belum dapat dikirim. Silakan minta verifikasi ulang."
	default:
		return ""
	}
}

func loginError(code string) string {
	switch code {
	case "credentials":
		return "Email dan password wajib diisi."
	case "rate_limit":
		return "Terlalu banyak percobaan. Coba lagi nanti."
	case "login":
		return "Email atau password salah."
	case "verification":
		return "Verifikasi email diperlukan sebelum login."
	case "unavailable":
		return "Layanan sementara tidak tersedia. Coba lagi nanti."
	case "mfa":
		return "Kode autentikator tidak valid atau sesi MFA berakhir."
	default:
		return ""
	}
}

func registrationError(code string) string {
	switch code {
	case "invalid":
		return "Periksa kembali nama, email, dan password (12–72 byte)."
	case "unavailable":
		return "Registrasi sementara tidak tersedia. Coba lagi nanti."
	default:
		return ""
	}
}

func resetError(code string) string {
	switch code {
	case "invalid":
		return "Token reset tidak valid/kedaluwarsa atau password tidak memenuhi kebijakan."
	case "unavailable":
		return "Reset password sementara tidak tersedia. Coba lagi."
	default:
		return ""
	}
}

func securityNotice(code string) string {
	if code == "mfa_disabled" {
		return "MFA dinonaktifkan."
	}
	return ""
}

func securityError(code string) string {
	switch code {
	case "mfa_current":
		return "Masukkan kode authenticator yang saat ini aktif untuk mengganti MFA."
	case "mfa_confirm":
		return "Kode authenticator salah atau enrollment kedaluwarsa. Mulai ulang setup MFA."
	case "mfa_disable":
		return "MFA tidak dapat dinonaktifkan. Pastikan kode authenticator/recovery valid."
	case "mfa_setup":
		return "Setup MFA sementara tidak tersedia."
	default:
		return ""
	}
}
