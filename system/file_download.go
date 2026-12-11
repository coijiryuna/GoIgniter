package system

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

// FileDownloader provides file download helpers.
type FileDownloader struct{}

// NewFileDownloader creates a new file downloader.
func NewFileDownloader() *FileDownloader {
	return &FileDownloader{}
}

// Download sends a file as a download response.
func (d *FileDownloader) Download(w http.ResponseWriter, path string, filename string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return err
	}

	if filename == "" {
		filename = filepath.Base(path)
	}

	// Determine content type
	contentType := mime.TypeByExtension(filepath.Ext(filename))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Content-Length", strconv.FormatInt(stat.Size(), 10))

	_, err = io.Copy(w, file)
	return err
}

// DownloadInline sends a file for inline viewing.
func (d *FileDownloader) DownloadInline(w http.ResponseWriter, path string, filename string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return err
	}

	if filename == "" {
		filename = filepath.Base(path)
	}

	contentType := mime.TypeByExtension(filepath.Ext(filename))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	w.Header().Set("Content-Length", strconv.FormatInt(stat.Size(), 10))

	_, err = io.Copy(w, file)
	return err
}

// DownloadRange supports HTTP range requests for resumable downloads.
func (d *FileDownloader) DownloadRange(w http.ResponseWriter, r *http.Request, path string, filename string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return err
	}

	if filename == "" {
		filename = filepath.Base(path)
	}

	contentType := mime.TypeByExtension(filepath.Ext(filename))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	// Handle range request
	rangeHeader := r.Header.Get("Range")
	if rangeHeader != "" {
		// Parse range
		var start, end int64
		fmt.Sscanf(rangeHeader, "bytes=%d-%d", &start, &end)
		if end == 0 {
			end = stat.Size() - 1
		}

		if start > stat.Size()-1 {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return nil
		}

		if end >= stat.Size() {
			end = stat.Size() - 1
		}

		length := end - start + 1

		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, stat.Size()))
		w.Header().Set("Content-Length", strconv.FormatInt(length, 10))
		w.Header().Set("Accept-Ranges", "bytes")
		w.WriteHeader(http.StatusPartialContent)

		file.Seek(start, io.SeekStart)
		_, err = io.CopyN(w, file, length)
		return err
	}

	// Full download
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Content-Length", strconv.FormatInt(stat.Size(), 10))
	w.Header().Set("Accept-Ranges", "bytes")

	_, err = io.Copy(w, file)
	return err
}

// DefaultFileDownloader is the global instance.
var DefaultFileDownloader = NewFileDownloader()

// Download is a convenience function.
func Download(w http.ResponseWriter, path string, filename string) error {
	return DefaultFileDownloader.Download(w, path, filename)
}

// DownloadInline is a convenience function.
func DownloadInline(w http.ResponseWriter, path string, filename string) error {
	return DefaultFileDownloader.DownloadInline(w, path, filename)
}

// DownloadRange is a convenience function.
func DownloadRange(w http.ResponseWriter, r *http.Request, path string, filename string) error {
	return DefaultFileDownloader.DownloadRange(w, r, path, filename)
}