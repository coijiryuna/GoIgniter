package system

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

// App initializes the HTTP server.
type App struct {
	Router                *Router
	Server                *http.Server
	Logger                *slog.Logger
	Debug                 bool
	HealthEnabled         bool
	Metrics               *HTTPMetrics
	ShutdownTimeout       time.Duration
	ReadinessCheckTimeout time.Duration

	readinessMu     sync.RWMutex
	readinessChecks []namedReadinessCheck
}

func NewApp() *App {
	return newApp(DefaultServerOptions())
}

// NewAppWithOptions creates an application with explicit server settings.
func NewAppWithOptions(options ServerOptions) (*App, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	app := newApp(options)
	if options.MetricsEnabled {
		app.EnableMetrics()
	}
	return app, nil
}

func newApp(options ServerOptions) *App {
	router := NewRouter()
	return &App{
		Router:                router,
		HealthEnabled:         true,
		ShutdownTimeout:       options.ShutdownTimeout,
		ReadinessCheckTimeout: options.ReadinessCheckTimeout,
		Server: &http.Server{
			ReadHeaderTimeout: options.ReadHeaderTimeout,
			ReadTimeout:       options.ReadTimeout,
			WriteTimeout:      options.WriteTimeout,
			IdleTimeout:       options.IdleTimeout,
		},
	}
}

func (app *App) Run(address string) error {
	return app.RunContext(context.Background(), address)
}

func (app *App) RunContext(ctx context.Context, address string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		if closeErr := DefaultServerSessions().Close(); closeErr != nil {
			slog.Error("failed to close session store after listen failure", "error", closeErr)
		}
		return err
	}
	return app.serve(ctx, listener)
}

func (app *App) EnableMetrics() {
	if app.Metrics == nil {
		app.Metrics = NewHTTPMetrics()
	}
}

func (app *App) handler() http.Handler {
	app.Router.SetErrorHandler(app.writeHTTPError)
	mux := http.NewServeMux()
	mux.Handle("/public/", http.StripPrefix("/public/", http.FileServer(http.Dir("public"))))
	if app.HealthEnabled {
		mux.HandleFunc(HealthPath, healthHandler)
		mux.HandleFunc(ReadinessPath, app.readinessHandler)
	}
	if app.Metrics != nil {
		mux.Handle(MetricsPath, app.Metrics.Handler())
	}
	mux.Handle("/", app.Router)
	var handler http.Handler = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		setSecurityHeaders(writer, request, "")
		mux.ServeHTTP(writer, request)
	})
	handler = app.recoverPanics(handler)
	if app.Debug {
		handler = app.debugToolbar(handler)
	}
	return RequestLoggingMiddlewareWithMetrics(app.Logger, app.Metrics, handler)
}

func (app *App) serve(ctx context.Context, listener net.Listener) error {
	defer func() {
		if err := DefaultServerSessions().Close(); err != nil {
			slog.Error("failed to close session store", "error", err)
		}
	}()
	app.Server.Addr = listener.Addr().String()
	if app.Logger == nil {
		app.Logger = slog.Default()
	}
	app.Server.ErrorLog = slog.NewLogLogger(app.Logger.Handler(), slog.LevelError)
	app.Server.Handler = app.handler()

	slog.Info("GoIgniter server started", "address", listener.Addr().String())

	serverStopped := make(chan struct{})
	shutdownResult := make(chan error, 1)
	go func() {
		select {
		case <-ctx.Done():
			shutdownTimeout := app.ShutdownTimeout
			if shutdownTimeout <= 0 {
				shutdownTimeout = DefaultServerOptions().ShutdownTimeout
			}
			shutdownContext, cancel := context.WithTimeout(
				context.Background(),
				shutdownTimeout,
			)
			defer cancel()
			err := app.Server.Shutdown(shutdownContext)
			if err != nil {
				slog.Error("graceful server shutdown failed", "error", err)
				if closeErr := app.Server.Close(); closeErr != nil {
					slog.Error("forced server close failed", "error", closeErr)
				}
			}
			shutdownResult <- err
		case <-serverStopped:
			shutdownResult <- nil
		}
	}()

	err := app.Server.Serve(listener)
	close(serverStopped)
	if errors.Is(err, http.ErrServerClosed) {
		return <-shutdownResult
	}
	<-shutdownResult
	return err
}
