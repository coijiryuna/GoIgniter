package system

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrInvalidUpload  = errors.New("invalid upload")
	ErrUploadTooLarge = errors.New("upload too large")
)

// UploadConfig constrains upload size, allowed content types, and storage.
type UploadConfig struct {
	Directory        string
	MaxBytes         int64
	AllowedMIMETypes []string
}

// UploadFile is a seekable stored file that can be served with http.ServeContent.
type UploadFile interface {
	io.ReadSeekCloser
	Stat() (os.FileInfo, error)
}

// UploadStorage abstracts private uploaded-file persistence.
type UploadStorage interface {
	Save(multipart.File, *multipart.FileHeader, UploadConfig) (string, error)
	Open(string) (UploadFile, error)
	Delete(string) error
}

// LocalUploadStorage stores files under a private local directory.
type LocalUploadStorage struct {
	Directory string
}

func (s LocalUploadStorage) Save(file multipart.File, header *multipart.FileHeader, config UploadConfig) (string, error) {
	if strings.TrimSpace(s.Directory) == "" {
		return "", errors.New("local upload storage directory is required")
	}
	config.Directory = s.Directory
	return SaveUploadedFile(file, header, config)
}

func (s LocalUploadStorage) Open(filename string) (UploadFile, error) {
	directory, path, err := s.filePath(filename)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	relative, err := filepath.Rel(directory, resolved)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return nil, errors.New("stored file path escapes the configured directory")
	}
	return os.Open(resolved)
}

func (s LocalUploadStorage) Delete(filename string) error {
	_, path, err := s.filePath(filename)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

func (s LocalUploadStorage) filePath(filename string) (string, string, error) {
	if filename == "" || filepath.Base(filename) != filename || strings.ContainsAny(filename, `/\`) || filename == "." || filename == ".." {
		return "", "", fmt.Errorf("%w: invalid stored filename", ErrInvalidUpload)
	}
	directory, err := privateUploadDirectory(s.Directory)
	if err != nil {
		return "", "", err
	}
	return directory, filepath.Join(directory, filename), nil
}

// SaveUploadedFile validates file content and stores it under a random name.
// The returned value is the generated filename, not a path from the client.
func SaveUploadedFile(file multipart.File, header *multipart.FileHeader, config UploadConfig) (string, error) {
	if file == nil || header == nil {
		return "", fmt.Errorf("%w: file is required", ErrInvalidUpload)
	}
	if config.MaxBytes <= 0 {
		return "", errors.New("upload max size must be positive")
	}

	directory, err := privateUploadDirectory(config.Directory)
	if err != nil {
		return "", err
	}
	if header.Size > config.MaxBytes {
		return "", fmt.Errorf("%w: maximum size is %d bytes", ErrUploadTooLarge, config.MaxBytes)
	}
	prefix, err := io.ReadAll(io.LimitReader(file, 512))
	if err != nil {
		return "", err
	}
	if len(prefix) == 0 {
		return "", fmt.Errorf("%w: empty files are not allowed", ErrInvalidUpload)
	}

	contentType := strings.Split(http.DetectContentType(prefix), ";")[0]
	allowed := false
	for _, value := range config.AllowedMIMETypes {
		if strings.EqualFold(strings.TrimSpace(value), contentType) {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", fmt.Errorf("%w: content type %q is not allowed", ErrInvalidUpload, contentType)
	}

	extension, err := safeUploadExtension(contentType)
	if err != nil {
		return "", err
	}
	randomName := make([]byte, 16)
	if _, err := rand.Read(randomName); err != nil {
		return "", err
	}
	filename := hex.EncodeToString(randomName) + extension

	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", err
	}
	directory, err = privateUploadDirectory(directory)
	if err != nil {
		return "", err
	}
	target := filepath.Join(directory, filename)
	output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	reader := io.MultiReader(bytes.NewReader(prefix), io.LimitReader(file, config.MaxBytes-int64(len(prefix))+1))
	written, err := io.Copy(output, reader)
	if err != nil {
		return "", cleanupPartialUpload(output, target, err)
	}
	if written > config.MaxBytes {
		return "", cleanupPartialUpload(output, target, fmt.Errorf("%w: maximum size is %d bytes", ErrUploadTooLarge, config.MaxBytes))
	}
	if err := output.Close(); err != nil {
		if removeErr := os.Remove(target); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return "", errors.Join(err, fmt.Errorf("remove incomplete upload: %w", removeErr))
		}
		return "", err
	}
	return filename, nil
}

func cleanupPartialUpload(output *os.File, target string, cause error) error {
	if closeErr := output.Close(); closeErr != nil && !errors.Is(closeErr, os.ErrClosed) {
		cause = errors.Join(cause, fmt.Errorf("close incomplete upload: %w", closeErr))
	}
	if removeErr := os.Remove(target); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
		cause = errors.Join(cause, fmt.Errorf("remove incomplete upload: %w", removeErr))
	}
	return cause
}

func privateUploadDirectory(directory string) (string, error) {
	if strings.TrimSpace(directory) == "" {
		return "", errors.New("upload directory is required")
	}
	directory, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}
	publicDirectory, err := filepath.Abs("public")
	if err != nil {
		return "", err
	}
	resolvedDirectory, err := resolvePathWithMissing(directory)
	if err != nil {
		return "", err
	}
	resolvedPublic, err := resolvePathWithMissing(publicDirectory)
	if err != nil {
		return "", err
	}
	relativeToPublic, err := filepath.Rel(resolvedPublic, resolvedDirectory)
	if err != nil {
		return "", err
	}
	if relativeToPublic == "." || (relativeToPublic != ".." && !strings.HasPrefix(relativeToPublic, ".."+string(filepath.Separator))) {
		return "", errors.New("uploads must be stored outside public/")
	}
	return directory, nil
}

func resolvePathWithMissing(path string) (string, error) {
	current := path
	missing := make([]string, 0)
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for index := len(missing) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, missing[index])
			}
			return filepath.Clean(resolved), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", err
		}
		missing = append(missing, filepath.Base(current))
		current = parent
	}
}

func safeUploadExtension(contentType string) (string, error) {
	switch contentType {
	case "image/jpeg":
		return ".jpg", nil
	case "image/png":
		return ".png", nil
	case "image/gif":
		return ".gif", nil
	case "application/pdf":
		return ".pdf", nil
	case "text/plain":
		return ".txt", nil
	default:
		if _, _, err := mime.ParseMediaType(contentType); err != nil {
			return "", err
		}
		return "", fmt.Errorf("no safe file extension for content type %q", contentType)
	}
}
