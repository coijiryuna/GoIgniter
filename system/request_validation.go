package system

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"sort"
	"strings"
)

const (
	maxValidationRequestBytes   = 1 << 20
	maxValidationMultipartBytes = 8 << 20
	validationFormMessage       = "Periksa kembali data yang ditandai."
)

// FieldRules describes validation applied to one request field. A zero length
// limit is not set; use Required to reject empty values.
type FieldRules struct {
	Label     string
	Required  bool
	Email     bool
	MinLen    int
	MaxLen    int
	MinBytes  int
	MaxBytes  int
	Allowed   []string
	Numeric   bool
	URL       bool
	Pattern   string
	TrimSpace bool
}

// ValidationErrors provides the same form-level and field-level error shape
// for HTML form and JSON requests.
type ValidationErrors struct {
	Form   string            `json:"form"`
	Fields map[string]string `json:"fields"`
}

// Result returns a stable, serializable copy of all field errors.
func (v *SimpleValidator) Result() ValidationErrors {
	fields := make(map[string]string, len(v.Errors))
	for field, message := range v.Errors {
		fields[field] = message
	}
	result := ValidationErrors{Fields: fields}
	if len(fields) > 0 {
		result.Form = validationFormMessage
	}
	return result
}

// ValidateRequest parses a URL-encoded form, multipart form, or JSON object and
// applies the supplied rules. It returns normalized field values for handlers.
func (v *SimpleValidator) ValidateRequest(request *http.Request, rules map[string]FieldRules) (map[string]string, error) {
	if v == nil {
		return nil, errors.New("validator is required")
	}
	if request == nil {
		return nil, errors.New("request is required")
	}

	fields := make([]string, 0, len(rules))
	for field, fieldRules := range rules {
		if strings.TrimSpace(field) == "" {
			return nil, errors.New("validation field name is required")
		}
		if err := fieldRules.validate(); err != nil {
			return nil, fmt.Errorf("invalid validation rules for %q: %w", field, err)
		}
		fields = append(fields, field)
	}
	sort.Strings(fields)

	values, err := requestValidationValues(request, rules)
	if err != nil {
		return nil, err
	}
	if v.labels == nil {
		v.labels = make(map[string]string)
	}
	for _, field := range fields {
		fieldRules := rules[field]
		if fieldRules.Label != "" {
			v.labels[field] = fieldRules.Label
		}

		value := values[field]
		if fieldRules.TrimSpace {
			value = strings.TrimSpace(value)
			values[field] = value
		}
		if strings.TrimSpace(value) == "" {
			if fieldRules.Required {
				v.Required(field, value)
			}
			continue
		}

		if fieldRules.Email {
			v.Email(field, value)
		}
		if fieldRules.MinLen > 0 {
			v.MinLen(field, value, fieldRules.MinLen)
		}
		if fieldRules.MaxLen > 0 {
			v.MaxLen(field, value, fieldRules.MaxLen)
		}
		if fieldRules.MinBytes > 0 {
			v.MinBytes(field, value, fieldRules.MinBytes)
		}
		if fieldRules.MaxBytes > 0 {
			v.MaxBytes(field, value, fieldRules.MaxBytes)
		}
		if len(fieldRules.Allowed) > 0 {
			v.In(field, value, fieldRules.Allowed...)
		}
		if fieldRules.Numeric {
			v.Numeric(field, value)
		}
		if fieldRules.URL {
			v.URL(field, value)
		}
		if fieldRules.Pattern != "" {
			v.Matches(field, value, fieldRules.Pattern)
		}
	}
	return values, nil
}

func (rules FieldRules) validate() error {
	if rules.MinLen < 0 || rules.MaxLen < 0 || rules.MinBytes < 0 || rules.MaxBytes < 0 {
		return errors.New("length limits cannot be negative")
	}
	if rules.MaxLen > 0 && rules.MinLen > rules.MaxLen {
		return errors.New("minimum character length exceeds maximum")
	}
	if rules.MaxBytes > 0 && rules.MinBytes > rules.MaxBytes {
		return errors.New("minimum byte length exceeds maximum")
	}
	if rules.Pattern != "" {
		if _, err := regexp.Compile(rules.Pattern); err != nil {
			return fmt.Errorf("invalid pattern: %w", err)
		}
	}
	return nil
}

func requestValidationValues(request *http.Request, rules map[string]FieldRules) (map[string]string, error) {
	if request.Method == http.MethodGet || request.Method == http.MethodHead {
		return firstRequestValues(request.URL.Query()), nil
	}

	contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil {
		return nil, fmt.Errorf("invalid request content type: %w", err)
	}
	switch contentType {
	case "application/json":
		limitValidationRequestBody(request, maxValidationRequestBytes)
		return jsonRequestValues(request.Body, rules)
	case "application/x-www-form-urlencoded":
		limitValidationRequestBody(request, maxValidationRequestBytes)
		if err := request.ParseForm(); err != nil {
			return nil, fmt.Errorf("parse request form: %w", err)
		}
		return firstRequestValues(request.PostForm), nil
	case "multipart/form-data":
		limitValidationRequestBody(request, maxValidationMultipartBytes)
		if err := request.ParseMultipartForm(1 << 20); err != nil {
			return nil, fmt.Errorf("parse multipart request form: %w", err)
		}
		return firstRequestValues(request.PostForm), nil
	default:
		return nil, fmt.Errorf("unsupported request content type %q", contentType)
	}
}

func limitValidationRequestBody(request *http.Request, maxBytes int64) {
	if request.Body != nil {
		request.Body = http.MaxBytesReader(nil, request.Body, maxBytes)
	}
}

func firstRequestValues(values map[string][]string) map[string]string {
	fields := make(map[string]string, len(values))
	for field, fieldValues := range values {
		if len(fieldValues) > 0 {
			fields[field] = fieldValues[0]
		}
	}
	return fields
}

func jsonRequestValues(body io.Reader, rules map[string]FieldRules) (map[string]string, error) {
	if body == nil {
		return nil, errors.New("JSON request body is required")
	}
	decoder := json.NewDecoder(body)
	var rawFields map[string]json.RawMessage
	if err := decoder.Decode(&rawFields); err != nil {
		return nil, fmt.Errorf("decode JSON request: %w", err)
	}
	if rawFields == nil {
		return nil, errors.New("JSON request body must be an object")
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, errors.New("JSON request body must contain one object")
		}
		return nil, fmt.Errorf("decode trailing JSON request data: %w", err)
	}

	fields := make(map[string]string, len(rawFields))
	for field, rawValue := range rawFields {
		value := bytes.TrimSpace(rawValue)
		if len(value) == 0 {
			return nil, fmt.Errorf("JSON field %q is empty", field)
		}
		switch value[0] {
		case '"':
			var decoded string
			if err := json.Unmarshal(value, &decoded); err != nil {
				return nil, fmt.Errorf("decode JSON field %q: %w", field, err)
			}
			fields[field] = decoded
		case '{', '[':
			return nil, fmt.Errorf("JSON field %q must be a scalar value", field)
		case 'n':
			if bytes.Equal(value, []byte("null")) {
				fields[field] = ""
				continue
			}
			return nil, fmt.Errorf("JSON field %q must be a string or number", field)
		case 't', 'f':
			return nil, fmt.Errorf("JSON field %q must be a string or number", field)
		default:
			if !rules[field].Numeric {
				return nil, fmt.Errorf("JSON field %q must be a string", field)
			}
			fields[field] = string(value)
		}
	}
	return fields, nil
}
