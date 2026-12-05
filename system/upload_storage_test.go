package system

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalUploadStorageSavesOpensAndDeletesFiles(t *testing.T) {
	storage := LocalUploadStorage{Directory: filepath.Join(t.TempDir(), "uploads")}
	content := []byte("private file")
	filename, err := storage.Save(readSeekCloser{Reader: bytes.NewReader(content)}, &multipart.FileHeader{
		Filename: "client-name.txt",
		Size:     int64(len(content)),
	}, UploadConfig{
		MaxBytes:         1024,
		AllowedMIMETypes: []string{"text/plain"},
	})
	if err != nil {
		t.Fatal(err)
	}

	file, err := storage.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := io.ReadAll(file)
	if closeErr := file.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil || !bytes.Equal(stored, content) {
		t.Fatalf("unexpected stored file: content=%q error=%v", stored, err)
	}

	if err := storage.Delete(filename); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Open(filename); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted upload should not be readable, got %v", err)
	}
}

func TestLocalUploadStorageRejectsPathTraversalAndSymlinkEscape(t *testing.T) {
	storage := LocalUploadStorage{Directory: filepath.Join(t.TempDir(), "uploads")}
	if _, err := storage.Open("../private.txt"); !errors.Is(err, ErrInvalidUpload) {
		t.Fatalf("path traversal should be rejected, got %v", err)
	}

	if err := os.MkdirAll(storage.Directory, 0700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(storage.Directory, "0123456789abcdef0123456789abcdef.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}
	if _, err := storage.Open(filepath.Base(link)); err == nil {
		t.Fatal("opening a symlink outside the storage directory should fail")
	}
}

func TestUploadDirectoryRejectsSymlinkIntoPublic(t *testing.T) {
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	publicDirectory := filepath.Join(workingDirectory, "public")
	if _, err := os.Stat(publicDirectory); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(publicDirectory, 0700); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := os.Remove(publicDirectory); err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Errorf("remove temporary public directory: %v", err)
			}
		}()
	} else if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "public-link")
	if err := os.Symlink(publicDirectory, link); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}
	if _, err := privateUploadDirectory(filepath.Join(link, "uploads")); err == nil {
		t.Fatal("an upload directory that resolves inside public/ should be rejected")
	}
}

func TestLocalUploadStorageRequiresConfiguredDirectory(t *testing.T) {
	storage := LocalUploadStorage{}
	file := readSeekCloser{Reader: bytes.NewReader([]byte("private file"))}
	_, err := storage.Save(file, &multipart.FileHeader{
		Filename: "file.txt",
		Size:     int64(len("private file")),
	}, UploadConfig{
		Directory:        filepath.Join(t.TempDir(), "uploads"),
		MaxBytes:         1024,
		AllowedMIMETypes: []string{"text/plain"},
	})
	if err == nil {
		t.Fatal("local storage should require its own configured directory")
	}
}
