// Package budget implements per-identity budget enforcement.
package budget

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/laiw/management-harness/internal/core/models"
)

const (
	redisBudgetPrefix = "harness:budget:"
	redisUsagePrefix  = "harness:usage:"
)

// RedisBudgetStore is a Redis-backed BudgetStore. Budgets are cached in Redis
// with periodic refresh; usage counters are updated with atomic Lua scripts.
type RedisBudgetStore struct {
	client *redis.Client
}

// NewRedisBudgetStore constructs a Redis-backed budget store.
func NewRedisBudgetStore(client *redis.Client) *RedisBudgetStore {
	return &RedisBudgetStore{client: client}
}

func budgetRedisKey(identity *models.Identity) string {
	return redisBudgetPrefix + budgetKey(identity)
}

func usageRedisKey(identity *models.Identity) string {
	return redisUsagePrefix + budgetKey(identity)
}

// GetBudget fetches the budget, falling back to a zero-value when unset.
func (s *RedisBudgetStore) GetBudget(ctx context.Context, identity *models.Identity) (*models.Budget, error) {
	b, err := s.client.HGetAll(ctx, budgetRedisKey(identity)).Result()
	if err != nil && err != redis.Nil {
		return nil, fmt.Errorf("redis get budget: %w", err)
	}
	if len(b) == 0 {
		return &models.Budget{ID: budgetKey(identity), UserID: identity.UserID, TeamID: identity.TeamID, OrgID: identity.OrgID, Period: "monthly"}, nil
	}
	hard := parseFloat(b["hard_limit"])
	soft := parseFloat(b["soft_limit"])
	return &models.Budget{
		ID:        b["id"],
		UserID:    identity.UserID,
		TeamID:    identity.TeamID,
		OrgID:     identity.OrgID,
		SoftLimit: soft,
		HardLimit: hard,
		Period:    b["period"],
	}, nil
}

// GetUsage fetches current usage counters.
func (s *RedisBudgetStore) GetUsage(ctx context.Context, identity *models.Identity) (*models.BudgetUsage, error) {
	vals, err := s.client.HMGet(ctx, usageRedisKey(identity), "total_spend", "token_count", "request_count").Result()
	if err != nil {
		return nil, fmt.Errorf("redis get usage: %w", err)
	}
	u := &models.BudgetUsage{UserID: identity.UserID, TeamID: identity.TeamID, OrgID: identity.OrgID, Period: "monthly"}
	if len(vals) > 0 && vals[0] != nil {
		u.TotalSpend = parseFloat(fmt.Sprint(vals[0]))
	}
	if len(vals) > 1 && vals[1] != nil {
		u.TokenCount = int64(parseFloat(fmt.Sprint(vals[1])))
	}
	if len(vals) > 2 && vals[2] != nil {
		u.RequestCount = int64(parseFloat(fmt.Sprint(vals[2])))
	}
	return u, nil
}

// IncrementUsage atomically increments the usage counters using a Lua script.
func (s *RedisBudgetStore) IncrementUsage(ctx context.Context, identity *models.Identity, cost float64, tokens int) error {
	script := `
local key = KEYS[1]
redis.call('HINCRBYFLOAT', key, 'total_spend', ARGV[1])
redis.call('HINCRBY', key, 'token_count', ARGV[2])
redis.call('HINCRBY', key, 'request_count', 1)
redis.call('EXPIRE', key, ARGV[3])
return 1
`
	ttl := int64((30 * 24 * time.Hour).Seconds())
	if err := s.client.Eval(ctx, script, []string{usageRedisKey(identity)}, cost, tokens, ttl).Err(); err != nil {
		return fmt.Errorf("redis increment usage: %w", err)
	}
	return nil
}

// SetBudget stores a budget hash in Redis.
func (s *RedisBudgetStore) SetBudget(ctx context.Context, budget *models.Budget) error {
	id := budget.ID
	if id == "" {
		id = budgetKey(&models.Identity{UserID: budget.UserID, TeamID: budget.TeamID, OrgID: budget.OrgID})
	}
	budget.ID = id
	if budget.Period == "" {
		budget.Period = "monthly"
	}
	err := s.client.HSet(ctx, budgetRedisKey(&models.Identity{UserID: budget.UserID, TeamID: budget.TeamID, OrgID: budget.OrgID}), map[string]interface{}{
		"id":         id,
		"soft_limit": budget.SoftLimit,
		"hard_limit": budget.HardLimit,
		"period":     budget.Period,
	}).Err()
	if err != nil {
		return fmt.Errorf("redis set budget: %w", err)
	}
	return nil
}

func parseFloat(s string) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}
