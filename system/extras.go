package system

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// CorsFilter menangani Header CORS seperti di CI4.
type CorsFilter struct {
	AllowOrigins     string
	AllowMethods     string
	AllowHeaders     string
	AllowCredentials bool
}

func (c *CorsFilter) Before(ctx *RequestContext) bool {
	requestOrigin := strings.TrimSpace(ctx.Request.Header.Get("Origin"))
	allowedOrigin := ""
	for _, configuredOrigin := range strings.Split(c.AllowOrigins, ",") {
		configuredOrigin = strings.TrimSpace(configuredOrigin)
		if configuredOrigin == "*" || (configuredOrigin != "" && configuredOrigin == requestOrigin) {
			allowedOrigin = configuredOrigin
			break
		}
	}
	if c.AllowCredentials && allowedOrigin == "*" {
		http.Error(ctx.Writer, "CORS wildcard cannot be combined with credentials", http.StatusInternalServerError)
		return false
	}
	if requestOrigin != "" && allowedOrigin != "" {
		ctx.Writer.Header().Add("Vary", "Origin")
		if allowedOrigin == "*" {
			ctx.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		} else {
			ctx.Writer.Header().Set("Access-Control-Allow-Origin", requestOrigin)
		}
		if c.AllowCredentials {
			ctx.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		}
	}
	methods := c.AllowMethods
	if methods == "" {
		methods = "GET, POST, PUT, PATCH, DELETE, OPTIONS"
	}
	headers := c.AllowHeaders
	if headers == "" {
		headers = "Content-Type, Authorization, X-Requested-With"
	}

	if ctx.Request.Method == http.MethodOptions {
		if requestOrigin != "" && allowedOrigin == "" {
			http.Error(ctx.Writer, "CORS origin is not allowed", http.StatusForbidden)
			return false
		}
		ctx.Writer.Header().Set("Access-Control-Allow-Methods", methods)
		ctx.Writer.Header().Set("Access-Control-Allow-Headers", headers)
		ctx.Writer.WriteHeader(http.StatusNoContent)
		return false
	}
	return true
}

func (c *CorsFilter) After(ctx *RequestContext) {}

// SessionManager meniru sistem Session CI4 menggunakan Signed Cookie.
type SessionManager struct {
	Key string
}

func NewSessionManager(key string) *SessionManager {
	return &SessionManager{Key: key}
}

func (s *SessionManager) Set(w http.ResponseWriter, name string, value string) {
	encodedValue := base64.RawURLEncoding.EncodeToString([]byte(value))
	mac := hmac.New(sha256.New, []byte(s.Key))
	mac.Write([]byte(encodedValue))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	cookieValue := encodedValue + "." + sig

	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    cookieValue,
		Path:     "/",
		HttpOnly: true,
		Expires:  time.Now().Add(24 * time.Hour),
	})
}

func (s *SessionManager) Get(r *http.Request, name string) (string, bool) {
	cookie, err := r.Cookie(name)
	if err != nil {
		return "", false
	}

	parts := strings.SplitN(cookie.Value, ".", 2)
	if len(parts) != 2 {
		return "", false
	}

	val, sig := parts[0], parts[1]
	mac := hmac.New(sha256.New, []byte(s.Key))
	mac.Write([]byte(val))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(sig), []byte(expectedSig)) {
		return "", false
	}

	decoded, err := base64.RawURLEncoding.DecodeString(val)
	if err != nil {
		return "", false
	}
	return string(decoded), true
}

// SimpleValidator meniru Validasi Input CI4.
type SimpleValidator struct {
	Errors map[string]string
	labels map[string]string
}

func NewValidator() *SimpleValidator {
	return &SimpleValidator{
		Errors: make(map[string]string),
		labels: make(map[string]string),
	}
}

func (v *SimpleValidator) Required(field string, val string) {
	if strings.TrimSpace(val) == "" {
		v.addError(field, v.fieldLabel(field)+" wajib diisi.")
	}
}

func (v *SimpleValidator) MinLen(field string, val string, min int) {
	if utf8.RuneCountInString(val) < min {
		v.addError(field, v.fieldLabel(field)+" minimal "+strconv.Itoa(min)+" karakter.")
	}
}

func (v *SimpleValidator) MaxLen(field string, val string, max int) {
	if max >= 0 && utf8.RuneCountInString(val) > max {
		v.addError(field, v.fieldLabel(field)+" maksimal "+strconv.Itoa(max)+" karakter.")
	}
}

func (v *SimpleValidator) MinBytes(field string, val string, min int) {
	if len(val) < min {
		v.addError(field, v.fieldLabel(field)+" minimal "+strconv.Itoa(min)+" byte.")
	}
}

