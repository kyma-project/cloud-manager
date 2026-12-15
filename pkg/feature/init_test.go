package feature

import (
	"context"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"

	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

func TestShippedConfigsLoadWithoutIssues(t *testing.T) {
	tests := map[string]string{
		"embedded": "",
		"edge":     "edge",
	}
	for name, dir := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, newEngineFromDir(logr.Discard(), dir).issues())
		})
	}
}

func TestEdgeConfigThroughTheEngine(t *testing.T) {
	e := newEngineFromDir(logr.Discard(), "edge")
	ctx := context.Background()
	trial := ctxWith(func(b ContextBuilder) ContextBuilder { return b.BrokerPlan(planTrial) })

	assert.True(t, registryEnabledFor(e, ctx, types.FeatureAzureRwxPv, "azure"))
	assert.True(t, registryEnabledFor(e, ctx, types.FeatureNfsBackup, "azure"))
	assert.False(t, registryEnabledFor(e, ctx, types.FeatureAzureRwxPv, "aws"))
	assert.False(t, registryEnabledFor(e, trial, types.FeatureAzureRwxPv, "azure"))
}
