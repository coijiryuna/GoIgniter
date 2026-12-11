package main

import (
	"context"
	"errors"
	"fmt"
	config "goigniter/app/Config"
	"goigniter/system"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"unicode"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(os.Args); err != nil {
		slog.Error("application stopped with error", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	envLoaded, err := config.LoadEnvironment(".env")
	if err != nil {
		return fmt.Errorf("gagal membaca .env: %w", err)
	}
	if !envLoaded {
		slog.Info(".env tidak ditemukan; menggunakan environment process")
	}

	if len(args) > 1 && args[1] == "routes" {
		return runRoutesCommand()
	}
	if len(args) > 1 && args[1] == "config:validate" {
		return runConfigValidateCommand()
	}
	if len(args) > 1 && args[1] == "make:filter" {
		return runFilterCommand(args)
	}
	if len(args) > 1 && args[1] == "make:command" {
		return runCommandCommand(args)
	}
	if len(args) > 1 && args[1] == "make:controller" {
		runControllerCommand(args)
		return nil
	}
	if len(args) > 1 && args[1] == "make:entity" {
		runEntityCommand(args)
		return nil
	}
	if len(args) > 1 && args[1] == "make:migration" {
		return runMigrationCommand(args, config.DatabaseConfig{})
	}
	if len(args) > 1 && args[1] == "make:seeder" {
		return runSeederCommand(args, config.DatabaseConfig{})
	}
	if len(args) > 1 && args[1] == "make:model" {
		runModelCommand(args)
		return nil
	}
	if len(args) > 1 && args[1] == "db:seed" {
		databaseConfig, err := config.DatabaseConfigFromEnvironment()
		if err != nil {
			return err
		}
		return runSeederCommand(args, databaseConfig)
	}
	if len(args) > 1 && (args[1] == "migrate" || args[1] == "migrate:rollback") {
		databaseConfig, err := config.DatabaseConfigFromEnvironment()
		if err != nil {
			return err
		}
		return runMigrationCommand(args, databaseConfig)
	}
	appConfig, err := config.LoadFromEnvironment()
	if err != nil {
		return err
	}

	if err := system.ConfigureBaseURL(appConfig.App.BaseURL); err != nil {
		return err
	}
	system.ConfigureDefaultTemplateRenderer(appConfig.Templates.Directory, appConfig.App.Environment)
	if appConfig.Database.Configured {
		if err := system.ConfigureDefaultDatabase(appConfig.Database.Options); err != nil {
			return fmt.Errorf("gagal menginisialisasi konfigurasi database: %w", err)
		}
	}

	app, err := system.NewAppWithOptions(appConfig.Server.Options)
	if err != nil {
		return fmt.Errorf("konfigurasi server tidak valid: %w", err)
	}
	app.Debug = appConfig.App.Environment == "development"
	if err := system.ConfigureDefaultServerSessionsWithOptions(appConfig.Session.SystemOptions()); err != nil {
		return fmt.Errorf("gagal menginisialisasi session store: %w", err)
	}
	sessionManager := system.DefaultServerSessions()
	sessionsTransferred := false
	defer func() {
		if !sessionsTransferred {
			if err := sessionManager.Close(); err != nil {
				slog.Error("gagal menutup session store", "error", err)
			}
		}
	}()

	var sharedSecurityStore *system.RedisSecurityStore
	if appConfig.Security.SharedState == "redis" {
		store, err := system.NewRedisSecurityStore(
			appConfig.Security.SharedRedis.SystemOptions(),
			appConfig.Security.SharedRedisPrefix,
		)
		if err != nil {
			return fmt.Errorf("gagal menginisialisasi security store: %w", err)
		}
		sharedSecurityStore = store
		defer func() {
			if err := sharedSecurityStore.Close(); err != nil {
				slog.Error("gagal menutup security store", "error", err)
			}
		}()
	}

	if err := config.DefaultFilters(appConfig, sharedSecurityStore).Register(app.Router); err != nil {
		return fmt.Errorf("gagal mendaftarkan filter: %w", err)
	}

	authAttempts := system.NewAuthAttemptProtector(
		appConfig.Security.AccountMaxFailures,
		appConfig.Security.AccountCooldown,
	)
	authAttempts.SharedStore = sharedSecurityStore
	if err := system.ConfigureDefaultAuthAttemptProtector(authAttempts); err != nil {
		return fmt.Errorf("gagal menginisialisasi proteksi login: %w", err)
	}

	config.RegisterRoutes(app.Router, appConfig)
	if appConfig.Database.Configured {
		if err := app.AddReadinessCheck("database", func(ctx context.Context) error {
			db, err := system.DefaultDBContext(ctx)
			if err != nil {
				return err
			}
			return db.PingContext(ctx)
		}); err != nil {
			return fmt.Errorf("gagal mendaftarkan readiness check database: %w", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	sessionsTransferred = true
	return app.RunContext(ctx, appConfig.Server.Address)
}

func runRoutesCommand() error {
	appConfig, err := config.LoadFromEnvironment()
	if err != nil {
		return err
	}
	router := system.NewRouter()
	config.RegisterRoutes(router, appConfig)
	fmt.Printf("%-7s %-32s %s\\n", "METHOD", "PATH", "NAME")
	for _, route := range router.Routes() {
		name := route.Name
		if name == "" {
			name = "-"
		}
		fmt.Printf("%-7s %-32s %s\\n", route.Method, route.Path, name)
	}
	return nil
}

func runConfigValidateCommand() error {
	if _, err := config.LoadFromEnvironment(); err != nil {
		return err
	}
	fmt.Println("Configuration valid")
	return nil
}

func runFilterCommand(args []string) error {
	if len(args) != 3 || !validControllerName(args[2]) {
		return errors.New("usage: go run main.go make:filter FilterName")
	}
	name := args[2]
	path := "app/Filters/" + name + ".go"
	if err := os.MkdirAll("app/Filters", 0755); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("filter already exists: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	template := `package filters

import "goigniter/system"

// ` + name + ` is a generated request filter.
type ` + name + ` struct{}

func (` + name + `) Before(*system.RequestContext) bool { return true }
func (` + name + `) After(*system.RequestContext) {}
`
	if err := os.WriteFile(path, []byte(template), 0644); err != nil {
		return err
	}
	fmt.Println("Filter created:", path)
	return nil
}

func runCommandCommand(args []string) error {
	if len(args) != 3 || !validControllerName(args[2]) {
		return errors.New("usage: go run main.go make:command CommandName")
	}
	name := args[2]
	path := "app/Commands/" + name + ".go"
	if err := os.MkdirAll("app/Commands", 0755); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("command already exists: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	template := `package commands

// ` + name + ` is a generated application command.
type ` + name + ` struct{}

func (c ` + name + `) Run(args []string) error { return nil }
`
	if err := os.WriteFile(path, []byte(template), 0644); err != nil {
		return err
	}
	fmt.Println("Command created:", path)
	return nil
}

func runMigrationCommand(args []string, databaseConfig config.DatabaseConfig) error {
	command := args[1]

	if command == "make:migration" {
		if len(args) < 3 {
			println("Penggunaan: go run main.go make:migration NamaMigration")
			return nil
		}
		name := args[2]
		if !validControllerName(name) {
			println("Nama migration tidak valid")
			return nil
		}

		path := "migrations/" + name + ".sql"
		downPath := "migrations/" + name + ".down.sql"
		if err := os.MkdirAll("migrations", 0755); err != nil {
			return err
		}

		template := "-- SQL migration: " + name + "\n"
		downTemplate := "-- Rollback migration: " + name + "\n"
		if _, err := os.Stat(path); err == nil {
			println("Migration sudah ada:", path)
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := os.WriteFile(path, []byte(template), 0644); err != nil {
			return err
		}
		if err := os.WriteFile(downPath, []byte(downTemplate), 0644); err != nil {
			return err
		}
		println("Migration berhasil dibuat:", path)
		return nil
	}

	if !databaseConfig.Configured {
		return errors.New("konfigurasi database belum tersedia untuk migration")
	}
	db, err := system.OpenWithOptions(databaseConfig.Options)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			slog.Error("gagal menutup database migration", "error", err)
		}
	}()

	runner := system.NewMigrationRunner(db, "migrations")
	if command == "migrate:rollback" {
		name, err := runner.Rollback()
		if err != nil {
			return err
		}
		println("Rollback berhasil:", name)
		return nil
	}

	applied, err := runner.Migrate()
	if err != nil {
		return err
	}
	if len(applied) == 0 {
		println("Tidak ada migration baru")
		return nil
	}
	for _, name := range applied {
		println("Migration diterapkan:", name)
	}
	return nil
}

func runSeederCommand(args []string, databaseConfig config.DatabaseConfig) error {
	command := args[1]
	const directory = "database/seeders"

	if command == "make:seeder" {
		if len(args) != 3 {
			return errors.New("usage: go run main.go make:seeder SeederName")
		}
		name := args[2]
		if !validControllerName(name) {
			return errors.New("invalid seeder name")
		}
		if err := os.MkdirAll(directory, 0755); err != nil {
			return err
		}
		path := directory + "/" + name + ".sql"
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("seeder already exists: %s", path)
		} else if !os.IsNotExist(err) {
			return err
		}
		template := "-- Seeder: " + name + "\n-- Keep statements idempotent; db:seed can run this file repeatedly.\nSELECT 1;\n"
		if err := os.WriteFile(path, []byte(template), 0644); err != nil {
			return err
		}
		fmt.Println("Seeder created:", path)
		return nil
	}

	if len(args) > 3 {
		return errors.New("usage: go run main.go db:seed [SeederName]")
	}
	if !databaseConfig.Configured {
		return errors.New("database configuration is required for db:seed")
	}
	db, err := system.OpenWithOptions(databaseConfig.Options)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			slog.Error("failed to close database seeder", "error", err)
		}
	}()

	name := ""
	if len(args) == 3 {
		name = args[2]
	}
	seeded, err := system.NewSeederRunner(db, directory).Seed(name)
	if err != nil {
		return err
	}
	for _, seeder := range seeded {
		fmt.Println("Seeder executed:", seeder)
	}
	return nil
}

func runControllerCommand(args []string) {
	if len(args) < 3 {
		println("Penggunaan: go run main.go make:controller NamaController")
		return
	}

	name := args[2]
	if !validControllerName(name) {
		println("Nama controller tidak valid")
		return
	}

	path := "app/Controllers/" + name + ".go"
	template := `package controllers

import "goigniter/system"

// ` + name + ` is a generated controller.
type ` + name + ` struct {
	system.BaseController
}

func (c *` + name + `) Index() {
	_ = c.JSON(200, map[string]string{"message": "Hello"})
}
`

	if _, err := os.Stat(path); err == nil {
		println("Controller sudah ada:", path)
		return
	}
	if err := os.WriteFile(path, []byte(template), 0644); err != nil {
		panic(err)
	}
	println("Controller berhasil dibuat:", path)
}

func runEntityCommand(args []string) {
	if len(args) < 3 {
		println("Penggunaan: go run main.go make:entity NamaEntity")
		return
	}

	name := args[2]
	if !validControllerName(name) {
		println("Nama entity tidak valid")
		return
	}

	path := "app/Models/" + name + ".go"
	template := `package models

import "goigniter/system"

// ` + name + ` is a generated entity.
type ` + name + ` struct {
	system.BaseEntity
	ID int ` + "`db:\"id\" json:\"id\"`" + `
}

func New` + name + `() *` + name + ` {
	entity := &` + name + `{}
	entity.BaseEntity.Init(entity)
	return entity
}

func New` + name + `FromMap(data map[string]any) (*` + name + `, error) {
	entity := New` + name + `()
	if err := entity.BaseEntity.Hydrate(entity, data); err != nil {
		return nil, err
	}
	return entity, nil
}

func (e *` + name + `) Fill(data map[string]any) error {
	return e.BaseEntity.Fill(e, data)
}
`

	if _, err := os.Stat(path); err == nil {
		println("Entity sudah ada:", path)
		return
	}
	if err := os.WriteFile(path, []byte(template), 0644); err != nil {
		panic(err)
	}
	println("Entity berhasil dibuat:", path)
}

func runModelCommand(args []string) {
	if len(args) < 3 {
		println("Penggunaan: go run main.go make:model NamaModel")
		return
	}

	name := args[2]
	if !validControllerName(name) {
		println("Nama model tidak valid")
		return
	}

	path := "app/Models/" + name + "Model.go"
	template := `package models

import "goigniter/system"

// ` + name + `Model provides CRUD operations for ` + name + ` entities.
type ` + name + `Model struct {
	*system.BaseModel
}

func New` + name + `Model(db *system.DB) *` + name + `Model {
	return &` + name + `Model{
		BaseModel: system.NewBaseModel(db, "` + strings.ToLower(name) + `s"),
	}
}
`

	if _, err := os.Stat(path); err == nil {
		println("Model sudah ada:", path)
		return
	}
	if err := os.WriteFile(path, []byte(template), 0644); err != nil {
		panic(err)
	}
	println("Model berhasil dibuat:", path)
}

func validControllerName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return strings.TrimSpace(name) == name
}
