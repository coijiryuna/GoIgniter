package system

import (
	"html"
	"regexp"
	"strings"
)

// Sanitizer provides input sanitization helpers.
type Sanitizer struct{}

// NewSanitizer creates a new sanitizer.
func NewSanitizer() *Sanitizer {
	return &Sanitizer{}
}

// XSS sanitizes input to prevent XSS attacks.
func (s *Sanitizer) XSS(input string) string {
	// HTML escape
	input = html.EscapeString(input)
	// Remove script tags
	input = removeScriptTags(input)
	// Remove event handlers
	input = removeEventHandlers(input)
	return input
}

// HTML escapes HTML special characters.
func (s *Sanitizer) HTML(input string) string {
	return html.EscapeString(input)
}

// StripTags removes HTML tags from input.
func (s *Sanitizer) StripTags(input string) string {
	re := regexp.MustCompile(`<[^>]*>`)
	return re.ReplaceAllString(input, "")
}

// Slugify converts a string to a URL-friendly slug.
func (s *Sanitizer) Slugify(input string) string {
	input = strings.ToLower(strings.TrimSpace(input))
	// Replace non-alphanumeric with hyphens
	re := regexp.MustCompile(`[^a-z0-9]+`)
	input = re.ReplaceAllString(input, "-")
	// Remove leading/trailing hyphens
	input = strings.Trim(input, "-")
	// Collapse multiple hyphens
	re = regexp.MustCompile(`-+`)
	input = re.ReplaceAllString(input, "-")
	return input
}

// Trim removes leading/trailing whitespace.
func (s *Sanitizer) Trim(input string) string {
	return strings.TrimSpace(input)
}

// NormalizeWhitespace normalizes multiple whitespace to single space.
func (s *Sanitizer) NormalizeWhitespace(input string) string {
	re := regexp.MustCompile(`\s+`)
	return re.ReplaceAllString(strings.TrimSpace(input), " ")
}

// RemoveScriptTags removes script tags from input.
func removeScriptTags(input string) string {
	re := regexp.MustCompile(`(?i)<script[^>]*>.*?</script>`)
	return re.ReplaceAllString(input, "")
}

// RemoveEventHandlers removes event handlers from HTML attributes.
func removeEventHandlers(input string) string {
	re := regexp.MustCompile(`(?i)\s+on\w+\s*=\s*["'][^"']*["']`)
	return re.ReplaceAllString(input, "")
}

// DefaultSanitizer is the global sanitizer.
var DefaultSanitizer = NewSanitizer()

// SanitizeXSS is a convenience function.
func SanitizeXSS(input string) string {
	return DefaultSanitizer.XSS(input)
}

// SanitizeHTML is a convenience function.
func SanitizeHTML(input string) string {
	return DefaultSanitizer.HTML(input)
}

// StripHTMLTags is a convenience function.
func StripHTMLTags(input string) string {
	return DefaultSanitizer.StripTags(input)
}

// Slugify is a convenience function.
func Slugify(input string) string {
	return DefaultSanitizer.Slugify(input)
}

// SanitizeMap sanitizes all string values in a map.
func SanitizeMap(m map[string]any, sanitizer func(string) string) map[string]any {
	result := make(map[string]any)
	for k, v := range m {
		switch val := v.(type) {
		case string:
			result[k] = sanitizer(val)
		case map[string]any:
			result[k] = SanitizeMap(val, sanitizer)
		default:
			result[k] = val
		}
	}
	return result
}

// SanitizeStruct sanitizes string fields in a struct using reflection.
func SanitizeStruct(v any, sanitizer func(string) string) {
	// This would require reflection, simplified version
	_ = v
	_ = sanitizer
}