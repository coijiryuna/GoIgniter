package system

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrationFilesSelectsDriverVariantAndGenericFallback(t *testing.T) {
	directory := t.TempDir()
	files := map[string]string{
		"001_create_users.sql":             "mysql users",
		"001_create_users.postgres.sql":    "postgres users",
		"001_create_users.down.sql":        "drop users",
		"002_add_avatar.sql":               "generic avatar",
		"002_add_avatar.down.postgres.sql": "postgres avatar rollback",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	got, err := migrationFiles(directory, "postgres")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("migration count = %d, want 2", len(got))
	}
	if got[0].name != "001_create_users.sql" || filepath.Base(got[0].path) != "001_create_users.postgres.sql" {
		t.Fatalf("first migration = %+v, want PostgreSQL users variant", got[0])
	}
	if got[1].name != "002_add_avatar.sql" || filepath.Base(got[1].path) != "002_add_avatar.sql" {
		t.Fatalf("second migration = %+v, want generic migration fallback", got[1])
	}
}

func TestMigrationPathSelectsDriverSpecificRollback(t *testing.T) {
	directory := t.TempDir()
	generic := filepath.Join(directory, "001_create_users.down.sql")
	postgres := filepath.Join(directory, "001_create_users.down.postgres.sql")
	for _, path := range []string{generic, postgres} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}

	got, err := migrationPath(directory, filepath.Base(generic), "postgres")
	if err != nil {
		t.Fatal(err)
	}
	if got != postgres {
		t.Fatalf("rollback file = %q, want %q", got, postgres)
	}
}
