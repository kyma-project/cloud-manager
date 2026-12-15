package feature

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsTrial(t *testing.T) {
	testData := []struct {
		title    string
		plan     string
		expected bool
	}{
		{"trial plan", "trial", true},
		{"provider plan", "aws", false},
		{"empty plan", "", false},
		{"different letter case", "Trial", false},
		{"surrounding whitespace", " trial ", false},
	}

	for _, data := range testData {
		t.Run(data.title, func(t *testing.T) {
			ctx := ContextBuilderFromCtx(context.Background()).BrokerPlan(data.plan).Build(context.Background())
			assert.Equal(t, data.expected, IsTrial(ctx))
		})
	}

	t.Run("context without feature context", func(t *testing.T) {
		assert.False(t, IsTrial(context.Background()))
	})
}
