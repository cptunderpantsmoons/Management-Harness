package optimizer

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOptimizePreservesSemantics(t *testing.T) {
	o := NewPromptOptimizer(nil, nil, nil)
	res, err := o.Optimize(context.Background(), "Please could you summarize the quarterly financial report for the board meeting", nil)
	assert.NoError(t, err)
	assert.True(t, res.SemanticsPreserved)
	assert.Less(t, res.OptimizedLength, res.OriginalLength)
}

func TestShadowModeDoesNotApply(t *testing.T) {
	o := NewPromptOptimizer(nil, nil, nil).WithShadowMode(true)
	res, err := o.Optimize(context.Background(), "Please write a function that sorts an array", nil)
	assert.NoError(t, err)
	assert.False(t, res.Applied)
	assert.Equal(t, res.OriginalLength, res.OptimizedLength)
}
