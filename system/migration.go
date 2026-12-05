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

// Migrate applies every unapplied .sql migration in filename order.
func (m *MigrationRunner) Migrate() ([]string, error) {
	if err := m.ensureTable(); err != nil {
		return nil, err
	}

	files, err := filepath.Glob(filepath.Join(m.Directory, "*.sql"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)

	applied := make([]string, 0)
	for _, file := range files {
		name := filepath.Base(file)
		if strings.HasSuffix(name, ".down.sql") {
			continue
		}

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

		sqlText, err := os.ReadFile(file)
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
	downFile := filepath.Join(m.Directory, base+".down.sql")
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
