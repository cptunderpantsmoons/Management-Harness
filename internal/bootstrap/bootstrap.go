// Package bootstrap wires the Management Harness components together.
package bootstrap

import (
	"context"
	"os"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/laiw/management-harness/internal/adapters/anthropic"
	"github.com/laiw/management-harness/internal/adapters/openai"
	"github.com/laiw/management-harness/internal/components/circuitbreaker"
	"github.com/laiw/management-harness/internal/components/auth"
	"github.com/laiw/management-harness/internal/components/budget"
	"github.com/laiw/management-harness/internal/components/cache"
	"github.com/laiw/management-harness/internal/components/guardian"
	"github.com/laiw/management-harness/internal/components/optimizer"
	"github.com/laiw/management-harness/internal/components/policy"
	"github.com/laiw/management-harness/internal/components/router"
	"github.com/laiw/management-harness/internal/core/config"
	"github.com/laiw/management-harness/internal/core/deps"
	"github.com/laiw/management-harness/internal/core/interfaces"
	"github.com/laiw/management-harness/internal/observability/audit"
	"github.com/laiw/management-harness/internal/observability/metrics"
	"github.com/laiw/management-harness/internal/core/pricing"
	"github.com/redis/go-redis/v9"
)

// Build constructs the full dependency graph for the Harness.
func Build(configFile string) (*deps.Dependencies, error) {
	cfg := config.Load(configFile)
	initLogger(cfg.Logging)

	zap.L().Info("bootstrapping Management Harness")

	metricsCollector := metrics.NewMetricsCollector()

	// Audit logging.
	sinks := []audit.AuditSink{audit.NewMemorySink()}
	if f := os.Getenv("MH_AUDIT_FILE"); f != "" {
		if s, err := audit.NewFileSink(f); err == nil {
			sinks = append(sinks, s)
		}
	} else {
		zap.L().Warn("no MH_AUDIT_FILE configured: audit events are kept only in memory and are lost on restart")
	}
	if os.Getenv("MH_AUDIT_CHAIN_FILE") == "" {
		zap.L().Warn("no MH_AUDIT_CHAIN_FILE configured: the audit hash chain is not persisted across restarts")
	}
	auditLogger := audit.NewAuditLogger(sinks)
	auditLogger.Start(context.Background())

	// Key store.
	keyStore := auth.NewMemoryKeyStore()

	// Cache + budget store.
	var budgetStore interfaces.BudgetStore
	if cfg.Redis.Enabled {
		rdb := redis.NewClient(&redis.Options{Addr: cfg.Redis.Addr, Password: cfg.Redis.Password, DB: cfg.Redis.DB})
		budgetStore = budget.NewRedisBudgetStore(rdb)
	} else {
		zap.L().Warn("redis disabled: budgets and usage counters use in-memory storage and will not survive restarts")
		budgetStore = budget.NewMemoryBudgetStore()
	}
	memCache := cache.NewMemoryCache()

	// Provider breaker defaults come from the global breaker config, with each
	// provider allowed to override via providers.<name>.breaker.
	globalBreaker := cfg.Breaker

	providers := map[string]interfaces.LLMProvider{}
	for name, pc := range cfg.Providers {
		if !pc.Enabled {
			continue
		}
		var base interfaces.LLMProvider
		switch pc.Type {
		case "anthropic":
			base = anthropic.NewProvider(pc.APIKey, pc.BaseURL)
		default:
			base = openai.NewProvider(pc.APIKey, pc.BaseURL)
		}
		// Per-provider values take precedence over the global defaults.
		bf := globalBreaker.MaxFailures
		if pc.Breaker.MaxFailures > 0 {
			bf = pc.Breaker.MaxFailures
		}
		cd := globalBreaker.Cooldown
		if pc.Breaker.Cooldown > 0 {
			cd = pc.Breaker.Cooldown
		}
		// Wrap with a circuit breaker so a flapping upstream is shed fast.
		providers[name] = circuitbreaker.Wrap(name, base, circuitbreaker.Config{
			MaxFailures: bf,
			Cooldown:    cd,
		}, func(p string, s circuitbreaker.State) {
			metricsCollector.SetBreakerState(p, int(s))
		})
	}
	if len(providers) == 0 {
		// Always allow a no-op default so the proxy can start.
		zap.L().Warn("no providers configured; proxy will return 503 for completions")
	}

	authGateway := auth.NewAuthGateway(keyStore, memCache, nil)

	budgetEnforcer := budget.NewBudgetEnforcer(budgetStore, memCache, nil)
	guardianSvc := guardian.NewGuardian(nil, nil, nil).WithOptions(guardian.Options{
		BlockInjection: cfg.Guardian.BlockInjection,
		BlockJailbreak: cfg.Guardian.BlockJailbreak,
		RedactPII:      cfg.Guardian.RedactPII,
	})

	responseCache := cache.NewResponseCache(memCache, 0.98)
	modelRouter := router.NewModelRouter(providers, memCache)

	var policyEngine *policy.PolicyEngine
	if pf := getPolicyFile(); pf != "" {
		policyEngine = policy.NewPolicyEngine(policy.NewFileLoader(pf))
	} else {
		policyEngine = policy.NewPolicyEngine(nil)
	}

	promptOptimizer := optimizer.NewPromptOptimizer(nil, nil, nil).WithShadowMode(true)

	return &deps.Dependencies{
		Config:       cfg,
		Metrics:      metricsCollector,
		Audit:        auditLogger,
		Auth:         authGateway,
		Budget:       budgetEnforcer,
		Guardian:     guardianSvc,
		Router:       modelRouter,
		Cache:        responseCache,
		PolicyEngine: policyEngine,
		Optimizer:    promptOptimizer,
		KeyStore:     keyStore,
		BudgetStore:  budgetStore,
		Providers:    providers,
		Pricing:      pricing.Default(),
	}, nil
}

func getPolicyFile() string {
	candidates := []string{"./configs/policies/default.yaml", "/etc/management-harness/policies/default.yaml"}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func initLogger(lc config.LoggingConfig) {
	level := zapcore.InfoLevel
	if err := level.UnmarshalText([]byte(lc.Level)); err != nil {
		level = zapcore.InfoLevel
	}
	encCfg := zap.NewProductionEncoderConfig()
	encCfg.EncodeTime = zapcore.ISO8601TimeEncoder
	var encoder zapcore.Encoder
	if lc.Format == "console" {
		encoder = zapcore.NewConsoleEncoder(encCfg)
	} else {
		encoder = zapcore.NewJSONEncoder(encCfg)
	}
	core := zapcore.NewCore(encoder, zapcore.Lock(os.Stdout), level)
	logger := zap.New(core, zap.AddCaller())
	zap.ReplaceGlobals(logger)
}

// Shutdown releases resources held by the dependency graph.
func Shutdown(d *deps.Dependencies) {
	if d == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if d.Audit != nil {
		_ = d.Audit.Flush(ctx)
		_ = d.Audit.Close()
	}
}
