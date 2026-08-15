package pricing

import (
	"testing"

	"github.com/laiw/management-harness/internal/core/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultPricingKnownModel(t *testing.T) {
	p := DefaultPricing{}
	// gpt-4o: $2.50 in / $10.00 out per 1K tokens.
	cost, err := p.Price("openai", "gpt-4o", models.Usage{
		PromptTokens: 1000, CompletionTokens: 500, TotalTokens: 1500,
	})
	require.NoError(t, err)
	// 1000*2.50/1000 + 500*10.00/1000 = 2.50 + 5.00 = 7.50
	assert.InDelta(t, 7.50, cost, 1e-9)
}

func TestDefaultPricingUnknownModelFallsBack(t *testing.T) {
	p := DefaultPricing{}
	cost, err := p.Price("openai", "gpt-unknown-99", models.Usage{
		PromptTokens: 1000, CompletionTokens: 0,
	})
	require.NoError(t, err)
	// Fallback: $3.00 in per 1K tokens.
	assert.InDelta(t, 3.00, cost, 1e-9)
}

func TestDefaultPricingCaseInsensitive(t *testing.T) {
	p := DefaultPricing{}
	a, _ := p.Price("OpenAI", "GPT-4o", models.Usage{PromptTokens: 1000, CompletionTokens: 0})
	b, _ := p.Price("openai", "gpt-4o", models.Usage{PromptTokens: 1000, CompletionTokens: 0})
	assert.Equal(t, a, b)
}

func TestDefaultPricingZeroUsage(t *testing.T) {
	p := DefaultPricing{}
	cost, err := p.Price("openai", "gpt-4o", models.Usage{})
	require.NoError(t, err)
	assert.Equal(t, 0.0, cost)
}