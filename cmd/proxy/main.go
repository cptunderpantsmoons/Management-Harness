// Command proxy is the Management Harness AI proxy gateway (OpenAI-compatible).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"

	"github.com/laiw/management-harness/internal/bootstrap"
	"github.com/laiw/management-harness/internal/components/auth"
	"github.com/laiw/management-harness/internal/components/guardian"
	"github.com/laiw/management-harness/internal/core/deps"
	"github.com/laiw/management-harness/internal/core/interfaces"
	"github.com/laiw/management-harness/internal/core/models"
)

func main() {
	configFile := os.Getenv("MH_CONFIG_FILE")
	d, err := bootstrap.Build(configFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to bootstrap: %v\n", err)
		os.Exit(1)
	}
	defer bootstrap.Shutdown(d)

	router := setupRouter(d)
	addr := fmt.Sprintf("%s:%d", d.Config.Server.Host, d.Config.Server.Port)
	zap.L().Info("starting proxy", zap.String("addr", addr))

	srv := &http.Server{Addr: addr, Handler: router}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			zap.L().Fatal("proxy server error", zap.Error(err))
		}
	}()

	gracefulShutdown(srv)
}

func setupRouter(d *deps.Dependencies) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)

	r.Handle("/metrics", d.Metrics.Handler())
	r.Get("/healthz", handleHealth)
	r.Get("/readyz", handleReady)
	r.Get("/livez", handleLive)

	if d.Config.Proxy.RequireAuth {
		r.Group(func(r chi.Router) {
			r.Use(d.Auth.Middleware)
			registerProxyRoutes(r, d)
		})
	} else {
		registerProxyRoutes(r, d)
	}
	return r
}

func registerProxyRoutes(r chi.Router, d *deps.Dependencies) {
	r.Post("/v1/chat/completions", handleChatCompletion(d))
	r.Post("/v1/chat/completions/stream", handleChatStream(d))
	r.Post("/v1/messages", handleAnthropicMessages(d))
}

func handleChatCompletion(d *deps.Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req, ok := resolveRequest(w, r, d)
		if !ok {
			return
		}
		provider := selectProvider(d, req)
		if provider == nil {
			writeErr(w, http.StatusServiceUnavailable, "no provider available")
			return
		}
		resp, err := provider.ChatCompletion(r.Context(), req)
		d.Metrics.RecordRequest(provider.Name(), req.Model, statusOf(err), 0)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			auditProxy(d, r, "proxy.request", "failure")
			return
		}
		d.Metrics.RecordTokens(provider.Name(), req.Model, "prompt", resp.Usage.PromptTokens)
		d.Metrics.RecordTokens(provider.Name(), req.Model, "completion", resp.Usage.CompletionTokens)

		if redacted, _ := d.Guardian.ScanResponse(r.Context(), resp.Choices[0].Message.Content); !redacted.IsSafe {
			resp.Choices[0].Message.Content = redacted.RedactedResponse
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
		auditProxy(d, r, "proxy.request", "success")
	}
}

func handleChatStream(d *deps.Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req, ok := resolveRequest(w, r, d)
		if !ok {
			return
		}
		provider := selectProvider(d, req)
		if provider == nil {
			writeErr(w, http.StatusServiceUnavailable, "no provider available")
			return
		}
		chunks, err := provider.ChatCompletionStream(r.Context(), req)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		for chunk := range chunks {
			b, _ := json.Marshal(chunk)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			if flusher != nil {
				flusher.Flush()
			}
		}
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
		auditProxy(d, r, "proxy.request", "success")
	}
}

func handleAnthropicMessages(d *deps.Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req, ok := resolveRequest(w, r, d)
		if !ok {
			return
		}
		provider := selectProvider(d, req)
		if provider == nil {
			writeErr(w, http.StatusServiceUnavailable, "no provider available")
			return
		}
		resp, err := provider.ChatCompletion(r.Context(), req)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
		auditProxy(d, r, "proxy.request", "success")
	}
}

func resolveRequest(w http.ResponseWriter, r *http.Request, d *deps.Dependencies) (*models.ChatRequest, bool) {
	if redacted, ok := guardian.RedactedRequestFrom(r.Context()); ok {
		return redacted, true
	}
	var req models.ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return nil, false
	}
	if d.Config.Guardian.Enabled {
		res, err := d.Guardian.ScanRequest(r.Context(), &req)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "guardian error")
			return nil, false
		}
		for _, t := range res.Threats {
			if (t.Type == models.ThreatPromptInjection && d.Config.Guardian.BlockInjection) ||
				(t.Type == models.ThreatJailbreak && d.Config.Guardian.BlockJailbreak) {
				writeErr(w, http.StatusForbidden, "request blocked by security policy")
				return nil, false
			}
		}
	}
	return &req, true
}

func selectProvider(d *deps.Dependencies, req *models.ChatRequest) interfaces.LLMProvider {
	name := d.Config.Proxy.DefaultProvider
	if p, ok := d.Providers[name]; ok {
		return p
	}
	for _, p := range d.Providers {
		return p
	}
	return nil
}

func statusOf(err error) string {
	if err != nil {
		return "error"
	}
	return "success"
}

func auditProxy(d *deps.Dependencies, r *http.Request, action, outcome string) {
	identity, _ := auth.IdentityFromContext(r.Context())
	userID, teamID, keyID := "", "", ""
	if identity != nil {
		userID, teamID, keyID = identity.UserID, identity.TeamID, identity.APIKeyID
	}
	_ = d.Audit.Log(r.Context(), &models.AuditEvent{
		UserID:    userID,
		TeamID:    teamID,
		APIKeyID:  keyID,
		Action:    action,
		Resource:  r.URL.Path,
		Outcome:   outcome,
		IPAddress: r.RemoteAddr,
		UserAgent: r.UserAgent(),
	})
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSONStatus(w, http.StatusOK, map[string]string{"status": "healthy"})
}
func handleReady(w http.ResponseWriter, r *http.Request) {
	writeJSONStatus(w, http.StatusOK, map[string]string{"status": "ready"})
}
func handleLive(w http.ResponseWriter, r *http.Request) {
	writeJSONStatus(w, http.StatusOK, map[string]string{"status": "alive"})
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSONStatus(w, status, map[string]string{"error": msg})
}

func writeJSONStatus(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func gracefulShutdown(srv *http.Server) {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	zap.L().Info("shutting down proxy")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
