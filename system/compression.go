package system

import (
	"compress/gzip"
	"compress/flate"
	"io"
	"net/http"
	"strings"
)

// CompressionMiddleware provides gzip/deflate compression for HTTP responses.
type CompressionMiddleware struct {
	level int
	types []string
}

// NewCompressionMiddleware creates a new compression middleware.
func NewCompressionMiddleware(level int) *CompressionMiddleware {
	if level < 1 || level > 9 {
		level = 6
	}
	return &CompressionMiddleware{
		level: level,
		types: []string{
			"text/html", "text/css", "text/plain", "text/javascript",
			"application/javascript", "application/json", "application/xml",
			"application/rss+xml", "image/svg+xml",
		},
	}
}

// Middleware returns the HTTP middleware.
func (m *CompressionMiddleware) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check if client accepts compression
		acceptEncoding := r.Header.Get("Accept-Encoding")
		if acceptEncoding == "" {
			next.ServeHTTP(w, r)
			return
		}

		// Determine compression type
		var encoding string
		if strings.Contains(acceptEncoding, "gzip") {
			encoding = "gzip"
		} else if strings.Contains(acceptEncoding, "deflate") {
			encoding = "deflate"
		} else {
			next.ServeHTTP(w, r)
			return
		}

		// Check content type
		// We'll check after the handler runs

		// Create compressed writer
		var writer io.Writer
		var closer io.Closer

		if encoding == "gzip" {
			gw, err := gzip.NewWriterLevel(w, m.level)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			writer = gw
			closer = gw
		} else {
			fw, err := flate.NewWriter(w, m.level)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			writer = fw
			closer = fw
		}

		// Set headers
		w.Header().Set("Content-Encoding", encoding)
		w.Header().Set("Vary", "Accept-Encoding")

		// Wrap response writer
		cw := &compressedWriter{
			ResponseWriter: w,
			writer:        writer,
			closer:        closer,
		}

		next.ServeHTTP(cw, r)

		closer.Close()
	})
}

// compressedWriter wraps http.ResponseWriter to compress output.
type compressedWriter struct {
	http.ResponseWriter
	writer io.Writer
	closer io.Closer
}

func (cw *compressedWriter) Write(b []byte) (int, error) {
	return cw.writer.Write(b)
}

// DefaultCompressionMiddleware is the global instance.
var DefaultCompressionMiddleware = NewCompressionMiddleware(6)

// Compression is a convenience function.
func Compression(next http.Handler) http.Handler {
	return DefaultCompressionMiddleware.Middleware(next)
}