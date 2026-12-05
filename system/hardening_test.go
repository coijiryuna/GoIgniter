package system

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type readSeekCloser struct {
	*bytes.Reader
}

func (readSeekCloser) Close() error { return nil }

func TestServerSessionStoresValuesAndRotatesID(t *testing.T) {
	sessions := NewServerSessionManager()
	firstRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	firstResponse := httptest.NewRecorder()

	if err := sessions.Set(firstResponse, firstRequest, "user_id", "10"); err != nil {
		t.Fatal(err)
	}
	oldCookie := firstResponse.Result().Cookies()[0]
	oldRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	oldRequest.AddCookie(oldCookie)
	if value, ok, err := sessions.Get(oldRequest, "user_id"); err != nil || !ok || value != "10" {
		t.Fatalf("expected session value, got %q, %v", value, ok)
	}

	rotationRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	rotationRequest.AddCookie(oldCookie)
	rotatedResponse := httptest.NewRecorder()
	if err := sessions.Regenerate(rotatedResponse, rotationRequest); err != nil {
		t.Fatal(err)
	}
	if err := sessions.Set(rotatedResponse, rotationRequest, "user_id", "11"); err != nil {
		t.Fatal(err)
	}
	newCookie := rotatedResponse.Result().Cookies()[0]
	if oldCookie.Value == newCookie.Value {
		t.Fatal("session ID should rotate")
	}
	if _, ok, err := sessions.Get(oldRequest, "user_id"); err != nil || ok {
		t.Fatal("old session should be invalidated")
	}

	newRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	newRequest.AddCookie(newCookie)
	if value, ok, err := sessions.Get(newRequest, "user_id"); err != nil || !ok || value != "11" {
		t.Fatalf("expected rotated session, got %q, %v", value, ok)
	}
}

func TestServerSessionExpires(t *testing.T) {
	sessions := NewServerSessionManager()
	sessions.Lifetime = 5 * time.Millisecond
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	if err := sessions.Set(response, request, "key", "value"); err != nil {
		t.Fatal(err)
	}
	cookie := response.Result().Cookies()[0]
	time.Sleep(10 * time.Millisecond)

	expiredRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	expiredRequest.AddCookie(cookie)
	if _, ok, err := sessions.Get(expiredRequest, "key"); err != nil || ok {
		t.Fatal("expired session should not be readable")
	}
}

func TestCSRFFilterUsesSessionBoundToken(t *testing.T) {
	sessions := NewServerSessionManager()
	filter := &CSRFFilter{Sessions: sessions}
	getRequest := httptest.NewRequest(http.MethodGet, "/form", nil)
	getResponse := httptest.NewRecorder()
	if !filter.Before(&RequestContext{Writer: getResponse, Request: getRequest}) {
		t.Fatal("safe request should pass")
	}
	token := CSRFTokenFromRequest(getRequest)
	if token == "" {
		t.Fatal("GET should prepare a CSRF token")
	}
	sessionCookie := getResponse.Result().Cookies()[0]

	form := url.Values{"csrf_token": {token}}
	postRequest := httptest.NewRequest(http.MethodPost, "/form", strings.NewReader(form.Encode()))
	postRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postRequest.AddCookie(sessionCookie)
	if !filter.Before(&RequestContext{Writer: httptest.NewRecorder(), Request: postRequest}) {
		t.Fatal("valid session-bound token should pass")
	}

	badForm := url.Values{"csrf_token": {"wrong"}}
	badRequest := httptest.NewRequest(http.MethodPost, "/form", strings.NewReader(badForm.Encode()))
	badRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badRequest.AddCookie(sessionCookie)
	badResponse := httptest.NewRecorder()
	if filter.Before(&RequestContext{Writer: badResponse, Request: badRequest}) {
		t.Fatal("invalid CSRF token should be rejected")
	}
	if badResponse.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", badResponse.Code)
	}
}

func TestCSRFFilterRejectsOversizedMultipartRequest(t *testing.T) {
	sessions := NewServerSessionManager()
	filter := &CSRFFilter{Sessions: sessions}
	getRequest := httptest.NewRequest(http.MethodGet, "/profile", nil)
	getResponse := httptest.NewRecorder()
	if !filter.Before(&RequestContext{Writer: getResponse, Request: getRequest}) {
		t.Fatal("profile page request should pass")
	}
	cookie := getResponse.Result().Cookies()[0]
	token := CSRFTokenFromRequest(getRequest)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("csrf_token", token); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("avatar", "large.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(part, bytes.NewReader(make([]byte, 6<<20))); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/profile/avatar", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	if filter.Before(&RequestContext{Writer: response, Request: request}) {
		t.Fatal("oversized multipart request should be rejected")
	}
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", response.Code)
	}
	if request.MultipartForm != nil {
		_ = request.MultipartForm.RemoveAll()
	}
}

