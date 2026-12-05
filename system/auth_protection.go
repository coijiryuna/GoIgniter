package system

import (
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
)

type loginAttempt struct {
	failures  int
	blockedTo time.Time
	lastSeen  time.Time
}

// AuthAttemptProtector applies a cooldown using memory or an optional shared store.
type AuthAttemptProtector struct {
	mu          sync.Mutex
	attempts    map[string]loginAttempt
	MaxFailures int
	Cooldown    time.Duration
	SharedStore SharedLoginAttemptStore
}

func NewAuthAttemptProtector(maxFailures int, cooldown time.Duration) *AuthAttemptProtector {
	if maxFailures < 1 {
		maxFailures = 5
	}
	if cooldown <= 0 {
		cooldown = 15 * time.Minute
	}
	return &AuthAttemptProtector{
		attempts:    make(map[string]loginAttempt),
		MaxFailures: maxFailures,
		Cooldown:    cooldown,
	}
}

var (
	defaultAuthAttemptsMu sync.RWMutex
	defaultAuthAttempts   = NewAuthAttemptProtector(5, 15*time.Minute)
)

func DefaultAuthAttemptProtector() *AuthAttemptProtector {
	defaultAuthAttemptsMu.RLock()
	defer defaultAuthAttemptsMu.RUnlock()
	return defaultAuthAttempts
}

func ConfigureDefaultAuthAttemptProtector(protector *AuthAttemptProtector) error {
	if protector == nil {
		return errors.New("auth attempt protector is required")
	}
	defaultAuthAttemptsMu.Lock()
	defaultAuthAttempts = protector
	defaultAuthAttemptsMu.Unlock()
	return nil
}

func (p *AuthAttemptProtector) Blocked(email string) bool {
	blocked, _, err := p.Check(email)
	if err != nil {
		slog.Error("login cooldown store unavailable", "error", err)
		return true
	}
	return blocked
}

func (p *AuthAttemptProtector) Check(email string) (bool, time.Duration, error) {
	if p.SharedStore != nil {
		return p.SharedStore.CheckLoginBlocked(email)
	}
	key := strings.ToLower(strings.TrimSpace(email))
	p.mu.Lock()
	defer p.mu.Unlock()
	record, exists := p.attempts[key]
	if !exists {
		return false, 0, nil
	}
	now := time.Now()
	if record.blockedTo.After(now) {
		return true, time.Until(record.blockedTo), nil
	}
	if !record.blockedTo.IsZero() {
		delete(p.attempts, key)
	}
	return false, 0, nil
}

func (p *AuthAttemptProtector) RetryAfter(email string) time.Duration {
	_, retryAfter, err := p.Check(email)
	if err != nil {
		slog.Error("login cooldown store unavailable", "error", err)
		return 0
	}
	return retryAfter
}

func (p *AuthAttemptProtector) RecordFailure(email string) {
	if err := p.RecordFailureChecked(email); err != nil {
		slog.Error("login failure counter update failed", "error", err)
	}
}

func (p *AuthAttemptProtector) RecordFailureChecked(email string) error {
	if p.SharedStore != nil {
		return p.SharedStore.RecordLoginFailure(email, p.MaxFailures, p.Cooldown)
	}
	key := strings.ToLower(strings.TrimSpace(email))
	if key == "" {
		return nil
	}
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.attempts) >= 10000 {
		for existingKey, record := range p.attempts {
			if record.lastSeen.Before(now.Add(-p.Cooldown)) {
				delete(p.attempts, existingKey)
			}
		}
		if len(p.attempts) >= 10000 {
			var oldestKey string
			var oldest time.Time
			for existingKey, record := range p.attempts {
				if oldestKey == "" || record.lastSeen.Before(oldest) {
					oldestKey = existingKey
					oldest = record.lastSeen
				}
			}
			delete(p.attempts, oldestKey)
		}
	}
	record := p.attempts[key]
	if !record.blockedTo.IsZero() && !record.blockedTo.After(now) {
		record = loginAttempt{}
	}
	record.failures++
	record.lastSeen = now
	if record.failures >= p.MaxFailures {
		record.blockedTo = now.Add(p.Cooldown)
	}
	p.attempts[key] = record
	return nil
}

func (p *AuthAttemptProtector) Reset(email string) {
	if err := p.ResetChecked(email); err != nil {
		slog.Error("login cooldown reset failed", "error", err)
	}
}

func (p *AuthAttemptProtector) ResetChecked(email string) error {
	if p.SharedStore != nil {
		return p.SharedStore.ResetLoginFailures(email)
	}
	key := strings.ToLower(strings.TrimSpace(email))
	p.mu.Lock()
	delete(p.attempts, key)
	p.mu.Unlock()
	return nil
}
