package controllers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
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
			data: map[string]any{
				"CSRFToken":   "csrf",
				"Error":       "",
				"Name":        "",
				"Email":       "",
				"FormError":   "",
				"FieldErrors": map[string]string{},
			},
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

func TestRegisterReturnsStructuredValidationErrorsForJSON(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(
		`{"name":"Go","email":"invalid","password":"short"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response := httptest.NewRecorder()
	controller := &AuthController{BaseController: system.BaseController{Writer: response, Request: request}}

	controller.Register()

	var result system.ValidationErrors
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("validation response should be JSON: %v", err)
	}
	if response.Code != http.StatusUnprocessableEntity ||
		result.Form == "" ||
		result.Fields["email"] == "" ||
		result.Fields["password"] == "" {
		t.Fatalf("unexpected validation response: status=%d result=%+v", response.Code, result)
	}
}

func TestRegisterRendersEscapedFieldErrorsForHTML(t *testing.T) {
	system.ConfigureDefaultTemplateRenderer(filepath.Join("..", "Views"), "development")
	request := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(url.Values{
		"name":     {"<script>alert(1)</script>"},
		"email":    {"invalid"},
		"password": {"valid-password"},
	}.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "text/html")
	response := httptest.NewRecorder()
	controller := &AuthController{BaseController: system.BaseController{Writer: response, Request: request}}

	controller.Register()

	body := response.Body.String()
	if response.Code != http.StatusUnprocessableEntity ||
		response.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
		!strings.Contains(body, "Periksa kembali data yang ditandai.") ||
		!strings.Contains(body, "Email harus berupa email yang valid.") ||
		!strings.Contains(body, `value="&lt;script&gt;alert(1)&lt;/script&gt;"`) {
		t.Fatalf("unexpected HTML validation response: status=%d headers=%v body=%s", response.Code, response.Header(), body)
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Fatal("submitted field values must be escaped in the validation form")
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