func TestCSRFFilterUsesConfiguredMultipartLimit(t *testing.T) {
	sessions := NewServerSessionManager()
	filter := &CSRFFilter{Sessions: sessions, MaxMultipartBytes: 1024}
	getRequest := httptest.NewRequest(http.MethodGet, "/profile", nil)
	getResponse := httptest.NewRecorder()
	if !filter.Before(&RequestContext{Writer: getResponse, Request: getRequest}) {
		t.Fatal("profile page request should pass")
	}
	cookie := getResponse.Result().Cookies()[0]
	token := CSRFTokenFromRequest(getRequest)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("csrf_token", token); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("avatar", "large.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(make([]byte, 2048)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/profile/avatar", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	if filter.Before(&RequestContext{Writer: response, Request: request}) {
		t.Fatal("request above the configured multipart limit should be rejected")
	}
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", response.Code)
	}
	if request.MultipartForm != nil {
		_ = request.MultipartForm.RemoveAll()
	}
}

func TestRateLimitRejectsRequestsOverLimit(t *testing.T) {
	filter := NewRateLimitFilter(1, time.Minute)
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.RemoteAddr = "192.0.2.1:1234"
	if !filter.Before(&RequestContext{Writer: httptest.NewRecorder(), Request: request}) {
		t.Fatal("first request should pass")
	}

	response := httptest.NewRecorder()
	if filter.Before(&RequestContext{Writer: response, Request: request}) {
		t.Fatal("request over limit should fail")
	}
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", response.Code)
	}
}

func TestSecurityHeadersFilter(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	filter := SecurityHeadersFilter{}
	if !filter.Before(&RequestContext{Writer: response, Request: request}) {
		t.Fatal("security headers must not block request")
	}
	if response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing nosniff header")
	}
	if response.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("missing CSP")
	}
}

func TestQueryBuilderRejectsInvalidIdentifiers(t *testing.T) {
	db := &DB{driverName: "mysql"}
	if _, err := db.Table("users; DROP TABLE users").Get(); err == nil {
		t.Fatal("invalid table identifier should be rejected")
	}
	if _, err := db.Table("users").Where("email OR 1=1", "x").Get(); err == nil {
		t.Fatal("invalid where column should be rejected")
	}
	if _, err := db.Table("users").Insert(map[string]any{"name; DROP TABLE users": "x"}); err == nil {
		t.Fatal("invalid insert column should be rejected")
	}
}

func TestAuthFilterDoesNotTrustArbitraryAuthorizationHeader(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "unverified")
	response := httptest.NewRecorder()
	if (AuthFilter{}).Before(&RequestContext{Writer: response, Request: request}) {
		t.Fatal("unverified authorization header must not authenticate")
	}
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", response.Code)
	}
}

func TestAuthAttemptProtectorCooldown(t *testing.T) {
	protector := NewAuthAttemptProtector(2, time.Minute)
	if protector.Blocked("user@example.test") {
		t.Fatal("account should not start blocked")
	}
	protector.RecordFailure("USER@example.test")
	if protector.Blocked("user@example.test") {
		t.Fatal("account should not be blocked before limit")
	}
	protector.RecordFailure("user@example.test")
	if !protector.Blocked("user@example.test") {
		t.Fatal("account should be blocked after reaching failure limit")
	}
	protector.Reset("user@example.test")
	if protector.Blocked("user@example.test") {
		t.Fatal("successful login reset should clear the block")
	}
}

func TestTrustedProxyForwardedForIsOnlyUsedForTrustedPeer(t *testing.T) {
	_, trustedNetwork, err := net.ParseCIDR("10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.1.2.3:8000"
	request.Header.Set("X-Forwarded-For", "198.51.100.7, 10.1.2.2")
	if got := clientIPFromRequest(request, []*net.IPNet{trustedNetwork}); got != "198.51.100.7" {
		t.Fatalf("unexpected forwarded client IP: %q", got)
	}

	request.RemoteAddr = "192.0.2.9:8000"
	if got := clientIPFromRequest(request, []*net.IPNet{trustedNetwork}); got != "192.0.2.9" {
		t.Fatalf("untrusted peer must not control forwarded IP, got %q", got)
	}
}

func TestCorsFilterEnforcesOriginAllowlist(t *testing.T) {
	filter := &CorsFilter{AllowOrigins: "https://app.example.test"}
	allowedRequest := httptest.NewRequest(http.MethodOptions, "/", nil)
	allowedRequest.Header.Set("Origin", "https://app.example.test")
	allowedResponse := httptest.NewRecorder()
	if filter.Before(&RequestContext{Writer: allowedResponse, Request: allowedRequest}) {
		t.Fatal("preflight should be handled by the filter")
	}
	if allowedResponse.Code != http.StatusNoContent ||
		allowedResponse.Header().Get("Access-Control-Allow-Origin") != "https://app.example.test" {
		t.Fatalf("allowed origin was not accepted: %d", allowedResponse.Code)
	}

	blockedRequest := httptest.NewRequest(http.MethodOptions, "/", nil)
	blockedRequest.Header.Set("Origin", "https://attacker.example.test")
	blockedResponse := httptest.NewRecorder()
	if filter.Before(&RequestContext{Writer: blockedResponse, Request: blockedRequest}) {
		t.Fatal("unlisted origin should not pass preflight")
	}
	if blockedResponse.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", blockedResponse.Code)
	}
}

