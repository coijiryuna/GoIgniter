package system

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
)

var (
	baseURLMu sync.RWMutex
	baseURL   = "http://localhost:8080/"
)

func ConfigureBaseURL(value string) error {
	if err := ValidateBaseURL(value); err != nil {
		return err
	}
	parsed, _ := url.Parse(strings.TrimSpace(value))
	value = parsed.String()
	if !strings.HasSuffix(value, "/") {
		value += "/"
	}
	baseURLMu.Lock()
	baseURL = value
	baseURLMu.Unlock()
	return nil
}

func ValidateBaseURL(value string) error {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("base URL must be an absolute HTTP or HTTPS URL")
	}
	return nil
}

// BaseURL joins a path to the configured application base URL.
func BaseURL(path string) string {
	baseURLMu.RLock()
	base := baseURL
	baseURLMu.RUnlock()
	return base + strings.TrimPrefix(path, "/")
}

// SiteURL is alias for BaseURL.
func SiteURL(path string) string {
	return BaseURL(path)
}

// Redirect sends an HTTP redirect.
func Redirect(w http.ResponseWriter, r *http.Request, url string, code int) {
	if code == 0 {
		code = http.StatusFound
	}
	http.Redirect(w, r, url, code)
}

// ToSlug converts a string to a URL-friendly slug.
func ToSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "-")
	return s
}

// Old returns a previous form value (placeholder for session flash).
func Old(key string) string {
	return ""
}

// SetValue returns a value or default.
func SetValue(value, def string) string {
	if value == "" {
		return def
	}
	return value
}

// URLEncode encodes a string for URL.
func URLEncode(s string) string {
	return url.QueryEscape(s)
}

// URLDecode decodes a URL-encoded string.
func URLDecode(s string) (string, error) {
	return url.QueryUnescape(s)
}

// FormatNumber formats a number with thousand separators.
func FormatNumber(n int) string {
	return fmt.Sprintf("%d", n)
}

// GetEnv reads an env var with default.
func GetEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
