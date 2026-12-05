package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadEnvPreservesProcessEnvironment(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("app.baseURL = 'http://example.test:8090/'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("app.baseURL", "http://process.test:9000/")
	if err := LoadEnv(path); err != nil {
		t.Fatal(err)
	}
	if got := GetEnv("app.baseURL", ""); got != "http://process.test:9000/" {
		t.Fatalf("process environment should override .env, got %q", got)
	}
}

func TestDatabaseDSNPrefersCIStyleSettings(t *testing.T) {
	t.Setenv("database.default.DBDriver", "MySQLi")
	t.Setenv("database.default.hostname", "db.example.test")
	t.Setenv("database.default.database", "appdb")
	t.Setenv("database.default.username", "appuser")
	t.Setenv("database.default.password", "test-password")
	t.Setenv("database.default.port", "3307")
	t.Setenv("DB_DRIVER", "postgres")
	t.Setenv("DB_SOURCE", "postgres://ignored")

	driver, dsn, err := DatabaseDSN()
	if err != nil {
		t.Fatal(err)
	}
	if driver != "mysql" {
		t.Fatalf("expected mysql driver, got %q", driver)
	}
	for _, expected := range []string{"db.example.test:3307", "appdb", "appuser", "parseTime=true"} {
		if !strings.Contains(dsn, expected) {
			t.Fatalf("generated DSN does not include %q", expected)
		}
	}
	if strings.Contains(dsn, "ignored") {
		t.Fatal("generic DB_* settings should not override complete CI-style configuration")
	}
}

func TestDatabaseDSNFallsBackToDBVariables(t *testing.T) {
	for _, key := range []string{
		"database.default.DBDriver",
		"database.default.hostname",
		"database.default.database",
		"database.default.username",
		"database.default.password",
		"database.default.port",
	} {
		t.Setenv(key, "")
	}
	t.Setenv("DB_DRIVER", "postgresql")
	t.Setenv("DB_SOURCE", "postgres://app:secret@localhost/appdb?sslmode=disable")

	driver, dsn, err := DatabaseDSN()
	if err != nil {
		t.Fatal(err)
	}
	if driver != "postgres" || !strings.Contains(dsn, "sslmode=disable") {
		t.Fatalf("unexpected fallback configuration: driver=%q", driver)
	}
}

func TestDatabaseDSNRequiresConfiguration(t *testing.T) {
	for _, key := range []string{
		"database.default.DBDriver",
		"database.default.hostname",
		"database.default.database",
		"database.default.username",
		"database.default.password",
		"database.default.port",
		"DB_DRIVER",
		"DB_SOURCE",
	} {
		t.Setenv(key, "")
	}
	if _, _, err := DatabaseDSN(); err == nil {
		t.Fatal("missing database config should be reported")
	}
}

func TestDatabaseTablePrefixComesFromConfig(t *testing.T) {
	t.Setenv("database.default.DBPrefix", "app_")
	db := &DB{tablePrefix: GetEnv("database.default.DBPrefix", "")}
	if got := db.Table("users").tableName; got != "app_users" {
		t.Fatalf("expected configured table prefix, got %q", got)
	}
	if _, err := db.Table("users;DROP").Get(); err == nil {
		t.Fatal("configured table prefix must not disable identifier validation")
	}
}

func TestAppAddressUsesConfiguredBaseURL(t *testing.T) {
	t.Setenv("APP_ADDR", "")
	t.Setenv("app.baseURL", "http://127.0.0.1:8090/")
	if got := AppAddress(); got != "127.0.0.1:8090" {
		t.Fatalf("expected configured base URL host, got %q", got)
	}
}

func TestBaseURLUsesInjectedApplicationConfig(t *testing.T) {
	if err := ConfigureBaseURL("http://localhost:8080/"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := ConfigureBaseURL("http://localhost:8080/"); err != nil {
			t.Errorf("restore default base URL: %v", err)
		}
	})
	if err := ConfigureBaseURL("https://app.example.test/base"); err != nil {
		t.Fatal(err)
	}
	if got := BaseURL("/users"); got != "https://app.example.test/base/users" {
		t.Fatalf("unexpected injected base URL: %q", got)
	}
	if err := ConfigureBaseURL("file:///etc/passwd"); err == nil {
		t.Fatal("non-HTTP base URLs should be rejected")
	}
}
