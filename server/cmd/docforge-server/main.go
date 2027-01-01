// Command docforge-server runs the DocForge backend server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"docforge/server/internal/app"
	"docforge/server/internal/core/audit"
	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/clock"
	"docforge/server/internal/core/config"
	"docforge/server/internal/core/database"
	"docforge/server/internal/core/filestore"
	"docforge/server/internal/core/idgen"
	"docforge/server/internal/core/logging"
	"docforge/server/internal/modules/backup"
	"docforge/server/internal/modules/clauses"
	"docforge/server/internal/modules/company"
	"docforge/server/internal/modules/documents"
	"docforge/server/internal/modules/files"
	"docforge/server/internal/modules/identity"
	"docforge/server/internal/modules/masterdata"
	"docforge/server/internal/modules/printing"
)

// Build metadata, injected via -ldflags at release time.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "docforge-server:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("docforge-server", flag.ContinueOnError)
	configPath := fs.String("config", "", "path to YAML config (env overrides still apply)")
	dumpOpenAPI := fs.Bool("dump-openapi", false, "write api/openapi.json and exit (no database required)")
	migrateOnly := fs.Bool("migrate-only", false, "run embedded migrations and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	if version != "dev" {
		cfg.App.ServerVersion = version
	}

	if *dumpOpenAPI {
		if err := cfg.ValidateForOpenAPI(); err != nil {
			return err
		}
		a := app.Build(app.Options{Config: cfg, Logger: logging.New("error", "text")})
		b, err := a.OpenAPIJSON()
		if err != nil {
			return err
		}
		if err := os.MkdirAll("api", 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join("api", "openapi.json"), b, 0o644); err != nil {
			return err
		}
		fmt.Println("wrote api/openapi.json")
		return nil
	}

	if err := cfg.ValidateForServer(); err != nil {
		return err
	}
	logger := logging.New(cfg.Log.Level, cfg.Log.Format)
	now := clock.System{}

	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(rootCtx, cfg.Database)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := database.Migrate(rootCtx, db); err != nil {
		return err
	}
	if *migrateOnly {
		logger.Info("migrations applied")
		return nil
	}

	ids, err := idgen.New(1)
	if err != nil {
		return err
	}
	auditWriter := audit.New(now)

	jwtMgr, err := authx.NewJWTManager(authx.JWTConfig{
		Secret:     cfg.Auth.JWTSecret,
		Issuer:     cfg.Auth.Issuer,
		AccessTTL:  cfg.Auth.AccessTTL(),
		RefreshTTL: cfg.Auth.RefreshTTL(),
	})
	if err != nil {
		return err
	}

	if err := identity.Seed(rootCtx, db, logger, os.Getenv("DOCFORGE_ADMIN_PASSWORD")); err != nil {
		return fmt.Errorf("seed identity: %w", err)
	}
	identityStore := identity.NewStore(db, now)
	identityService := identity.NewService(identityStore, jwtMgr, now, cfg.App.ServerVersion, auditWriter)

	imageStore, err := filestore.New(cfg.Storage.Dir)
	if err != nil {
		return fmt.Errorf("open storage dir: %w", err)
	}
	cacheStore, err := filestore.New(cfg.Print.CacheDir)
	if err != nil {
		return fmt.Errorf("open pdf cache dir: %w", err)
	}
	archiveStore, err := filestore.New(cfg.Print.ArchiveDir)
	if err != nil {
		return fmt.Errorf("open archive dir: %w", err)
	}
	filesService := files.NewService(db, ids, now, imageStore, cacheStore, archiveStore,
		int64(cfg.Storage.MaxUploadMB)<<20, auditWriter)

	companyStore := company.NewStore(db, now)
	if err := companyStore.Seed(rootCtx); err != nil {
		return fmt.Errorf("seed company: %w", err)
	}
	companyService := company.NewService(companyStore, auditWriter)

	masterdataStore := masterdata.NewStore(db, now)
	masterdataService := masterdata.NewService(masterdataStore, now, auditWriter)

	if err := clauses.Seed(rootCtx, db, logger); err != nil {
		return fmt.Errorf("seed clauses: %w", err)
	}
	clausesStore := clauses.NewStore(db, now)
	clausesService := clauses.NewService(clausesStore, auditWriter)

	if err := documents.Seed(rootCtx, db, logger); err != nil {
		return fmt.Errorf("seed documents: %w", err)
	}
	documentsStore := documents.NewStore(db, now)
	documentsService := documents.NewService(documentsStore, now, auditWriter, masterdataService, logger)
	documentsService.SetClauseResolver(clausesService)

	if err := printing.Seed(rootCtx, db, logger); err != nil {
		return fmt.Errorf("seed printing: %w", err)
	}
	renderer := printing.NewPDFRenderer(printing.RendererConfig{
		Enabled:     cfg.Print.Enabled,
		BrowserPath: cfg.Print.BrowserPath,
		BrowserURL:  cfg.Print.BrowserURL,
		Timeout:     time.Duration(cfg.Print.TimeoutSeconds) * time.Second,
		Concurrency: cfg.Print.Concurrency,
		NoSandbox:   cfg.Print.NoSandbox,
	}, logger)
	printingStore := printing.NewStore(db, now)
	printingService := printing.NewService(printingStore, filesService, renderer, cacheStore,
		int64(cfg.Print.MaxCacheMB)<<20, auditWriter, now, logger)
	documentsService.SetTemplateResolver(printingService)
	go printingService.RunCacheJanitor(rootCtx, 6*time.Hour)

	backupService := backup.New(backup.Options{
		Dir:           cfg.Backup.Dir,
		StorageDir:    cfg.Storage.Dir,
		DSN:           cfg.Database.DSN,
		Version:       cfg.App.ServerVersion,
		Enabled:       cfg.Backup.Enabled,
		IntervalHours: cfg.Backup.IntervalHours,
		RetentionDays: cfg.Backup.RetentionDays,
		MysqldumpPath: cfg.Backup.MysqldumpPath,
		MysqlPath:     cfg.Backup.MysqlPath,
		Logger:        logger,
		Audit:         auditWriter,
	})
	backupService.StartScheduler(rootCtx)

	a := app.Build(app.Options{
		Config:     cfg,
		Logger:     logger,
		DB:         db,
		JWT:        jwtMgr,
		Loader:     identityService,
		Identity:   identityService,
		Files:      filesService,
		Company:    companyService,
		MasterData: masterdataService,
		Clauses:    clausesService,
		Documents:  documentsService,
		Printing:   printingService,
		Backup:     backupService,
	})

	srv := &http.Server{
		Addr:              cfg.Server.Bind,
		Handler:           a.Handler(),
		ReadTimeout:       time.Duration(cfg.Server.ReadTimeoutSeconds) * time.Second,
		WriteTimeout:      time.Duration(cfg.Server.WriteTimeoutSeconds) * time.Second,
		IdleTimeout:       time.Duration(cfg.Server.IdleTimeoutSeconds) * time.Second,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("docforge-server listening", "bind", cfg.Server.Bind, "version", version, "commit", commit, "built", date)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-rootCtx.Done():
	}

	shutdownTimeout := time.Duration(cfg.Server.ShutdownTimeoutSeconds) * time.Second
	if shutdownTimeout <= 0 {
		shutdownTimeout = 15 * time.Second
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	logger.Info("shutting down")
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("graceful shutdown failed", "error", err.Error())
	}
	_ = ids
	return nil
}

// ensure slog stays linked for main-level logging helpers in future.
var _ = slog.Default