func TestRouterHandlesGlobalCorsPreflightBeforeRouteMatch(t *testing.T) {
	router := NewRouter()
	router.RegisterFilter("cors", &CorsFilter{AllowOrigins: "https://app.example.test"})
	router.RegisterGlobalFilter("cors")
	request := httptest.NewRequest(http.MethodOptions, "/route-without-options-handler", nil)
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("expected preflight 204, got %d", response.Code)
	}
}

func TestValidatorRules(t *testing.T) {
	validator := NewValidator()
	validator.Required("name", " ")
	validator.Email("email", "not-an-email")
	validator.MinLen("password", "短い", 3)
	validator.In("role", "root", "reader", "writer")
	if validator.Passes() {
		t.Fatal("invalid values should fail validation")
	}
	if len(validator.Errors) != 4 {
		t.Fatalf("expected 4 validation errors, got %d", len(validator.Errors))
	}

	valid := NewValidator()
	valid.Required("name", "Go")
	valid.Email("email", "user@example.test")
	valid.MinLen("password", "パスワードabcdefghi", 12)
	valid.MaxBytes("password", "valid-password", 72)
	valid.In("role", "reader", "reader", "writer")
	valid.Numeric("age", "32")
	valid.URL("website", "https://example.test")
	valid.Matches("slug", "go-igniter", `^[a-z-]+$`)
	if !valid.Passes() {
		t.Fatalf("expected valid fields, got %v", valid.Errors)
	}
}

func TestValidatorRejectsNonFiniteNumbers(t *testing.T) {
	for _, value := range []string{"NaN", "+Inf", "-Inf"} {
		validator := NewValidator()
		validator.Numeric("amount", value)
		if validator.Passes() {
			t.Errorf("expected %q to be rejected as a numeric value", value)
		}
	}
}

func TestSaveUploadedFileUsesDetectedTypeAndRandomName(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "uploads")
	content := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	file := readSeekCloser{Reader: bytes.NewReader(content)}
	filename, err := SaveUploadedFile(file, &multipart.FileHeader{
		Filename: "../../malicious.php",
		Size:     int64(len(content)),
	}, UploadConfig{
		Directory:        directory,
		MaxBytes:         1024,
		AllowedMIMETypes: []string{"image/png"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(filename) != filename || filepath.Ext(filename) != ".png" {
		t.Fatalf("unsafe generated filename: %q", filename)
	}
	if _, err := os.Stat(filepath.Join(directory, filename)); err != nil {
		t.Fatal(err)
	}
}

func TestSaveUploadedFileRejectsPublicDirectoryAndOversize(t *testing.T) {
	content := []byte("plain text")
	newFile := func() multipart.File {
		return readSeekCloser{Reader: bytes.NewReader(content)}
	}
	header := &multipart.FileHeader{Filename: "file.txt", Size: int64(len(content))}

	if _, err := SaveUploadedFile(newFile(), header, UploadConfig{
		Directory:        "public/uploads",
		MaxBytes:         1024,
		AllowedMIMETypes: []string{"text/plain"},
	}); err == nil {
		t.Fatal("uploads in public directory should be rejected")
	}

	if _, err := SaveUploadedFile(newFile(), header, UploadConfig{
		Directory:        filepath.Join(t.TempDir(), "uploads"),
		MaxBytes:         3,
		AllowedMIMETypes: []string{"text/plain"},
	}); !errors.Is(err, ErrUploadTooLarge) {
		t.Fatal("oversized uploads should be rejected")
	}

	unknownSizeHeader := &multipart.FileHeader{Filename: "file.txt"}
	if _, err := SaveUploadedFile(newFile(), unknownSizeHeader, UploadConfig{
		Directory:        filepath.Join(t.TempDir(), "uploads"),
		MaxBytes:         3,
		AllowedMIMETypes: []string{"text/plain"},
	}); !errors.Is(err, ErrUploadTooLarge) {
		t.Fatal("oversized streams should be rejected even when the declared size is unknown")
	}
}

func TestSaveUploadedFileRejectsUnexpectedMimeType(t *testing.T) {
	err := func() error {
		file := readSeekCloser{Reader: bytes.NewReader([]byte("plain text"))}
		_, err := SaveUploadedFile(file, &multipart.FileHeader{
			Filename: "avatar.png",
			Size:     int64(len("plain text")),
		}, UploadConfig{
			Directory:        filepath.Join(t.TempDir(), "uploads"),
			MaxBytes:         1024,
			AllowedMIMETypes: []string{"image/png"},
		})
		return err
	}()
	if !errors.Is(err, ErrInvalidUpload) {
		t.Fatalf("expected invalid upload error, got %v", err)
	}
}
