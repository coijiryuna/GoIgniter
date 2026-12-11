package system

import (
	"bufio"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
)

func (app *App) recoverPanics(next http.Handler) http.Handler {
	logger := app.Logger
	if logger == nil {
		logger = slog.Default()
	}

	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		tracked := &errorResponseWriter{ResponseWriter: writer}
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}

			stack := string(debug.Stack())
			requestID := RequestIDFromRequest(request)
			logger.Error("recovered from HTTP handler panic",
				"request_id", requestID,
				"method", request.Method,
				"path", request.URL.Path,
				"panic", fmt.Sprint(recovered),
				"stack", stack,
			)
			if !tracked.committed {
				app.writeErrorResponse(writer, request, http.StatusInternalServerError, fmt.Sprint(recovered), stack)
			}
		}()
		next.ServeHTTP(tracked, request)
	})
}

func (app *App) writeHTTPError(writer http.ResponseWriter, request *http.Request, status int) {
	app.writeErrorResponse(writer, request, status, "", "")
}

func (app *App) writeErrorResponse(writer http.ResponseWriter, request *http.Request, status int, detail, stack string) {
	requestID := RequestIDFromRequest(request)
	message := http.StatusText(status)
	if message == "" {
		message = "Request failed"
	}

	writer.Header().Set("Cache-Control", "no-store")
	if acceptsJSON(request) {
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.WriteHeader(status)
		response := map[string]string{
			"error":      message,
			"request_id": requestID,
		}
		if app.Debug && detail != "" {
			response["details"] = detail
			response["stack"] = stack
		}
		_ = json.NewEncoder(writer).Encode(response)
		return
	}

	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(status)
	_, _ = fmt.Fprintf(writer,
		"<!doctype html><html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\"><title>%d %s</title></head><body><main><h1>%d · %s</h1><p>The request could not be completed.</p><p>Request ID: <code>%s</code></p>",
		status, message, status, message, requestID,
	)
	if app.Debug && detail != "" {
		_, _ = fmt.Fprintf(writer, "<h2>Diagnostic details</h2><pre>%s</pre><h2>Stack trace</h2><pre>%s</pre>",
			htmlEscape(detail), htmlEscape(stack))
	}
	_, _ = writer.Write([]byte("</main></body></html>"))
}

func acceptsJSON(request *http.Request) bool {
	for _, accept := range strings.Split(request.Header.Get("Accept"), ",") {
		mediaType, parameters, err := mime.ParseMediaType(strings.TrimSpace(accept))
		if err != nil {
			continue
		}
		if quality := parameters["q"]; quality != "" {
			value, err := strconv.ParseFloat(quality, 64)
			if err != nil || value <= 0 {
				continue
			}
		}
		if mediaType == "application/json" || strings.HasSuffix(mediaType, "+json") {
			return true
		}
	}
	return false
}

func htmlEscape(value string) string {
	return html.EscapeString(value)
}

type errorResponseWriter struct {
	http.ResponseWriter
	committed bool
}

func (writer *errorResponseWriter) WriteHeader(status int) {
	if writer.committed {
		return
	}
	writer.committed = true
	writer.ResponseWriter.WriteHeader(status)
}

func (writer *errorResponseWriter) Write(body []byte) (int, error) {
	if !writer.committed {
		writer.WriteHeader(http.StatusOK)
	}
	return writer.ResponseWriter.Write(body)
}

func (writer *errorResponseWriter) Unwrap() http.ResponseWriter {
	return writer.ResponseWriter
}

func (writer *errorResponseWriter) Flush() {
	if err := http.NewResponseController(writer.ResponseWriter).Flush(); err == nil {
		writer.committed = true
	}
}

func (writer *errorResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	connection, buffered, err := http.NewResponseController(writer.ResponseWriter).Hijack()
	if err == nil {
		writer.committed = true
	}
	return connection, buffered, err
}

func (writer *errorResponseWriter) Push(target string, options *http.PushOptions) error {
	pusher, ok := writer.ResponseWriter.(http.Pusher)
	if !ok {
		return http.ErrNotSupported
	}
	return pusher.Push(target, options)
}
