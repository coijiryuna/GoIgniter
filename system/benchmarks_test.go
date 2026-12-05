package system

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func BenchmarkRouterDispatch(b *testing.B) {
	router := NewRouter()
	router.Get("/users/:id", func(controller *BaseController) {
		if controller.Param("id") == "" {
			b.Error("route parameter was not populated")
		}
	})
	request := httptest.NewRequest(http.MethodGet, "/users/42", nil)
	writer := newBenchmarkResponseWriter()
	b.ReportAllocs()

	for b.Loop() {
		writer.reset()
		router.ServeHTTP(writer, request)
	}
}

func BenchmarkTemplateRenderCached(b *testing.B) {
	directory := b.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "bench.html"), []byte("Hello, {{.Name}}"), 0600); err != nil {
		b.Fatal(err)
	}
	renderer := NewTemplateRenderer(directory, "production")
	writer := newBenchmarkResponseWriter()
	data := struct{ Name string }{Name: "GoIgniter"}
	b.ReportAllocs()

	for b.Loop() {
		writer.reset()
		if err := renderer.Render(writer, "bench.html", data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDatabasePoolPing(b *testing.B) {
	registerBenchmarkSQLDriver()
	pool, err := sql.Open("goigniter-benchmark-pool", "")
	if err != nil {
		b.Fatal(err)
	}
	defer pool.Close()
	pool.SetMaxOpenConns(10)
	pool.SetMaxIdleConns(5)
	b.ReportAllocs()

	for b.Loop() {
		if err := pool.PingContext(context.Background()); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkConfiguredDatabasePoolPing(b *testing.B) {
	driverName := normalizeDatabaseDriver(os.Getenv("GOIGNITER_BENCH_DATABASE_DRIVER"))
	dataSourceName := os.Getenv("GOIGNITER_BENCH_DATABASE_DSN")
	if driverName == "" || dataSourceName == "" {
		b.Skip("set GOIGNITER_BENCH_DATABASE_DRIVER and GOIGNITER_BENCH_DATABASE_DSN to benchmark a live database pool")
	}
	pool, err := sql.Open(driverName, dataSourceName)
	if err != nil {
		b.Fatal(err)
	}
	defer pool.Close()
	configurePool(pool, DefaultDatabaseOptions(driverName, dataSourceName))
	if err := pool.PingContext(context.Background()); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()

	for b.Loop() {
		if err := pool.PingContext(context.Background()); err != nil {
			b.Fatal(err)
		}
	}
}

type benchmarkResponseWriter struct {
	header http.Header
}

func newBenchmarkResponseWriter() *benchmarkResponseWriter {
	return &benchmarkResponseWriter{header: make(http.Header)}
}

func (w *benchmarkResponseWriter) Header() http.Header {
	return w.header
}

func (w *benchmarkResponseWriter) WriteHeader(int) {}

func (w *benchmarkResponseWriter) Write(data []byte) (int, error) {
	return len(data), nil
}

func (w *benchmarkResponseWriter) reset() {
	clear(w.header)
}

var registerBenchmarkDriver sync.Once

func registerBenchmarkSQLDriver() {
	registerBenchmarkDriver.Do(func() {
		sql.Register("goigniter-benchmark-pool", benchmarkSQLDriver{})
	})
}

type benchmarkSQLDriver struct{}

func (benchmarkSQLDriver) Open(string) (driver.Conn, error) {
	return benchmarkSQLConn{}, nil
}

type benchmarkSQLConn struct{}

func (benchmarkSQLConn) Prepare(string) (driver.Stmt, error) {
	return nil, driver.ErrSkip
}

func (benchmarkSQLConn) Close() error {
	return nil
}

func (benchmarkSQLConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not supported by the benchmark driver")
}

func (benchmarkSQLConn) Ping(context.Context) error {
	return nil
}
