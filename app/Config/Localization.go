package config

import (

	"goigniter/system"
)

type LocalizationConfig struct {
	DefaultLanguage  string
	CurrencySymbol   string
	CurrencyPrecision int
}

func loadLocalizationConfig() (LocalizationConfig, error) {
	precision, err := envInt("localization.currency_precision", 2)
	if err != nil {
		return LocalizationConfig{}, err
	}

	return LocalizationConfig{
		DefaultLanguage:   envValue("localization.default_language", "en"),
		CurrencySymbol:    envValue("localization.currency_symbol", "$"),
		CurrencyPrecision: precision,
	}, nil
}

func (c LocalizationConfig) Configure() {
	system.SetCurrencySymbol(c.CurrencySymbol)
	system.SetCurrencyPrecision(c.CurrencyPrecision)
}