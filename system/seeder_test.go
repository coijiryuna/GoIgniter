package system

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSeederFilesSortsSQLFiles(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"Second.sql", "First.sql", "ignore.txt"} {
		if err := os.WriteFile(filepath.Join(directory, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}

	files, err := seederFiles(directory, "")
	if err != nil {
		t.Fatal(err)
	}
	got := []string{filepath.Base(files[0]), filepath.Base(files[1])}
	want := []string{"First.sql", "Second.sql"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("seeder files = %v, want %v", got, want)
	}
}

func TestSeederFilesRejectsPathTraversal(t *testing.T) {
	directory := t.TempDir()
	if _, err := seederFiles(directory, "../outside"); err == nil {
		t.Fatal("expected invalid seeder name error")
	}
}

func TestSeederFilesSelectsNamedSeeder(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "Users.sql")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}

	files, err := seederFiles(directory, "Users.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != path {
		t.Fatalf("seeder files = %v, want [%s]", files, path)
	}
}
