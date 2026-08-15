// Package deps bundles the constructed components for the Harness services.
package deps

import (
	"github.com/laiw/management-harness/internal/components/auth"
	"github.com/laiw/management-harness/internal/components/budget"
	"github.com/laiw/management-harness/internal/components/cache"
	"github.com/laiw/management-harness/internal/components/guardian"
	"github.com/laiw/management-harness/internal/components/optimizer"
	"github.com/laiw/management-harness/internal/components/policy"
	"github.com/laiw/management-harness/internal/components/router"
	"github.com/laiw/management-harness/internal/core/config"
	"github.com/laiw/management-harness/internal/core/interfaces"
	"github.com/laiw/management-harness/internal/observability/audit"
	"github.com/laiw/management-harness/internal/observability/metrics"
)

// Dependencies holds all wired components for a running service.
type Dependencies struct {
	Config       *config.Config
	Metrics      *metrics.MetricsCollector
	Audit        *audit.AuditLogger
	Auth         *auth.AuthGateway
	Budget       *budget.BudgetEnforcer
	Guardian     *guardian.Guardian
	Router       *router.ModelRouter
	Cache        *cache.ResponseCache
	PolicyEngine *policy.PolicyEngine
	Optimizer    *optimizer.PromptOptimizer
	KeyStore     interfaces.KeyStore
	BudgetStore  interfaces.BudgetStore
	Providers    map[string]interfaces.LLMProvider
	Pricing      interfaces.Pricing
}
