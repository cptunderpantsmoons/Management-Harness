package openai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/laiw/management-harness/internal/core/models"
)

func TestChatCompletionParsing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/chat/completions", r.URL.Path)
		assert.Contains(t, r.Header.Get("Authorization"), "Bearer")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","model":"gpt-4o","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`))
	}))
	defer srv.Close()

	p := NewProvider("sk-test", srv.URL)
	resp, err := p.ChatCompletion(context.Background(), &models.ChatRequest{Model: "gpt-4o", Messages: []models.Message{{Role: "user", Content: "hi"}}})
	require.NoError(t, err)
	assert.Equal(t, "hi", resp.Choices[0].Message.Content)
	assert.Equal(t, 7, resp.Usage.TotalTokens)
}

func TestEstimateCost(t *testing.T) {
	p := NewProvider("sk", "")
	cost, err := p.EstimateCost(context.Background(), &models.ChatRequest{Model: "gpt-4o", Messages: []models.Message{{Role: "user", Content: "hello world"}}})
	require.NoError(t, err)
	assert.Greater(t, cost, 0.0)
}
