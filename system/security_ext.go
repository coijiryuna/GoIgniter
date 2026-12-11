package system

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// AuditLogger logs security-sensitive activities.
type AuditLogger struct {
	logger *slog.Logger
}

// NewAuditLogger creates a new audit logger.
func NewAuditLogger(logger *slog.Logger) *AuditLogger {
	if logger == nil {
		logger = slog.Default()
	}
	return &AuditLogger{logger: logger}
}

// AuditEntry represents an audit log entry.
type AuditEntry struct {
	Timestamp  time.Time
	UserID     any
	Action     string
	Resource   string
	ResourceID any
	IP         string
	UserAgent  string
	Details    map[string]any
	Success    bool
}

// Log logs an audit entry.
func (a *AuditLogger) Log(entry AuditEntry) {
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now()
	}

	attrs := []any{
		"timestamp", entry.Timestamp.Format(time.RFC3339),
		"action", entry.Action,
		"resource", entry.Resource,
		"success", entry.Success,
	}
	if entry.UserID != nil {
		attrs = append(attrs, "user_id", entry.UserID)
	}
	if entry.ResourceID != nil {
		attrs = append(attrs, "resource_id", entry.ResourceID)
	}
	if entry.IP != "" {
		attrs = append(attrs, "ip", entry.IP)
	}
	if entry.UserAgent != "" {
		attrs = append(attrs, "user_agent", entry.UserAgent)
	}
	for k, v := range entry.Details {
		attrs = append(attrs, k, v)
	}

	if entry.Success {
		a.logger.Info("audit", attrs...)
	} else {
		a.logger.Warn("audit", attrs...)
	}
}

// DefaultAuditLogger is the global audit logger.
var DefaultAuditLogger = NewAuditLogger(nil)

// Audit is a convenience function.
func Audit(entry AuditEntry) {
	DefaultAuditLogger.Log(entry)
}

// AuditMiddleware returns middleware that logs requests.
func AuditMiddleware(logger *slog.Logger, actions ...string) func(http.Handler) http.Handler {
	auditLogger := NewAuditLogger(logger)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Only audit specified methods or all if none specified
			if len(actions) > 0 {
				methodMatch := false
				for _, action := range actions {
					if strings.EqualFold(r.Method, action) {
						methodMatch = true
						break
					}
				}
				if !methodMatch {
					next.ServeHTTP(w, r)
					return
				}
			}

			// Capture response status
			rec := &auditStatusRecorder{ResponseWriter: w, statusCode: 200}
			next.ServeHTTP(rec, r)

			auditLogger.Log(AuditEntry{
				Action:    r.Method,
				Resource:  r.URL.Path,
				IP:        r.RemoteAddr,
				UserAgent: r.UserAgent(),
				Success:   rec.statusCode < 400,
				Details: map[string]any{
					"status": rec.statusCode,
					"path":   r.URL.Path,
				},
			})
		})
	}
}

type auditStatusRecorder struct {
	http.ResponseWriter
	statusCode int
}

func (r *auditStatusRecorder) WriteHeader(code int) {
	r.statusCode = code
	r.ResponseWriter.WriteHeader(code)
}

// SRI (Subresource Integrity) helpers
func GenerateSRI(content []byte, algorithm string) string {
	if algorithm == "" {
		algorithm = "sha256"
	}
	hash := sha256.Sum256(content)
	return algorithm + "-" + base64.StdEncoding.EncodeToString(hash[:])
}

// SQL Injection Detection
var sqlInjectionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(\bunion\b.*\bselect\b)`),
	regexp.MustCompile(`(?i)(\bselect\b.*\bfrom\b.*\bwhere\b)`),
	regexp.MustCompile(`(?i)(\binsert\b.*\binto\b)`),
	regexp.MustCompile(`(?i)(\bdelete\b.*\bfrom\b)`),
	regexp.MustCompile(`(?i)(\bdrop\b.*\btable\b)`),
	regexp.MustCompile(`(?i)(\bexec\b|\bexecute\b)`),
	regexp.MustCompile(`(?i)(--|#|/\*)`),
	regexp.MustCompile(`(?i)(\bor\b\s+\d+\s*=\s*\d+)`),
	regexp.MustCompile(`(?i)(\band\b\s+\d+\s*=\s*\d+)`),
}

// DetectSQLInjection checks if input contains SQL injection patterns.
func DetectSQLInjection(input string) bool {
	for _, pattern := range sqlInjectionPatterns {
		if pattern.MatchString(input) {
			return true
		}
	}
	return false
}

// SanitizeSQLInput removes potential SQL injection patterns.
func SanitizeSQLInput(input string) string {
	// This is a basic sanitizer, not a replacement for parameterized queries
	input = strings.ReplaceAll(input, "'", "''")
	input = strings.ReplaceAll(input, ";", "")
	input = strings.ReplaceAll(input, "--", "")
	input = strings.ReplaceAll(input, "/*", "")
	input = strings.ReplaceAll(input, "*/", "")
	return input
}

// View Parser (CI4 style simple template parser)
type ViewParser struct {
	leftDelimiter  string
	rightDelimiter string
}

// NewViewParser creates a new view parser.
func NewViewParser() *ViewParser {
	return &ViewParser{
		leftDelimiter:  "{",
		rightDelimiter: "}",
	}
}

// Parse parses a template string with simple variable substitution.
func (p *ViewParser) Parse(template string, data map[string]any) string {
	result := template
	for key, value := range data {
		placeholder := p.leftDelimiter + key + p.rightDelimiter
		result = strings.ReplaceAll(result, placeholder, fmt.Sprintf("%v", value))
	}
	return result
}

// ParseWithDelimiters parses with custom delimiters.
func (p *ViewParser) ParseWithDelimiters(template, left, right string, data map[string]any) string {
	result := template
	for key, value := range data {
		placeholder := left + key + right
		result = strings.ReplaceAll(result, placeholder, fmt.Sprintf("%v", value))
	}
	return result
}

// DefaultViewParser is the global instance.
var DefaultViewParser = NewViewParser()

// ParseTemplate is a convenience function.
func ParseTemplate(template string, data map[string]any) string {
	return DefaultViewParser.Parse(template, data)
}