func (v *SimpleValidator) MaxBytes(field string, val string, max int) {
	if max >= 0 && len(val) > max {
		v.addError(field, v.fieldLabel(field)+" melebihi batas ukuran.")
	}
}

func (v *SimpleValidator) Email(field string, val string) {
	if strings.TrimSpace(val) == "" {
		return
	}
	address, err := mail.ParseAddress(val)
	if err != nil || address.Address != val {
		v.addError(field, v.fieldLabel(field)+" harus berupa email yang valid.")
	}
}

func (v *SimpleValidator) In(field, val string, allowed ...string) {
	for _, candidate := range allowed {
		if val == candidate {
			return
		}
	}
	v.addError(field, v.fieldLabel(field)+" memiliki nilai yang tidak valid.")
}

func (v *SimpleValidator) Numeric(field, val string) {
	if strings.TrimSpace(val) == "" {
		return
	}
	number, err := strconv.ParseFloat(val, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		v.addError(field, v.fieldLabel(field)+" harus berupa angka.")
	}
}

func (v *SimpleValidator) URL(field, val string) {
	if strings.TrimSpace(val) == "" {
		return
	}
	parsed, err := url.ParseRequestURI(val)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		v.addError(field, v.fieldLabel(field)+" harus berupa URL HTTP/HTTPS yang valid.")
	}
}

func (v *SimpleValidator) Matches(field, val, pattern string) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		v.addError(field, "Aturan validasi untuk "+v.fieldLabel(field)+" tidak valid.")
		return
	}
	if !re.MatchString(val) {
		v.addError(field, v.fieldLabel(field)+" memiliki format yang tidak valid.")
	}
}

func (v *SimpleValidator) fieldLabel(field string) string {
	if label := v.labels[field]; label != "" {
		return label
	}
	return field
}

func (v *SimpleValidator) addError(field, message string) {
	if _, exists := v.Errors[field]; !exists {
		v.Errors[field] = message
	}
}

func (v *SimpleValidator) Passes() bool {
	return len(v.Errors) == 0
}

// SessionHandler defines how session data is stored.
type SessionHandler interface {
	Read(id string) ([]byte, error)
	Write(id string, data []byte) error
	Destroy(id string) error
}

// MemorySessionHandler stores session data in memory.
type MemorySessionHandler struct {
	data map[string][]byte
	mu   sync.RWMutex
}

// SessionStore abstracts server-side session persistence.
type SessionStore interface {
	Exists(id string) (bool, error)
	Create(id string, expiresAt time.Time) error
	GetValue(id, key string) (string, bool, error)
	SetValue(id, key, value string) error
	Delete(id string) error
	CleanupExpired() error
	Close() error
}

type memorySession struct {
	values    map[string]string
	expiresAt time.Time
}

// MemorySessionStore is lightweight and intended for a single process.
type MemorySessionStore struct {
	mu          sync.RWMutex
	sessions    map[string]memorySession
	lastCleanup time.Time
}

func NewMemorySessionStore() *MemorySessionStore {
	return &MemorySessionStore{sessions: make(map[string]memorySession)}
}

func (m *MemorySessionStore) Exists(id string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	session, exists := m.sessions[id]
	return exists && session.expiresAt.After(time.Now()), nil
}

func (m *MemorySessionStore) Create(id string, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[id] = memorySession{values: make(map[string]string), expiresAt: expiresAt}
	return nil
}

func (m *MemorySessionStore) GetValue(id, key string) (string, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	session, exists := m.sessions[id]
	if !exists || !session.expiresAt.After(time.Now()) {
		return "", false, nil
	}
	value, exists := session.values[key]
	return value, exists, nil
}

func (m *MemorySessionStore) SetValue(id, key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, exists := m.sessions[id]
	if !exists || !session.expiresAt.After(time.Now()) {
		return fmt.Errorf("session expired")
	}
	session.values[key] = value
	m.sessions[id] = session
	return nil
}

func (m *MemorySessionStore) Delete(id string) error {
	m.mu.Lock()
	delete(m.sessions, id)
	m.mu.Unlock()
	return nil
}

func (m *MemorySessionStore) CleanupExpired() error {
	now := time.Now()
	m.mu.Lock()
	if now.Sub(m.lastCleanup) < time.Minute {
		m.mu.Unlock()
		return nil
	}
	m.lastCleanup = now
	for id, session := range m.sessions {
		if !session.expiresAt.After(now) {
			delete(m.sessions, id)
		}
	}
	m.mu.Unlock()
	return nil
}

