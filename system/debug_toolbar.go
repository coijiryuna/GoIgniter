package system

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"html"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"
)

const debugToolbarMaxResponseBytes = 2 << 20

type debugStatsContextKey struct{}

type debugQueryStat struct {
	Duration time.Duration
	Failed   bool
}

type debugRequestStats struct {
	mu       sync.Mutex
	route    string
	filters  []string
	queries  []debugQueryStat
	duration time.Duration
	heap     uint64
}

func debugStatsFromContext(ctx context.Context) *debugRequestStats {
	stats, _ := ctx.Value(debugStatsContextKey{}).(*debugRequestStats)
	return stats
}

func recordDebugRoute(request *http.Request, route string, filters []string) {
	stats := debugStatsFromContext(request.Context())
	if stats == nil {
		return
	}
	stats.mu.Lock()
	stats.route = route
	stats.filters = append([]string(nil), filters...)
	stats.mu.Unlock()
}

func (stats *debugRequestStats) recordQuery(duration time.Duration, err error) {
	stats.mu.Lock()
	stats.queries = append(stats.queries, debugQueryStat{
		Duration: duration,
		Failed:   err != nil,
	})
	stats.mu.Unlock()
}

func (app *App) debugToolbar(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		stats := &debugRequestStats{}
		ctx := context.WithValue(request.Context(), debugStatsContextKey{}, stats)
		request = request.WithContext(ctx)
		capture := &debugResponseWriter{
			ResponseWriter: writer,
		}
		next.ServeHTTP(capture, request)

		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		stats.mu.Lock()
		stats.duration = time.Since(started)
		stats.heap = after.HeapAlloc
		stats.mu.Unlock()
		capture.finish(renderDebugToolbar(stats, RequestIDFromRequest(request)))
	})
}

func renderDebugToolbar(stats *debugRequestStats, requestID string) []byte {
	stats.mu.Lock()
	defer stats.mu.Unlock()

	var toolbar strings.Builder
	toolbar.WriteString(`<aside id="goigniter-debug-toolbar" aria-label="GoIgniter debug toolbar">`)
	toolbar.WriteString(`<button type="button" aria-expanded="false" aria-controls="goigniter-debug-panel">GoIgniter Debug · `)
	toolbar.WriteString(html.EscapeString(stats.route))
	toolbar.WriteString(`</button><section id="goigniter-debug-panel" hidden><h2>Request diagnostics</h2><dl>`)
	writeDebugItem(&toolbar, "Request ID", requestID)
	writeDebugItem(&toolbar, "Route", stats.route)
	writeDebugItem(&toolbar, "Duration", fmt.Sprintf("%.2f ms", float64(stats.duration.Microseconds())/1000))
	writeDebugItem(&toolbar, "Process heap", fmt.Sprintf("%s allocated", formatBytes(stats.heap)))
	writeDebugItem(&toolbar, "Database queries", fmt.Sprintf("%d", len(stats.queries)))
	writeDebugItem(&toolbar, "Filters", strings.Join(stats.filters, ", "))
	toolbar.WriteString(`</dl><h3>Database query timings</h3><ol>`)
	for index, query := range stats.queries {
		fmt.Fprintf(&toolbar, "<li>Query %d · %.2f ms", index+1, float64(query.Duration.Microseconds())/1000)
		if query.Failed {
			toolbar.WriteString(` · failed`)
		}
		toolbar.WriteString("</li>")
	}
	toolbar.WriteString(`</ol></section></aside><link rel="stylesheet" href="/public/debug-toolbar.css"><script src="/public/debug-toolbar.js" defer></script>`)
	return []byte(toolbar.String())
}

func writeDebugItem(builder *strings.Builder, label, value string) {
	builder.WriteString("<dt>")
	builder.WriteString(html.EscapeString(label))
	builder.WriteString("</dt><dd>")
	builder.WriteString(html.EscapeString(value))
	builder.WriteString("</dd>")
}

func formatBytes(value uint64) string {
	return fmt.Sprintf("%.2f MiB", float64(value)/(1<<20))
}

type debugResponseWriter struct {
	http.ResponseWriter
	status   int
	body     bytes.Buffer
	bypassed bool
}

func (writer *debugResponseWriter) WriteHeader(status int) {
	if writer.status != 0 || writer.bypassed {
		return
	}
	writer.status = status
}

func (writer *debugResponseWriter) Write(body []byte) (int, error) {
	if writer.bypassed {
		return writer.ResponseWriter.Write(body)
	}
	if writer.body.Len()+len(body) > debugToolbarMaxResponseBytes {
		writer.flushBuffered()
		writer.bypassed = true
		return writer.ResponseWriter.Write(body)
	}
	return writer.body.Write(body)
}

func (writer *debugResponseWriter) finish(toolbar []byte) {
	if writer.bypassed {
		return
	}

	body := writer.body.Bytes()
	contentType := writer.Header().Get("Content-Type")
	status := writer.status
	if status == 0 {
		status = http.StatusOK
	}
	if status == http.StatusOK &&
		strings.HasPrefix(strings.ToLower(contentType), "text/html") &&
		writer.Header().Get("Content-Encoding") == "" {
		closeTag := []byte("</body>")
		if index := bytes.LastIndex(bytes.ToLower(body), closeTag); index >= 0 {
			body = append(append(append([]byte(nil), body[:index]...), toolbar...), body[index:]...)
			writer.Header().Set("Cache-Control", "no-store")
			writer.Header().Del("Content-Length")
		}
	}
	writer.ResponseWriter.WriteHeader(status)
	_, _ = writer.ResponseWriter.Write(body)
}

func (writer *debugResponseWriter) flushBuffered() {
	if writer.bypassed {
		return
	}
	status := writer.status
	if status == 0 {
		status = http.StatusOK
	}
	writer.ResponseWriter.WriteHeader(status)
	if writer.body.Len() > 0 {
		_, _ = writer.ResponseWriter.Write(writer.body.Bytes())
		writer.body.Reset()
	}
}

func (writer *debugResponseWriter) Flush() {
	writer.flushBuffered()
	writer.bypassed = true
	_ = http.NewResponseController(writer.ResponseWriter).Flush()
}

func (writer *debugResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	writer.flushBuffered()
	writer.bypassed = true
	return http.NewResponseController(writer.ResponseWriter).Hijack()
}

func (writer *debugResponseWriter) Push(target string, options *http.PushOptions) error {
	pusher, ok := writer.ResponseWriter.(http.Pusher)
	if !ok {
		return http.ErrNotSupported
	}
	return pusher.Push(target, options)
}

func (writer *debugResponseWriter) Unwrap() http.ResponseWriter {
	return writer.ResponseWriter
}
