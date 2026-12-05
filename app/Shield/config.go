package shield

import "time"

type Config struct {
	BaseURL                   string
	EmailVerificationRequired bool
	EmailVerificationTTL      time.Duration
	PasswordResetTTL          time.Duration
	AccessTokenTTL            time.Duration
	MFAEnabled                bool
	MFAEncryptionKey          []byte
	SMTP                      SMTPConfig
	Google                    OAuthProviderConfig
	OIDC                      OAuthProviderConfig
}

type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

type OAuthProviderConfig struct {
	IssuerURL    string
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

func (provider OAuthProviderConfig) Enabled() bool {
	return provider.ClientID != "" && provider.ClientSecret != ""
}
