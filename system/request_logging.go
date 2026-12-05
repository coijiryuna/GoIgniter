package system

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"time"
)

type requestIDContextKey struct{}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *statusRecorder) WriteHeader(status int) {
	if status >= 100 && status < 200 && status != http.StatusSwitchingProtocols {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusRecorder) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(data)
	w.bytes += int64(n)
	return n, err
}

func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *statusRecorder) Flush() {
	_ = w.FlushError()
}

func (w *statusRecorder) FlushError() error {
	err := http.NewResponseController(w.ResponseWriter).Flush()
	if err == nil && w.status == 0 {
		w.status = http.StatusOK
	}
	return err
}

func (w *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	connection, buffered, err := hijacker.Hijack()
	if err == nil && w.status == 0 {
		w.status = http.StatusSwitchingProtocols
	}
	return connection, buffered, err
}

func (w *statusRecorder) Push(target string, options *http.PushOptions) error {
	pusher, ok := w.ResponseWriter.(http.Pusher)
	if !ok {
		return http.ErrNotSupported
	}
	return pusher.Push(target, options)
}

func (w *statusRecorder) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

// RequestLoggingMiddleware assigns a server-generated request ID and logs response metrics.
func RequestLoggingMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return RequestLoggingMiddlewareWithMetrics(logger, nil, next)
}

func RequestLoggingMiddlewareWithMetrics(logger *slog.Logger, metrics *HTTPMetrics, next http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestID, err := newRequestID()
		if err != nil {
			logger.Error("request ID generation failed", "error", err)
			http.Error(writer, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		request = request.WithContext(context.WithValue(request.Context(), requestIDContextKey{}, requestID))
		writer.Header().Set("X-Request-ID", requestID)
		recorder := &statusRecorder{ResponseWriter: writer}
		startedAt := time.Now()
		defer func() {
			status := recorder.statusCode()
			level := slog.LevelInfo
			if status >= http.StatusInternalServerError {
				level = slog.LevelError
			} else if status >= http.StatusBadRequest {
				level = slog.LevelWarn
			}
			logger.LogAttrs(request.Context(), level, "http request",
				slog.String("request_id", requestID),
				slog.String("method", request.Method),
				slog.String("path", request.URL.Path),
				slog.Int("status_code", status),
				slog.Int64("bytes_written", recorder.bytes),
				slog.Int64("duration_ms", time.Since(startedAt).Milliseconds()),
				slog.String("remote_addr", request.RemoteAddr),
			)
			if metrics != nil {
				metrics.record(request.Method, status, recorder.bytes, time.Since(startedAt))
			}
		}()
		next.ServeHTTP(recorder, request)
	})
}

// RequestIDFromRequest returns the server-generated ID assigned by RequestLoggingMiddleware.
func RequestIDFromRequest(request *http.Request) string {
	requestID, _ := request.Context().Value(requestIDContextKey{}).(string)
	return requestID
}

func newRequestID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}
