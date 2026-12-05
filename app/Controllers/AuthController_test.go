package controllers

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"goigniter/system"
)

func TestAuthTemplatesRenderWithoutInlineScript(t *testing.T) {
	renderer := system.NewTemplateRenderer(filepath.Join("..", "Views"), "development")
	cases := []struct {
		name string
		data any
	}{
		{
			name: "login.html",
			data: map[string]any{
				"CSRFToken":          "csrf",
				"MFAChallenge":       false,
				"EmailVerification":  true,
				"GoogleOAuthEnabled": true,
				"OIDCOAuthEnabled":   true,
				"Notice":             "Ready",
				"Error":              "",
			},
		},
		{
			name: "register.html",
			data: map[string]any{"CSRFToken": "csrf", "Error": ""},
		},
		{
			name: "reset_password.html",
			data: map[string]any{"CSRFToken": "csrf", "Token": "reset-token", "Error": ""},
		},
		{
			name: "security.html",
			data: map[string]any{
				"CSRFToken":     "csrf",
				"MFAConfigured": true,
				"MFAActive":     true,
				"Notice":        "",
				"Error":         "",
			},
		},
		{
			name: "mfa_enrollment.html",
			data: map[string]string{"CSRFToken": "csrf", "Secret": "secret", "OTPURL": "otpauth://totp/test"},
		},
		{
			name: "mfa_recovery.html",
			data: map[string]any{"CSRFToken": "csrf", "Codes": []string{"recovery-code"}},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			if err := renderer.Render(response, testCase.name, testCase.data); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusOK || response.Body.Len() == 0 {
				t.Fatalf("template did not render expected content: status=%d body=%s", response.Code, response.Body.String())
			}
			if strings.Contains(response.Body.String(), "<script") {
				t.Fatal("authentication templates must not rely on inline scripts blocked by the default CSP")
			}
		})
	}
}

func TestAuthControllerRespondsWithRedirectOnlyForHTMLRequests(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/login", nil)
	request.Header.Set("Accept", "text/html")
	response := httptest.NewRecorder()
	controller := &AuthController{BaseController: system.BaseController{Writer: response, Request: request}}
	controller.respond(http.StatusOK, map[string]string{"message": "ok"}, "/profile")
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/profile" {
		t.Fatalf("HTML form response should redirect: status=%d location=%q", response.Code, response.Header().Get("Location"))
	}

	request = httptest.NewRequest(http.MethodPost, "/login", nil)
	response = httptest.NewRecorder()
	controller = &AuthController{BaseController: system.BaseController{Writer: response, Request: request}}
	controller.respond(http.StatusOK, map[string]string{"message": "ok"}, "/profile")
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("API response should remain JSON: status=%d headers=%v", response.Code, response.Header())
	}
}
