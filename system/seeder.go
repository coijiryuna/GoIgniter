package system

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// SeederRunner executes SQL seeder files without tracking them, so they can be rerun.
type SeederRunner struct {
	DB        *DB
	Directory string
}

func NewSeederRunner(db *DB, directory string) *SeederRunner {
	return &SeederRunner{DB: db, Directory: directory}
}

// Seed runs all .sql seeders in filename order, or only the named seeder.
func (s *SeederRunner) Seed(name string) ([]string, error) {
	if s == nil || s.DB == nil || s.DB.sql == nil {
		return nil, fmt.Errorf("database connection is not configured")
	}
	if strings.TrimSpace(s.Directory) == "" {
		return nil, fmt.Errorf("seeder directory is required")
	}

	files, err := seederFiles(s.Directory, name)
	if err != nil {
		return nil, err
	}

	seeded := make([]string, 0, len(files))
	for _, file := range files {
		sqlText, err := os.ReadFile(file)
		if err != nil {
			return seeded, fmt.Errorf("read seeder %s: %w", filepath.Base(file), err)
		}

		tx, err := s.DB.sql.Begin()
		if err != nil {
			return seeded, fmt.Errorf("begin seeder %s: %w", filepath.Base(file), err)
		}
		if err := executeSQL(tx, string(sqlText)); err != nil {
			_ = tx.Rollback()
			return seeded, fmt.Errorf("seeder %s: %w", filepath.Base(file), err)
		}
		if err := tx.Commit(); err != nil {
			return seeded, fmt.Errorf("commit seeder %s: %w", filepath.Base(file), err)
		}
		seeded = append(seeded, filepath.Base(file))
	}

	return seeded, nil
}

func seederFiles(directory, name string) ([]string, error) {
	if strings.TrimSpace(name) == "" {
		files, err := filepath.Glob(filepath.Join(directory, "*.sql"))
		if err != nil {
			return nil, err
		}
		sort.Strings(files)
		if len(files) == 0 {
			return nil, fmt.Errorf("no SQL seeders found in %s", directory)
		}
		return files, nil
	}

	name = strings.TrimSuffix(name, ".sql")
	if name == "" || name == "." || name == ".." ||
		filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
		return nil, fmt.Errorf("invalid seeder name %q", name)
	}

	file := filepath.Join(directory, name+".sql")
	info, err := os.Stat(file)
	if err != nil {
		return nil, fmt.Errorf("seeder %s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("seeder %s is not a regular file", name)
	}
	return []string{file}, nil
}
