package feature

import (
	"context"
	"encoding/json"
	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

func collectingLogger(t *testing.T) (logr.Logger, func() []map[string]any) {
	t.Helper()
	var lines []string
	logger := funcr.NewJSON(func(obj string) { lines = append(lines, obj) }, funcr.Options{})
	return logger, func() []map[string]any {
		entries := make([]map[string]any, 0, len(lines))
		for _, line := range lines {
			entry := map[string]any{}
			require.NoError(t, json.Unmarshal([]byte(line), &entry), line)
			entries = append(entries, entry)
		}
		return entries
	}
}

func TestLog(t *testing.T) {

	logger, entries := collectingLogger(t)

	ctx := context.Background()
	ctx = ContextBuilderFromCtx(ctx).
		Feature(types.FeaturePeering).
		Provider("aws").
		BrokerPlan("trial").
		Build(ctx)

	logger = DecorateLogger(ctx, logger)

	logger.Info("first")
	logger.Info("second")

	savedLogs := entries()
	require.Len(t, savedLogs, 2)
	assert.Equal(t, types.FeaturePeering, savedLogs[0][types.KeyFeature])
	assert.Equal(t, "aws", savedLogs[0][types.KeyProvider])
	assert.Equal(t, "trial", savedLogs[0][types.KeyBrokerPlan])
}

func TestDecorateLoggerWithoutFeatureContextAddsNothing(t *testing.T) {
	logger, entries := collectingLogger(t)

	DecorateLogger(context.Background(), logger).Info("plain")

	savedLogs := entries()
	require.Len(t, savedLogs, 1)
	assert.Equal(t, map[string]any{"logger": "", "level": float64(0), "msg": "plain"}, savedLogs[0])
}
