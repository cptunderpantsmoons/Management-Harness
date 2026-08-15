// Package api implements the Management Harness management REST API.
package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/cors"
	"go.uber.org/zap"

	"github.com/laiw/management-harness/internal/api/middleware"
	"github.com/laiw/management-harness/internal/core/config"
	"github.com/laiw/management-harness/internal/core/deps"
	"github.com/laiw/management-harness/internal/observability/audit"
	"github.com/laiw/management-harness/internal/web"
)

// Server is the management REST API server.
type Server struct {
	cfg       *config.Config
	deps      *deps.Dependencies
	users     UserStore
	policies  *policyStore
	auditSink *audit.MemorySink
	router    *chi.Mux
	httpSrv   *http.Server
	log       *zap.Logger
}

// NewServer constructs the management API server.
func NewServer(cfg *config.Config, d *deps.Dependencies) *Server {
	s := &Server{
		cfg:       cfg,
		deps:      d,
		users:     NewMemoryUserStore(),
		policies:  newPolicyStore(),
		auditSink: audit.NewMemorySink(),
		log:       zap.L().Named("manager"),
	}
	s.router = s.setupRoutes()
	return s
}

// Router exposes the configured router (used by embedding servers).
func (s *Server) Router() http.Handler { return s.router }

func (s *Server) setupRoutes() *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.NewRateLimiter(1000, time.Minute).Middleware)
	r.Use(cors.New(cors.Options{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Authorization", "Content-Type"},
	}).Handler)

	authMw := middleware.JWTAuth(middleware.AuthConfig{
		JWTSecret:  s.cfg.Manager.JWTSecret,
		AdminToken: s.cfg.Manager.AdminToken,
	})

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(authMw)
		r.Get("/users", s.handleListUsers)
		r.Post("/users", s.handleCreateUser)
		r.Get("/users/{id}", s.handleGetUser)
		r.Put("/users/{id}", s.handleUpdateUser)
		r.Delete("/users/{id}", s.handleDeleteUser)

		r.Get("/users/{id}/keys", s.handleListKeys)
		r.Post("/users/{id}/keys", s.handleCreateKey)
		r.Post("/users/{id}/keys/{key_id}/revoke", s.handleRevokeKey)

		r.Get("/users/{id}/budget", s.handleGetBudget)
		r.Put("/users/{id}/budget", s.handleSetBudget)
		r.Get("/budget/usage", s.handleGetUsage)

		r.Get("/policies", s.handleListPolicies)
		r.Post("/policies", s.handleCreatePolicy)
		r.Put("/policies/{id}", s.handleUpdatePolicy)
		r.Post("/policies/{id}/activate", s.handleActivatePolicy)

		r.Get("/audit/events", s.handleListAuditEvents)
		r.Get("/audit/export", s.handleExportAudit)
		r.Get("/audit/verify", s.handleVerifyAudit)
	})

	r.NotFound(web.Handler().ServeHTTP)
	return r
}

// Start launches the HTTP server.
func (s *Server) Start() error {
	addr := fmt.Sprintf("%s:%d", s.cfg.Manager.Host, s.cfg.Manager.Port)
	s.log.Info("starting management API", zap.String("addr", addr))
	s.httpSrv = &http.Server{Addr: addr, Handler: s.router}
	if err := s.httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Shutdown gracefully stops the server.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.httpSrv == nil {
		return nil
	}
	return s.httpSrv.Shutdown(ctx)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = encodeJSON(w, v)
}
