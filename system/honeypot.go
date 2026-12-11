package system

import (
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"
)

// HoneypotConfig configures honeypot protection.
type HoneypotConfig struct {
	FieldName  string
	Container  string
	Template   string
	Enabled    bool
}

// DefaultHoneypotConfig returns default honeypot configuration.
func DefaultHoneypotConfig() HoneypotConfig {
	return HoneypotConfig{
		FieldName:  "honeypot",
		Container:  "div",
		Template:   `<input type="text" name="%s" value="" style="display:none" tabindex="-1" autocomplete="off" />`,
		Enabled:    true,
	}
}

// Honeypot generates honeypot HTML field.
type Honeypot struct {
	config HoneypotConfig
}

// NewHoneypot creates a new honeypot instance.
func NewHoneypot(config HoneypotConfig) *Honeypot {
	if config.FieldName == "" {
		config.FieldName = "honeypot"
	}
	if config.Container == "" {
		config.Container = "div"
	}
	if config.Template == "" {
		config.Template = `<input type="text" name="%s" value="" style="display:none" tabindex="-1" autocomplete="off" />`
	}
	return &Honeypot{config: config}
}

// HTML generates the honeypot HTML field.
func (h *Honeypot) HTML() template.HTML {
	if !h.config.Enabled {
		return ""
	}
	return template.HTML(fmt.Sprintf(h.config.Template, h.config.FieldName))
}

// FieldName returns the configured field name.
func (h *Honeypot) FieldName() string {
	return h.config.FieldName
}

// Check validates that the honeypot field was not filled.
func (h *Honeypot) Check(r *http.Request) bool {
	if !h.config.Enabled {
		return true
	}
	value := strings.TrimSpace(r.FormValue(h.config.FieldName))
	return value == ""
}

// CheckForm validates honeypot from form data.
func (h *Honeypot) CheckForm(form map[string]string) bool {
	if !h.config.Enabled {
		return true
	}
	value := strings.TrimSpace(form[h.config.FieldName])
	return value == ""
}

// Middleware returns HTTP middleware for honeypot protection.
func (h *Honeypot) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.config.Enabled {
			next.ServeHTTP(w, r)
			return
		}

		// Only check on POST/PUT/PATCH/DELETE
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}

		// Parse form if not already parsed
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}

		if !h.Check(r) {
			// Bot detected - return 403
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// DefaultHoneypot is the global honeypot instance.
var DefaultHoneypot = NewHoneypot(DefaultHoneypotConfig())

// HoneypotHTML is a convenience function.
func HoneypotHTML() template.HTML {
	return DefaultHoneypot.HTML()
}

// HoneypotCheck is a convenience function.
func HoneypotCheck(r *http.Request) bool {
	return DefaultHoneypot.Check(r)
}

// HoneypotFieldName is a convenience function.
func HoneypotFieldName() string {
	return DefaultHoneypot.FieldName()
}

// HoneypotMiddleware is a convenience function.
func HoneypotMiddleware(next http.Handler) http.Handler {
	return DefaultHoneypot.Middleware(next)
}

// HoneypotField generates a honeypot field with custom name.
func HoneypotField(fieldName string) template.HTML {
	if fieldName == "" {
		fieldName = "honeypot"
	}
	return template.HTML(fmt.Sprintf(`<input type="text" name="%s" value="" style="display:none" tabindex="-1" autocomplete="off" />`, fieldName))
}

// HoneypotTimestamp generates a timestamp-based honeypot.
type HoneypotTimestamp struct {
	FieldName string
	MinTime   time.Duration
}

// NewHoneypotTimestamp creates a timestamp honeypot.
func NewHoneypotTimestamp(fieldName string, minTime time.Duration) *HoneypotTimestamp {
	if fieldName == "" {
		fieldName = "timestamp"
	}
	if minTime == 0 {
		minTime = 3 * time.Second
	}
	return &HoneypotTimestamp{
		FieldName: fieldName,
		MinTime:   minTime,
	}
}

// HTML generates the timestamp field.
func (h *HoneypotTimestamp) HTML() template.HTML {
	return template.HTML(fmt.Sprintf(`<input type="hidden" name="%s" value="%d" />`, h.FieldName, time.Now().Unix()))
}

// Check validates the timestamp.
func (h *HoneypotTimestamp) Check(r *http.Request) bool {
	value := r.FormValue(h.FieldName)
	if value == "" {
		return false
	}
	timestamp, err := parseTimestamp(value)
	if err != nil {
		return false
	}
	elapsed := time.Since(timestamp)
	return elapsed >= h.MinTime
}

func parseTimestamp(value string) (time.Time, error) {
	var ts int64
	_, err := fmt.Sscanf(value, "%d", &ts)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(ts, 0), nil
}