func (m *MemorySessionStore) Close() error { return nil }

// ServerSessionManager stores session data on the server and only sends an
// opaque session ID to the browser.
type ServerSessionManager struct {
	Store      SessionStore
	CookieName string
	Lifetime   time.Duration
	Secure     bool
}

func NewServerSessionManager() *ServerSessionManager {
	return NewServerSessionManagerWithStore(NewMemorySessionStore())
}

func NewServerSessionManagerWithStore(store SessionStore) *ServerSessionManager {
	return &ServerSessionManager{
		Store:      store,
		CookieName: "gi_session",
		Lifetime:   24 * time.Hour,
	}
}

var (
	defaultSessionsMu sync.RWMutex
	defaultSessions   = NewServerSessionManager()
)

// ConfigureDefaultServerSessions configures sessions from process environment
// settings for legacy callers.
//
// Deprecated: use ConfigureDefaultServerSessionsWithOptions.
func ConfigureDefaultServerSessions() error {
	secureValue := GetEnv("SESSION_COOKIE_SECURE", GetEnv("session.cookie_secure", GetEnv("app.forceGlobalSecureRequests", "false")))
	secure, err := strconv.ParseBool(strings.TrimSpace(secureValue))
	if err != nil {
		return fmt.Errorf("invalid session.cookie_secure value")
	}
	seconds := EnvInt(86400, "SESSION_LIFETIME_SECONDS", "session.expiration")
	redisOptions := RedisConnectionOptions{
		Address:  GetEnv("session.redis_addr", "127.0.0.1:6379"),
		Password: GetEnv("session.redis_password", ""),
	}
	driver := GetEnv("session.driver", "memory")
	if strings.EqualFold(strings.TrimSpace(driver), "redis") {
		redisDB, err := strconv.Atoi(GetEnv("session.redis_db", "0"))
		if err != nil || redisDB < 0 {
			return fmt.Errorf("invalid session.redis_db")
		}
		redisOptions.Database = redisDB
	}
	return ConfigureDefaultServerSessionsWithOptions(ServerSessionOptions{
		Driver:      driver,
		CookieName:  "gi_session",
		Lifetime:    time.Duration(seconds) * time.Second,
		Secure:      secure,
		Redis:       redisOptions,
		RedisPrefix: GetEnv("session.redis_prefix", "goigniter:session:"),
	})
}

// ConfigureDefaultServerSessionsWithOptions installs a session manager using
// caller-provided settings.
func ConfigureDefaultServerSessionsWithOptions(options ServerSessionOptions) error {
	driver := strings.ToLower(strings.TrimSpace(options.Driver))
	if driver == "" {
		driver = "memory"
	}
	if options.CookieName == "" {
		options.CookieName = "gi_session"
	}
	if options.Lifetime <= 0 {
		return fmt.Errorf("session lifetime must be positive")
	}
	var store SessionStore
	switch driver {
	case "", "memory":
		store = NewMemorySessionStore()
	case "redis":
		redisStore, err := NewRedisSessionStore(options.Redis, options.RedisPrefix)
		if err != nil {
			return err
		}
		store = redisStore
	default:
		return fmt.Errorf("unsupported session driver %q (supported: Memory, Redis)", driver)
	}

	manager := NewServerSessionManagerWithStore(store)
	manager.CookieName = options.CookieName
	manager.Secure = options.Secure
	manager.Lifetime = options.Lifetime

	defaultSessionsMu.Lock()
	old := defaultSessions
	defaultSessions = manager
	defaultSessionsMu.Unlock()
	if old != nil {
		if err := old.Close(); err != nil {
			return fmt.Errorf("close previous session store: %w", err)
		}
	}
	return nil
}

func DefaultServerSessions() *ServerSessionManager {
	defaultSessionsMu.RLock()
	defer defaultSessionsMu.RUnlock()
	return defaultSessions
}

func (s *ServerSessionManager) Start(w http.ResponseWriter, r *http.Request) (string, error) {
	cookie, err := r.Cookie(s.CookieName)
	if err == nil {
		exists, err := s.Store.Exists(cookie.Value)
		if err != nil {
			return "", err
		}
		if exists {
			return cookie.Value, nil
		}
	}

	if err := s.Store.CleanupExpired(); err != nil {
		return "", err
	}
	idBytes := make([]byte, 32)
	if _, err := rand.Read(idBytes); err != nil {
		return "", err
	}
	id := base64.RawURLEncoding.EncodeToString(idBytes)
	lifetime := s.Lifetime
	if lifetime <= 0 {
		lifetime = 24 * time.Hour
	}
	expiresAt := time.Now().Add(lifetime)
	if err := s.Store.Create(id, expiresAt); err != nil {
		return "", err
	}

	http.SetCookie(w, &http.Cookie{
		Name:     s.CookieName,
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.Secure || r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(lifetime.Seconds()),
		Expires:  expiresAt,
	})
	return id, nil
}

