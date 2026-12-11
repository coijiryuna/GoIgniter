package system

import (
	"fmt"
	"strings"
	"sync"
)

// Translator resolves application messages by locale and key.
type Translator struct {
	mu       sync.RWMutex
	fallback string
	messages map[string]map[string]string
}

func NewTranslator(fallback string) *Translator {
	fallback = normalizeLocale(fallback)
	if fallback == "" {
		fallback = "en"
	}
	return &Translator{fallback: fallback, messages: make(map[string]map[string]string)}
}

func (t *Translator) Add(locale string, messages map[string]string) error {
	locale = normalizeLocale(locale)
	if locale == "" {
		return fmt.Errorf("locale is required")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.messages[locale] == nil {
		t.messages[locale] = make(map[string]string)
	}
	for key, value := range messages {
		t.messages[locale][key] = value
	}
	return nil
}

func (t *Translator) T(locale, key string, args ...any) string {
	locale = normalizeLocale(locale)
	t.mu.RLock()
	message := lookupTranslation(t.messages, locale, key)
	if message == "" {
		message = lookupTranslation(t.messages, t.fallback, key)
	}
	t.mu.RUnlock()
	if message == "" {
		return key
	}
	if len(args) > 0 {
		return fmt.Sprintf(message, args...)
	}
	return message
}

func lookupTranslation(messages map[string]map[string]string, locale, key string) string {
	if values := messages[locale]; values != nil {
		return values[key]
	}
	return ""
}

func normalizeLocale(locale string) string {
	locale = strings.TrimSpace(strings.ToLower(strings.ReplaceAll(locale, "_", "-")))
	if index := strings.IndexByte(locale, '-'); index >= 0 {
		locale = locale[:index]
	}
	return locale
}
