// Package app assembles the HTTP router, middleware and module routes.
package app

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/config"
	"docforge/server/internal/core/database"
	"docforge/server/internal/core/httpx"
	"docforge/server/internal/modules/auditapi"
	"docforge/server/internal/modules/backup"
	"docforge/server/internal/modules/clauses"
	"docforge/server/internal/modules/company"
	"docforge/server/internal/modules/documents"
	"docforge/server/internal/modules/files"
	"docforge/server/internal/modules/identity"
	"docforge/server/internal/modules/masterdata"
	"docforge/server/internal/modules/printing"
)

const defaultRequestBodyLimit = 4 << 20

// Options carries the dependencies needed to build the application.
type Options struct {
	Config     *config.Config
	Logger     *slog.Logger
	DB         *sql.DB
	JWT        *authx.JWTManager
	Loader     authx.UserLoader
	Identity   *identity.Service
	Files      *files.Service
	Company    *company.Service
	MasterData *masterdata.Service
	Clauses    *clauses.Service
	Documents  *documents.Service
	Printing   *printing.Service
	Backup     *backup.Service
}

// App holds the router and huma API.
type App struct {
	router chi.Router
	api    huma.API
	logger *slog.Logger
	db     *sql.DB
}

// Build constructs the router, middleware chain and all module routes.
func Build(opts Options) *App {
	cfg := opts.Config
	if cfg == nil {
		cfg = config.Default()
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	httpx.InstallHumaErrorHook()

	router := chi.NewRouter()

	uploadLimit := int64(cfg.Storage.MaxUploadMB+1) << 20
	router.Use(BodyLimit(defaultRequestBodyLimit, map[string]int64{
		"/api/v1/files":                  uploadLimit,
		"/api/v1/backups/restore-upload": 2 << 30,
	}))
	router.Use(Recover(logger))
	router.Use(Trace)
	router.Use(AccessLog(logger))
	router.Use(CORS(cfg.Server.AllowedOrigins))
	if opts.JWT != nil && opts.Loader != nil {
		router.Use(authx.NewAuthenticator(opts.JWT, opts.Loader, logger).Middleware)
	}

	hcfg := huma.DefaultConfig("DocForge API", "1.0.0")
	hcfg.Info.Description = "DocForge 单据坊服务端 API"
	hcfg.CreateHooks = nil
	hcfg.Transformers = nil
	hcfg.OpenAPIPath = ""
	hcfg.DocsPath = ""
	hcfg.SchemasPath = ""
	hcfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearerAuth": {
			Type:         "http",
			Scheme:       "bearer",
			BearerFormat: "JWT",
			Description:  "Access token from POST /api/v1/auth/login",
		},
	}
	api := humachi.New(router, hcfg)

	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, apperr.NotFound("接口不存在"))
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, apperr.New(apperr.CodeValidation, "请求方法不支持").WithStatus(http.StatusMethodNotAllowed))
	})

	router.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "docforge-server"})
	})
	router.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := database.Health(r.Context(), opts.DB); err != nil {
			httpx.JSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready", "database": err.Error()})
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"status": "ready", "database": "ok"})
	})

	identity.Register(api, opts.Identity)
	files.Register(api, router, opts.Files)
	company.Register(api, opts.Company)
	masterdata.Register(api, opts.MasterData)
	masterdata.RegisterEmployeeRoutes(api, opts.MasterData)
	clauses.Register(api, opts.Clauses)
	documents.Register(api, opts.Documents)
	printing.Register(api, router, opts.Printing)
	backup.Register(api, router, opts.Backup)
	auditapi.Register(api, opts.DB)

	return &App{router: router, api: api, logger: logger, db: opts.DB}
}

// Handler returns the root http.Handler.
func (a *App) Handler() http.Handler { return a.router }

// API returns the huma API (OpenAPI generation, tests).
func (a *App) API() huma.API { return a.api }

// Router returns the chi router (tests mount extra routes).
func (a *App) Router() chi.Router { return a.router }

// OpenAPIJSON returns the indented OpenAPI document.
func (a *App) OpenAPIJSON() ([]byte, error) {
	b, err := json.MarshalIndent(a.api.OpenAPI(), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