// Regenerate creates a new session ID and discards prior session values.
func (s *ServerSessionManager) Regenerate(w http.ResponseWriter, r *http.Request) error {
	if cookie, err := r.Cookie(s.CookieName); err == nil {
		if err := s.Store.Delete(cookie.Value); err != nil {
			return err
		}
	}
	otherCookies := make([]*http.Cookie, 0)
	for _, cookie := range r.Cookies() {
		if cookie.Name != s.CookieName {
			otherCookies = append(otherCookies, cookie)
		}
	}
	r.Header.Del("Cookie")
	for _, cookie := range otherCookies {
		r.AddCookie(cookie)
	}
	id, err := s.Start(w, r)
	if err != nil {
		return err
	}
	r.AddCookie(&http.Cookie{Name: s.CookieName, Value: id})
	return nil
}

func (s *ServerSessionManager) Set(w http.ResponseWriter, r *http.Request, key, value string) error {
	id, err := s.Start(w, r)
	if err != nil {
		return err
	}
	return s.Store.SetValue(id, key, value)
}

func (s *ServerSessionManager) Get(r *http.Request, key string) (string, bool, error) {
	cookie, err := r.Cookie(s.CookieName)
	if err != nil {
		return "", false, nil
	}
	value, exists, err := s.Store.GetValue(cookie.Value, key)
	if err != nil {
		return "", false, err
	}
	return value, exists, nil
}

// GetOrCreate returns a session value, generating and storing it when absent.
func (s *ServerSessionManager) GetOrCreate(w http.ResponseWriter, r *http.Request, key string, generate func() (string, error)) (string, error) {
	if value, ok, err := s.Get(r, key); err != nil {
		return "", err
	} else if ok {
		return value, nil
	}
	value, err := generate()
	if err != nil {
		return "", err
	}
	if err := s.Set(w, r, key, value); err != nil {
		return "", err
	}
	return value, nil
}

func (s *ServerSessionManager) Destroy(w http.ResponseWriter, r *http.Request) error {
	if cookie, err := r.Cookie(s.CookieName); err == nil {
		if err := s.Store.Delete(cookie.Value); err != nil {
			return err
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     s.CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.Secure || r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
	})
	return nil
}

func (s *ServerSessionManager) Close() error {
	return s.Store.Close()
}

func NewMemorySessionHandler() *MemorySessionHandler {
	return &MemorySessionHandler{data: make(map[string][]byte)}
}

func (m *MemorySessionHandler) Read(id string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.data[id], nil
}

func (m *MemorySessionHandler) Write(id string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[id] = data
	return nil
}

func (m *MemorySessionHandler) Destroy(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, id)
	return nil
}

// CSPFilter menangani Content Security Policy seperti app.CSPEnabled di CI4.
type CSPFilter struct {
	Enabled bool
	Policy  string
}

func (c *CSPFilter) Before(ctx *RequestContext) bool {
	if !c.Enabled {
		return true
	}
	policy := c.Policy
	if policy == "" {
		policy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'"
	}
	ctx.Writer.Header().Set("Content-Security-Policy", policy)
	return true
}

func (c *CSPFilter) After(ctx *RequestContext) {}

// Security provides CSRF tokens, security headers, and expiry like CI4 Security.
type Security struct {
	TokenName  string
	HeaderName string
	Expires    int
	TokenValue string
}

func NewSecurity(tokenName, headerName string, expires int) *Security {
	return &Security{
		TokenName:  tokenName,
		HeaderName: headerName,
		Expires:    expires,
		TokenValue: generateToken(),
	}
}

func generateToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}

// CSRFToken returns the current CSRF token value.
func (s *Security) CSRFToken() string {
	return s.TokenValue
}

// CSRFHeader returns the header name used for CSRF.
func (s *Security) CSRFHeader() string {
	return s.HeaderName
}

// VerifyToken checks if the provided token matches.
func (s *Security) VerifyToken(token string) bool {
	return token == s.TokenValue
}

// ApplyHeaders sets common security headers on the response.
func (s *Security) ApplyHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	w.Header().Set("X-XSS-Protection", "1; mode=block")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	if s.Expires > 0 {
		w.Header().Set("Cache-Control", "no-store, max-age=0")
	}
}
