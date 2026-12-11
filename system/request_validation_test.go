package system

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestValidateRequestReturnsConsistentFieldAndFormErrors(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(url.Values{
		"name":     {"   "},
		"email":    {"not-an-email"},
		"password": {"短い"},
	}.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	validator := NewValidator()
	_, err := validator.ValidateRequest(request, map[string]FieldRules{
		"name":     {Label: "Nama", Required: true, TrimSpace: true},
		"email":    {Label: "Email", Required: true, Email: true, TrimSpace: true},
		"password": {Label: "Password", MinBytes: 12, MaxBytes: 72},
	})
	if err != nil {
		t.Fatalf("ValidateRequest returned an error: %v", err)
	}

	result := validator.Result()
	if result.Form == "" || len(result.Fields) != 3 {
		t.Fatalf("expected form summary and three field errors, got %+v", result)
	}
	if result.Fields["name"] != "Nama wajib diisi." {
		t.Fatalf("unexpected required-field message: %q", result.Fields["name"])
	}
	if !strings.Contains(result.Fields["password"], "Password minimal 12 byte") {
		t.Fatalf("byte-length validation should use the configured field label: %q", result.Fields["password"])
	}

	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var response map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &response); err != nil {
		t.Fatal(err)
	}
	if _, ok := response["form"]; !ok {
		t.Fatalf("validation response must include a form-level message: %s", encoded)
	}
	if _, ok := response["fields"]; !ok {
		t.Fatalf("validation response must include field errors: %s", encoded)
	}
}

func TestValidateRequestSupportsJSONAndNormalizesConfiguredFields(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(
		`{"name":"  GoIgniter  ","email":"user@example.test","age":32}`,
	))
	request.Header.Set("Content-Type", "application/json; charset=utf-8")

	validator := NewValidator()
	values, err := validator.ValidateRequest(request, map[string]FieldRules{
		"name":  {Required: true, TrimSpace: true},
		"email": {Required: true, Email: true},
		"age":   {Numeric: true},
	})
	if err != nil {
		t.Fatalf("ValidateRequest returned an error: %v", err)
	}
	if !validator.Passes() {
		t.Fatalf("valid JSON fields should pass validation: %+v", validator.Result())
	}
	if values["name"] != "GoIgniter" || values["age"] != "32" {
		t.Fatalf("unexpected normalized request values: %#v", values)
	}
}

func TestValidateRequestSupportsMultipartForms(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("name", "GoIgniter"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/register", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())

	validator := NewValidator()
	values, err := validator.ValidateRequest(request, map[string]FieldRules{
		"name": {Required: true},
	})
	if err != nil {
		t.Fatalf("ValidateRequest returned an error: %v", err)
	}
	if !validator.Passes() || values["name"] != "GoIgniter" {
		t.Fatalf("unexpected multipart result: values=%#v errors=%+v", values, validator.Result())
	}
}

func TestValidateRequestRejectsMalformedAndOversizedBodies(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
	}{
		{name: "malformed JSON", contentType: "application/json", body: `{"name":`},
		{name: "non-scalar JSON", contentType: "application/json", body: `{"name":true}`},
		{name: "unsupported content type", contentType: "text/plain", body: "name=Go"},
		{name: "oversized form", contentType: "application/x-www-form-urlencoded", body: "name=" + strings.Repeat("x", maxValidationRequestBytes)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			if _, err := NewValidator().ValidateRequest(request, map[string]FieldRules{"name": {Required: true}}); err == nil {
				t.Fatal("invalid request body should be rejected")
			}
		})
	}
}

func TestValidateRequestRejectsInvalidRuleConfiguration(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader("name=Go"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	_, err := NewValidator().ValidateRequest(request, map[string]FieldRules{
		"name": {MinLen: 5, MaxLen: 3},
	})
	if err == nil {
		t.Fatal("invalid rule configuration should be reported")
	}
}
