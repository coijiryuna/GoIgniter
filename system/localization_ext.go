package system

import (
	"fmt"
	"strings"
)

// Pluralizer provides pluralization helpers.
type Pluralizer struct {
	rules map[string]PluralRule
}

// PluralRule defines pluralization rules for a language.
type PluralRule struct {
	Language string
	Plural   func(n int) int // returns plural form index
	Forms    []string        // plural forms
}

// NewPluralizer creates a new pluralizer.
func NewPluralizer() *Pluralizer {
	p := &Pluralizer{rules: make(map[string]PluralRule)}
	p.registerDefaultRules()
	return p
}

func (p *Pluralizer) registerDefaultRules() {
	// English pluralization
	p.rules["en"] = PluralRule{
		Language: "en",
		Plural: func(n int) int {
			if n == 1 {
				return 0
			}
			return 1
		},
		Forms: []string{"", "s"},
	}

	// Indonesian (no pluralization)
	p.rules["id"] = PluralRule{
		Language: "id",
		Plural: func(n int) int {
			return 0
		},
		Forms: []string{""},
	}

	// Russian pluralization
	p.rules["ru"] = PluralRule{
		Language: "ru",
		Plural: func(n int) int {
			n = n % 100
			if n >= 11 && n <= 19 {
				return 2
			}
			n = n % 10
			if n == 1 {
				return 0
			}
			if n >= 2 && n <= 4 {
				return 1
			}
			return 2
		},
		Forms: []string{"", "а", "ов"},
	}
}

// Plural returns the pluralized form of a word.
func (p *Pluralizer) Plural(language, word string, count int) string {
	rule, ok := p.rules[language]
	if !ok {
		rule = p.rules["en"]
	}

	formIndex := rule.Plural(count)
	if formIndex >= len(rule.Forms) {
		formIndex = len(rule.Forms) - 1
	}

	suffix := rule.Forms[formIndex]
	if suffix == "" {
		return word
	}
	return word + suffix
}

// Pluralize returns the correct plural form based on count.
func (p *Pluralizer) Pluralize(language string, count int, forms ...string) string {
	if len(forms) == 0 {
		return ""
	}
	if len(forms) == 1 {
		return forms[0]
	}

	rule, ok := p.rules[language]
	if !ok {
		rule = p.rules["en"]
	}

	formIndex := rule.Plural(count)
	if formIndex >= len(forms) {
		formIndex = len(forms) - 1
	}
	return forms[formIndex]
}

// CurrencyFormatter formats currency values.
type CurrencyFormatter struct {
	Symbol   string
	Decimal  string
	Thousand string
	Precision int
}

// NewCurrencyFormatter creates a new currency formatter.
func NewCurrencyFormatter(symbol string, precision int) *CurrencyFormatter {
	return &CurrencyFormatter{
		Symbol:    symbol,
		Decimal:   ".",
		Thousand:  ",",
		Precision: precision,
	}
}

// Format formats a currency value.
func (f *CurrencyFormatter) Format(amount float64) string {
	// Format with precision
	formatted := fmt.Sprintf("%.*f", f.Precision, amount)

	// Split into integer and decimal parts
	parts := strings.Split(formatted, ".")
	intPart := parts[0]
	decPart := ""
	if len(parts) > 1 {
		decPart = parts[1]
	}

	// Add thousand separators
	intPart = addThousandSeparators(intPart, f.Thousand)

	// Combine
	if f.Precision > 0 && decPart != "" {
		return f.Symbol + intPart + f.Decimal + decPart
	}
	return f.Symbol + intPart
}

func addThousandSeparators(s, sep string) string {
	if len(s) <= 3 {
		return s
	}

	var result strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result.WriteString(sep)
		}
		result.WriteRune(c)
	}
	return result.String()
}

// DefaultPluralizer is the global pluralizer.
var DefaultPluralizer = NewPluralizer()

// Plural is a convenience function.
func Plural(language, word string, count int) string {
	return DefaultPluralizer.Plural(language, word, count)
}

// Pluralize is a convenience function.
func Pluralize(language string, count int, forms ...string) string {
	return DefaultPluralizer.Pluralize(language, count, forms...)
}

// DefaultCurrencyFormatter is the global currency formatter.
var DefaultCurrencyFormatter = NewCurrencyFormatter("$", 2)

// FormatCurrency is a convenience function.
func FormatCurrency(amount float64) string {
	return DefaultCurrencyFormatter.Format(amount)
}

// SetCurrencySymbol sets the default currency symbol.
func SetCurrencySymbol(symbol string) {
	DefaultCurrencyFormatter.Symbol = symbol
}

// SetCurrencyPrecision sets the default currency precision.
func SetCurrencyPrecision(precision int) {
	DefaultCurrencyFormatter.Precision = precision
}