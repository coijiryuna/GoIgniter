package system

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RequestContext contains request data available to filters.
type RequestContext struct {
	Writer  http.ResponseWriter
	Request *http.Request
	Params  map[string]string
}

// Filter runs logic before and after a controller.
type Filter interface {
	Before(*RequestContext) bool
	After(*RequestContext)
}

// LoggingFilter logs each matched request.
type LoggingFilter struct{}

func (LoggingFilter) Before(context *RequestContext) bool {
	slog.Info("route matched",
		"request_id", RequestIDFromRequest(context.Request),
		"method", context.Request.Method,
		"path", context.Request.URL.Path,
	)
	return true
}

func (LoggingFilter) After(*RequestContext) {}

// AuthFilter requires an Authorization header.
type AuthFilter struct{}

func (AuthFilter) Before(context *RequestContext) bool {
	_, ok, err := DefaultServerSessions().Get(context.Request, "user_id")
	if err != nil {
		http.Error(context.Writer, "Authentication service unavailable", http.StatusServiceUnavailable)
		return false
	}
	if ok {
		return true
	}

	context.Writer.Header().Set("Content-Type", "application/json")
	context.Writer.WriteHeader(http.StatusUnauthorized)
	_, _ = context.Writer.Write([]byte(`{"error":"Unauthorized"}`))
	return false
}

func (AuthFilter) After(*RequestContext) {}

// CSRFFilter validates unsafe form requests with a signed random token.
type CSRFFilter struct {
	CookieName        string
	FieldName         string
	HeaderName        string
	MaxMultipartBytes int64
	Sessions          *ServerSessionManager
}

