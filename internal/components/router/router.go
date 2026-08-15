// Package router implements cost/performance-based model routing.
package router

import (
	"context"
	"sort"

	"github.com/laiw/management-harness/internal/core/interfaces"
	"github.com/laiw/management-harness/internal/core/models"
)

// Preferences influence routing decisions.
type Preferences struct {
	PreferCheapest   bool
	PreferQuality    bool
	AllowedProviders []string
}

// ProviderScore is a scored provider candidate.
type ProviderScore struct {
	Name    string
	Cost    float64
	Score   float64
	Healthy bool
}

// RoutingDecision is the outcome of routing.
type RoutingDecision struct {
	Provider string  `json:"provider"`
	Model    string  `json:"model"`
	Score    float64 `json:"score"`
}

// ModelRouter selects the best provider for a request.
type ModelRouter struct {
	providers map[string]interfaces.LLMProvider
	costCache interfaces.Cache
}

// NewModelRouter constructs a ModelRouter.
func NewModelRouter(providers map[string]interfaces.LLMProvider, costCache interfaces.Cache) *ModelRouter {
	return &ModelRouter{providers: providers, costCache: costCache}
}

func (r *ModelRouter) isAvailable(ctx context.Context, name string) bool {
	p, ok := r.providers[name]
	if !ok {
		return false
	}
	return p.HealthCheck(ctx) == nil
}

func (r *ModelRouter) scoreProviders(ctx context.Context, req *models.ChatRequest, prefs *Preferences) []*ProviderScore {
	scores := make([]*ProviderScore, 0, len(r.providers))
	for name, p := range r.providers {
		if prefs != nil && len(prefs.AllowedProviders) > 0 && !contains(prefs.AllowedProviders, name) {
			continue
		}
		cost, _ := p.EstimateCost(ctx, req)
		healthy := r.isAvailable(ctx, name)
		score := 1.0
		if prefs != nil && prefs.PreferCheapest {
			score = 1.0 / (cost + 1e-6)
		}
		if !healthy {
			score *= 0.01
		}
		scores = append(scores, &ProviderScore{Name: name, Cost: cost, Score: score, Healthy: healthy})
	}
	sort.Slice(scores, func(i, j int) bool { return scores[i].Score > scores[j].Score })
	return scores
}

// Route selects the best provider for the request.
func (r *ModelRouter) Route(ctx context.Context, req *models.ChatRequest) (*RoutingDecision, error) {
	prefs := &Preferences{PreferCheapest: true}
	scores := r.scoreProviders(ctx, req, prefs)
	if len(scores) == 0 {
		return nil, interfaces.ErrProviderUnavailable
	}
	best := scores[0]
	return &RoutingDecision{Provider: best.Name, Model: req.Model, Score: best.Score}, nil
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
