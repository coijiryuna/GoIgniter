package system

import (
	"bufio"
	"errors"
	"fmt"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// LoadEnv loads environment variables from a .env file.
func LoadEnv(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		value = strings.Trim(value, `"'`)

		if os.Getenv(key) == "" {
			_ = os.Setenv(key, value)
		}
	}
	return scanner.Err()
}

type DatabaseDSNSettings struct {
	Driver         string
	Hostname       string
	Database       string
	Username       string
	Password       string
	Port           string
	SSLMode        string
	FallbackDriver string
	FallbackDSN    string
}

// BuildDatabaseDSN resolves explicit database settings. Complete
// CodeIgniter-style settings take precedence over generic driver/DSN values.
func BuildDatabaseDSN(settings DatabaseDSNSettings) (string, string, error) {
	driverSetting := strings.TrimSpace(settings.Driver)
	hostname := strings.TrimSpace(settings.Hostname)
	database := strings.TrimSpace(settings.Database)
	username := settings.Username
	password := settings.Password
	port := strings.TrimSpace(settings.Port)
	if driverSetting != "" && hostname != "" && database != "" && username != "" {
		driver := normalizeDatabaseDriver(driverSetting)
		if driver == "" {
			return "", "", fmt.Errorf("unsupported database.default.DBDriver %q", driverSetting)
		}
		if port == "" {
			if driver == "mysql" {
				port = "3306"
			} else {
				port = "5432"
			}
		}
		portNumber, err := strconv.Atoi(port)
		if err != nil || portNumber < 1 || portNumber > 65535 {
			return "", "", errors.New("database port must be a number from 1 to 65535")
		}
		switch driver {
		case "mysql":
			config := mysqlDriver.NewConfig()
			config.User = username
			config.Passwd = password
			config.Net = "tcp"
			config.Addr = net.JoinHostPort(hostname, port)
			config.DBName = database
			config.ParseTime = true
			return driver, config.FormatDSN(), nil
		case "postgres":
			sslMode := settings.SSLMode
			if sslMode == "" {
				sslMode = "require"
			}
			dsnURL := &url.URL{
				Scheme: "postgres",
				User:   url.UserPassword(username, password),
				Host:   net.JoinHostPort(hostname, port),
				Path:   "/" + database,
			}
			query := url.Values{}
			query.Set("sslmode", sslMode)
			dsnURL.RawQuery = query.Encode()
			return driver, dsnURL.String(), nil
		}
	}

	driver := strings.TrimSpace(settings.FallbackDriver)
	source := strings.TrimSpace(settings.FallbackDSN)
	if driver != "" && source != "" {
		driver = normalizeDatabaseDriver(driver)
		if driver == "" {
			return "", "", errors.New("database fallback driver must be mysql or postgres")
		}
		return driver, source, nil
	}

	return "", "", errors.New("database configuration missing: set database.default.* in .env or DB_DRIVER and DB_SOURCE")
}

// DatabaseDSN resolves database settings from the process environment.
//
// Deprecated: load values in the application config package and call
// BuildDatabaseDSN with explicit settings.
func DatabaseDSN() (string, string, error) {
	return BuildDatabaseDSN(DatabaseDSNSettings{
		Driver:         GetEnv("database.default.DBDriver", ""),
		Hostname:       GetEnv("database.default.hostname", ""),
		Database:       GetEnv("database.default.database", ""),
		Username:       GetEnv("database.default.username", ""),
		Password:       GetEnv("database.default.password", ""),
		Port:           GetEnv("database.default.port", ""),
		SSLMode:        GetEnv("database.default.sslmode", "require"),
		FallbackDriver: GetEnv("DB_DRIVER", ""),
		FallbackDSN:    GetEnv("DB_SOURCE", ""),
	})
}
func normalizeDatabaseDriver(driver string) string {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "mysql", "mysqli":
		return "mysql"
	case "postgres", "postgresql", "postgre":
		return "postgres"
	default:
		return ""
	}
}

// AppAddress resolves the listen address from APP_ADDR or app.baseURL.
//
// Deprecated: resolve and validate addresses in the application config package.
func AppAddress() string {
	if address := strings.TrimSpace(GetEnv("APP_ADDR", "")); address != "" {
		return address
	}
	baseURL := strings.TrimSpace(GetEnv("app.baseURL", ""))
	if parsed, err := url.Parse(baseURL); err == nil && parsed.Host != "" {
		if _, _, err := net.SplitHostPort(parsed.Host); err == nil {
			return parsed.Host
		}
	}
	return ":8080"
}

// EnvInt returns a positive integer setting from the first defined key.
func EnvInt(fallback int, keys ...string) int {
	for _, key := range keys {
		value := strings.TrimSpace(GetEnv(key, ""))
		if value == "" {
			continue
		}
		parsed, err := strconv.Atoi(value)
		if err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}