func (f *CSRFFilter) Before(context *RequestContext) bool {
	fieldName := f.FieldName
	if fieldName == "" {
		fieldName = "csrf_token"
	}
	headerName := f.HeaderName
	if headerName == "" {
		headerName = "X-CSRF-Token"
	}

	sessions := f.Sessions
	if sessions == nil {
		sessions = DefaultServerSessions()
	}
	token, tokenExists, err := sessions.Get(context.Request, "csrf_token")
	if err != nil {
		http.Error(context.Writer, "CSRF service unavailable", http.StatusServiceUnavailable)
		return false
	}
	if context.Request.Method == http.MethodGet ||
		context.Request.Method == http.MethodHead ||
		context.Request.Method == http.MethodOptions {
		if !tokenExists {
			var err error
			token, err = sessions.GetOrCreate(context.Writer, context.Request, "csrf_token", func() (string, error) {
				randomBytes := make([]byte, 32)
				if _, err := rand.Read(randomBytes); err != nil {
					return "", err
				}
				return base64.RawURLEncoding.EncodeToString(randomBytes), nil
			})
			if err != nil {
				http.Error(context.Writer, "Failed to generate CSRF token", http.StatusInternalServerError)
				return false
			}
		}
		context.Request.Header.Set("X-GoIgniter-CSRF-Token", token)
		return true
	}

	if context.Request.Header.Get("Authorization") != "" {
		return true
	}

	if !tokenExists {
		context.Writer.Header().Set("Content-Type", "application/json")
		context.Writer.WriteHeader(http.StatusForbidden)
		_, _ = context.Writer.Write([]byte(`{"error":"Invalid CSRF token"}`))
		return false
	}

	mediaType, _, _ := mime.ParseMediaType(context.Request.Header.Get("Content-Type"))
	if mediaType == "multipart/form-data" {
		maxBytes := f.MaxMultipartBytes
		if maxBytes <= 0 {
			maxBytes = 6 << 20
		}
		context.Request.Body = http.MaxBytesReader(context.Writer, context.Request.Body, maxBytes)
		if err := context.Request.ParseMultipartForm(1 << 20); err != nil {
			var maxBytesError *http.MaxBytesError
			if errors.As(err, &maxBytesError) {
				http.Error(context.Writer, "Request body too large", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(context.Writer, "Invalid multipart request", http.StatusBadRequest)
			}
			return false
		}
	}

	submitted := context.Request.FormValue(fieldName)
	if submitted == "" {
		submitted = context.Request.Header.Get(headerName)
	}
	if submitted == "" || subtle.ConstantTimeCompare([]byte(submitted), []byte(token)) != 1 {
		context.Writer.Header().Set("Content-Type", "application/json")
		context.Writer.WriteHeader(http.StatusForbidden)
		_, _ = context.Writer.Write([]byte(`{"error":"Invalid CSRF token"}`))
		return false
	}
	context.Request.Header.Set("X-GoIgniter-CSRF-Token", token)
	return true
}

func (f *CSRFFilter) After(*RequestContext) {}

// CSRFTokenFromRequest returns the session-bound token prepared by CSRFFilter.
func CSRFTokenFromRequest(r *http.Request) string {
	return r.Header.Get("X-GoIgniter-CSRF-Token")
}

// SecurityHeadersFilter sets conservative defaults for browser security.
type SecurityHeadersFilter struct {
	ContentSecurityPolicy string
}

func (f SecurityHeadersFilter) Before(context *RequestContext) bool {
	setSecurityHeaders(context.Writer, context.Request, f.ContentSecurityPolicy)
	return true
}

func setSecurityHeaders(writer http.ResponseWriter, request *http.Request, policy string) {
	headers := writer.Header()
	headers.Set("X-Content-Type-Options", "nosniff")
	headers.Set("X-Frame-Options", "SAMEORIGIN")
	headers.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	headers.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if policy == "" {
		policy = "default-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'self'; object-src 'none'"
	}
	headers.Set("Content-Security-Policy", policy)
	if request.TLS != nil {
		headers.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}
}

func (SecurityHeadersFilter) After(*RequestContext) {}

type rateLimitEntry struct {
	count    int
	resetAt  time.Time
	lastSeen time.Time
}

// RateLimitFilter applies a per-client fixed-window request limit.
type RateLimitFilter struct {
	Limit          int
	Window         time.Duration
	TrustedProxies []*net.IPNet
	Namespace      string
	SharedStore    SharedRateLimitStore
	mu             sync.Mutex
	entries        map[string]rateLimitEntry
}

func NewRateLimitFilter(limit int, window time.Duration) *RateLimitFilter {
	if limit < 1 {
		limit = 1
	}
	if window <= 0 {
		window = time.Minute
	}
	return &RateLimitFilter{
		Limit:   limit,
		Window:  window,
		entries: make(map[string]rateLimitEntry),
	}
}

func (f *RateLimitFilter) Before(context *RequestContext) bool {
	now := time.Now()
	key := clientIPFromRequest(context.Request, f.TrustedProxies)
	if f.SharedStore != nil {
		namespace := f.Namespace
		if namespace == "" {
			namespace = "default"
		}
		count, retryAfter, err := f.SharedStore.IncrementRateLimit(namespace, key, f.Window)
		if err != nil {
			slog.Error("rate limit store unavailable", "request_id", RequestIDFromRequest(context.Request), "error", err)
			http.Error(context.Writer, "Rate limit service unavailable", http.StatusServiceUnavailable)
			return false
		}
		context.Writer.Header().Set("X-RateLimit-Limit", strconv.Itoa(f.Limit))
		remaining := f.Limit - count
		if remaining < 0 {
			remaining = 0
		}
		context.Writer.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		if count > f.Limit {
			context.Writer.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
			context.Writer.Header().Set("Content-Type", "application/json")
			context.Writer.WriteHeader(http.StatusTooManyRequests)
			_, _ = fmt.Fprint(context.Writer, `{"error":"Too many requests"}`)
			return false
		}
		return true
	}
	f.mu.Lock()

	if len(f.entries) >= 10000 {
		for existingKey, entry := range f.entries {
			if !entry.resetAt.After(now) {
				delete(f.entries, existingKey)
			}
		}
		if len(f.entries) >= 10000 {
			var oldestKey string
			var oldestTime time.Time
			for existingKey, entry := range f.entries {
				if oldestKey == "" || entry.lastSeen.Before(oldestTime) {
					oldestKey = existingKey
					oldestTime = entry.lastSeen
				}
			}
			delete(f.entries, oldestKey)
		}
	}

	entry := f.entries[key]
	if !entry.resetAt.After(now) {
		entry = rateLimitEntry{resetAt: now.Add(f.Window)}
	}
	entry.count++
	entry.lastSeen = now
	f.entries[key] = entry
	allowed := entry.count <= f.Limit
	retryAfter := int(time.Until(entry.resetAt).Seconds()) + 1
	f.mu.Unlock()

	context.Writer.Header().Set("X-RateLimit-Limit", strconv.Itoa(f.Limit))
	remaining := f.Limit - entry.count
	if remaining < 0 {
		remaining = 0
	}
	context.Writer.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
	if !allowed {
		context.Writer.Header().Set("Retry-After", strconv.Itoa(retryAfter))
		context.Writer.Header().Set("Content-Type", "application/json")
		context.Writer.WriteHeader(http.StatusTooManyRequests)
		_, _ = fmt.Fprint(context.Writer, `{"error":"Too many requests"}`)
		return false
	}
	return true
}

func (f *RateLimitFilter) After(*RequestContext) {}

func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}

// ParseTrustedProxies parses comma-separated trusted proxy CIDRs.
func ParseTrustedProxies(value string) ([]*net.IPNet, error) {
	proxies := make([]*net.IPNet, 0)
	for _, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		_, network, err := net.ParseCIDR(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR %q: %w", entry, err)
		}
		proxies = append(proxies, network)
	}
	return proxies, nil
}

func clientIPFromRequest(request *http.Request, trusted []*net.IPNet) string {
	remote := clientIP(request.RemoteAddr)
	remoteIP := net.ParseIP(remote)
	if remoteIP == nil || !isTrustedProxy(remoteIP, trusted) {
		return remote
	}

	forwarded := strings.Split(request.Header.Get("X-Forwarded-For"), ",")
	for i := len(forwarded) - 1; i >= 0; i-- {
		ip := net.ParseIP(strings.TrimSpace(forwarded[i]))
		if ip == nil {
			return remote
		}
		if !isTrustedProxy(ip, trusted) {
			return ip.String()
		}
	}
	return remote
}

func isTrustedProxy(ip net.IP, trusted []*net.IPNet) bool {
	for _, network := range trusted {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}
