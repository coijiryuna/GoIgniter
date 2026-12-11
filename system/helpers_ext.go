package system

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// URL Helpers

// Slugify converts a string to a URL-friendly slug.
func SlugifyURL(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	re := regexp.MustCompile(`[^a-z0-9]+`)
	s = re.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	re = regexp.MustCompile(`-+`)
	s = re.ReplaceAllString(s, "-")
	return s
}

// BuildURL builds a URL with query parameters.
func BuildURL(base string, params map[string]string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	q := u.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// ParseURL parses a URL and returns its components.
func ParseURL(rawURL string) (*url.URL, error) {
	return url.Parse(rawURL)
}

// IsValidURL checks if a string is a valid URL.
func IsValidURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return u.Scheme != "" && u.Host != ""
}

// String Helpers

// Truncate truncates a string to the given length.
func Truncate(s string, length int) string {
	if len(s) <= length {
		return s
	}
	return s[:length] + "..."
}

// TruncateWords truncates a string to the given number of words.
func TruncateWords(s string, words int) string {
	parts := strings.Fields(s)
	if len(parts) <= words {
		return s
	}
	return strings.Join(parts[:words], " ") + "..."
}

// CamelCase converts a string to camelCase.
func CamelCase(s string) string {
	words := strings.FieldsFunc(s, func(r rune) bool {
		return r == '_' || r == '-' || r == ' '
	})
	if len(words) == 0 {
		return ""
	}
	result := strings.ToLower(words[0])
	for i := 1; i < len(words); i++ {
		if len(words[i]) > 0 {
			result += strings.ToUpper(words[i][:1]) + strings.ToLower(words[i][1:])
		}
	}
	return result
}

// SnakeCase converts a string to snake_case.
func SnakeCase(s string) string {
	re := regexp.MustCompile(`([A-Z])`)
	s = re.ReplaceAllString(s, "_$1")
	s = strings.ToLower(s)
	s = strings.TrimPrefix(s, "_")
	re = regexp.MustCompile(`[^a-z0-9]+`)
	s = re.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	return s
}

// KebabCase converts a string to kebab-case.
func KebabCase(s string) string {
	return strings.ReplaceAll(SnakeCase(s), "_", "-")
}

// PascalCase converts a string to PascalCase.
func PascalCase(s string) string {
	camel := CamelCase(s)
	if len(camel) > 0 {
		return strings.ToUpper(camel[:1]) + camel[1:]
	}
	return camel
}

// TitleCase converts a string to Title Case.
func TitleCase(s string) string {
	return strings.Title(strings.ToLower(s))
}

// Number Helpers

// FormatNumberExt formats a number with thousand separators.
func FormatNumberExt(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var result strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result.WriteString(",")
		}
		result.WriteRune(c)
	}
	return result.String()
}

// FormatFloat formats a float with the given precision.
func FormatFloat(f float64, precision int) string {
	return fmt.Sprintf("%.*f", precision, f)
}

// FormatBytes formats bytes to human-readable size.
func FormatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// Date Helpers

// FormatDate formats a time.Time to a string.
func FormatDate(t time.Time, format string) string {
	if format == "" {
		format = "2006-01-02"
	}
	return t.Format(format)
}

// FormatDateTime formats a time.Time to a datetime string.
func FormatDateTime(t time.Time) string {
	return t.Format("2006-01-02 15:04:05")
}

// TimeAgo returns a human-readable time difference.
func TimeAgo(t time.Time) string {
	duration := time.Since(t)
	if duration < time.Minute {
		return "just now"
	}
	if duration < time.Hour {
		mins := int(duration.Minutes())
		if mins == 1 {
			return "1 minute ago"
		}
		return fmt.Sprintf("%d minutes ago", mins)
	}
	if duration < 24*time.Hour {
		hours := int(duration.Hours())
		if hours == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", hours)
	}
	days := int(duration.Hours() / 24)
	if days == 1 {
		return "1 day ago"
	}
	if days < 30 {
		return fmt.Sprintf("%d days ago", days)
	}
	months := days / 30
	if months == 1 {
		return "1 month ago"
	}
	if months < 12 {
		return fmt.Sprintf("%d months ago", months)
	}
	years := months / 12
	if years == 1 {
		return "1 year ago"
	}
	return fmt.Sprintf("%d years ago", years)
}

// Array Helpers

// Contains checks if a slice contains a value.
func Contains(slice []string, value string) bool {
	for _, v := range slice {
		if v == value {
			return true
		}
	}
	return false
}

// Unique removes duplicate values from a slice.
func Unique(slice []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0)
	for _, v := range slice {
		if !seen[v] {
			seen[v] = true
			result = append(result, v)
		}
	}
	return result
}

// Chunk splits a slice into chunks of the given size.
func Chunk(slice []string, size int) [][]string {
	if size <= 0 {
		return [][]string{slice}
	}
	var chunks [][]string
	for i := 0; i < len(slice); i += size {
		end := i + size
		if end > len(slice) {
			end = len(slice)
		}
		chunks = append(chunks, slice[i:end])
	}
	return chunks
}

// Flatten flattens a nested slice.
func Flatten(slices [][]string) []string {
	var result []string
	for _, s := range slices {
		result = append(result, s...)
	}
	return result
}

// Cookie Helpers

// SetCookie sets a cookie with the given parameters.
func SetCookie(w http.ResponseWriter, name, value string, maxAge int, path string) {
	if path == "" {
		path = "/"
	}
	cookie := &http.Cookie{
		Name:     name,
		Value:    value,
		MaxAge:   maxAge,
		Path:     path,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
	http.SetCookie(w, cookie)
}

// GetCookie gets a cookie value from a request.
func GetCookie(r *http.Request, name string) (string, error) {
	cookie, err := r.Cookie(name)
	if err != nil {
		return "", err
	}
	return cookie.Value, nil
}

// DeleteCookie deletes a cookie.
func DeleteCookie(w http.ResponseWriter, name string) {
	cookie := &http.Cookie{
		Name:     name,
		Value:    "",
		MaxAge:   -1,
		Path:     "/",
		HttpOnly: true,
	}
	http.SetCookie(w, cookie)
}

// Redirect Helper

// RedirectWithFlash redirects with a flash message.
func RedirectWithFlash(w http.ResponseWriter, r *http.Request, url string, message string) {
	// Store flash message in session (simplified - would need session integration)
	http.Redirect(w, r, url, http.StatusFound)
}

// RedirectBack redirects to the previous page.
func RedirectBack(w http.ResponseWriter, r *http.Request) {
	referer := r.Header.Get("Referer")
	if referer == "" {
		referer = "/"
	}
	http.Redirect(w, r, referer, http.StatusFound)
}

// JSON Helper

// ToJSON converts a value to JSON string.
func ToJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(data)
}

// FromJSON parses a JSON string into a value.
func FromJSON(s string, v any) error {
	return json.Unmarshal([]byte(s), v)
}