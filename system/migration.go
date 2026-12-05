package system

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MigrationRunner executes SQL migration files and tracks applied migrations.
type MigrationRunner struct {
	DB        *DB
	Directory string
}

func NewMigrationRunner(db *DB, directory string) *MigrationRunner {
	return &MigrationRunner{DB: db, Directory: directory}
}

func (m *MigrationRunner) ensureTable() error {
	_, err := m.DB.sql.Exec("CREATE TABLE IF NOT EXISTS migrations (name VARCHAR(255) PRIMARY KEY)")
	return err
}

// Migrate applies every unapplied migration in filename order. A driver-specific
// file such as 001_create_users.postgres.sql takes precedence over its generic
// 001_create_users.sql counterpart.
func (m *MigrationRunner) Migrate() ([]string, error) {
	if err := m.ensureTable(); err != nil {
		return nil, err
	}

	files, err := migrationFiles(m.Directory, normalizeDatabaseDriver(m.DB.driverName))
	if err != nil {
		return nil, err
	}

	applied := make([]string, 0)
	for _, file := range files {
		name := file.name
		var count int
		placeholder := "?"
		if m.DB.driverName == "postgres" || m.DB.driverName == "postgresql" {
			placeholder = "$1"
		}
		err := m.DB.sql.QueryRow(
			"SELECT COUNT(*) FROM migrations WHERE name = "+placeholder,
			name,
		).Scan(&count)
		if err != nil {
			return nil, err
		}
		if count > 0 {
			continue
		}

		sqlText, err := os.ReadFile(file.path)
		if err != nil {
			return nil, err
		}
		tx, err := m.DB.sql.Begin()
		if err != nil {
			return nil, err
		}
		if err := executeSQL(tx, string(sqlText)); err != nil {
			_ = tx.Rollback()
			return nil, fmt.Errorf("migration %s: %w", name, err)
		}
		placeholder = "?"
		if m.DB.driverName == "postgres" || m.DB.driverName == "postgresql" {
			placeholder = "$1"
		}
		if _, err := tx.Exec(
			"INSERT INTO migrations (name) VALUES ("+placeholder+")",
			name,
		); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		applied = append(applied, name)
	}
	return applied, nil
}

// Rollback executes the latest migration's matching .down.sql file.
func (m *MigrationRunner) Rollback() (string, error) {
	if err := m.ensureTable(); err != nil {
		return "", err
	}

	var name string
	err := m.DB.sql.QueryRow(
		"SELECT name FROM migrations ORDER BY name DESC LIMIT 1",
	).Scan(&name)
	if err != nil {
		return "", err
	}

	base := strings.TrimSuffix(name, ".sql")
	downName := base + ".down.sql"
	downFile, err := migrationPath(m.Directory, downName, normalizeDatabaseDriver(m.DB.driverName))
	if err != nil {
		return "", fmt.Errorf("rollback file for %s: %w", name, err)
	}
	sqlText, err := os.ReadFile(downFile)
	if err != nil {
		return "", fmt.Errorf("rollback file %s: %w", downFile, err)
	}
	tx, err := m.DB.sql.Begin()
	if err != nil {
		return "", err
	}
	if err := executeSQL(tx, string(sqlText)); err != nil {
		_ = tx.Rollback()
		return "", fmt.Errorf("rollback %s: %w", name, err)
	}
	placeholder := "?"
	if m.DB.driverName == "postgres" || m.DB.driverName == "postgresql" {
		placeholder = "$1"
	}
	if _, err := tx.Exec(
		"DELETE FROM migrations WHERE name = "+placeholder,
		name,
	); err != nil {
		_ = tx.Rollback()
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return name, nil
}

type migrationFile struct {
	name string
	path string
}

func migrationFiles(directory, driver string) ([]migrationFile, error) {
	paths, err := filepath.Glob(filepath.Join(directory, "*.sql"))
	if err != nil {
		return nil, err
	}

	candidates := make(map[string]map[string]string)
	for _, path := range paths {
		canonicalName, variant := migrationNameAndVariant(filepath.Base(path))
		if strings.HasSuffix(canonicalName, ".down.sql") {
			continue
		}
		if candidates[canonicalName] == nil {
			candidates[canonicalName] = make(map[string]string)
		}
		candidates[canonicalName][variant] = path
	}

	names := make([]string, 0, len(candidates))
	for name := range candidates {
		names = append(names, name)
	}
	sort.Strings(names)

	selected := make([]migrationFile, 0, len(names))
	for _, name := range names {
		available := candidates[name]
		path, exists := available[driver]
		if !exists {
			path, exists = available[""]
		}
		if !exists {
			return nil, fmt.Errorf("migration %s has no SQL file for driver %s", name, driver)
		}
		selected = append(selected, migrationFile{name: name, path: path})
	}
	return selected, nil
}

func migrationNameAndVariant(filename string) (string, string) {
	for _, driver := range []string{"mysql", "postgres"} {
		suffix := "." + driver + ".sql"
		if strings.HasSuffix(filename, suffix) {
			return strings.TrimSuffix(filename, suffix) + ".sql", driver
		}
	}
	return filename, ""
}

func migrationPath(directory, name, driver string) (string, error) {
	if driver != "" {
		variant := filepath.Join(directory, strings.TrimSuffix(name, ".sql")+"."+driver+".sql")
		if info, err := os.Stat(variant); err == nil && info.Mode().IsRegular() {
			return variant, nil
		} else if err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}

	generic := filepath.Join(directory, name)
	info, err := os.Stat(generic)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", generic)
	}
	return generic, nil
}

type sqlExecutor interface {
	Exec(string, ...any) (sql.Result, error)
}

func executeSQL(executor sqlExecutor, sqlText string) error {
	statements := strings.Split(sqlText, ";")
	for _, statement := range statements {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		if _, err := executor.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}
