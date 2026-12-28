package once_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/kyma-project/cloud-manager/pkg/feature"
)

func fixtureDir(t *testing.T, enabled string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "features_enabled.yaml"), []byte(enabled), 0o600))
	return dir
}

func embeddedKeys(t *testing.T) []string {
	t.Helper()
	content, err := os.ReadFile("../../features_enabled.yaml")
	require.NoError(t, err)
	var enabled map[string][]string
	require.NoError(t, yaml.Unmarshal(content, &enabled))
	require.NotEmpty(t, enabled)
	keys := make([]string, 0, len(enabled))
	for key := range enabled {
		keys = append(keys, key)
	}
	return keys
}

func TestEngineIsConfiguredExactlyOnce(t *testing.T) {
	dirA := fixtureDir(t, "nfs: [aws]\n")
	dirB := fixtureDir(t, "redis: [aws]\n")
	ctx := feature.ContextBuilderFromCtx(context.Background()).Provider("aws").Build(context.Background())

	require.True(t, feature.KeyEnabled(ctx, "peering"), "the embedded config is on before the first initialization")
	require.NoError(t, feature.InitializeFromDir(ctx, logr.Discard(), dirA))
	err := feature.InitializeFromDir(ctx, logr.Discard(), dirB)

	require.Error(t, err)
	assert.Contains(t, err.Error(), dirA)
	assert.NotContains(t, err.Error(), dirB)
	assert.True(t, feature.KeyEnabled(ctx, "nfs"))
	assert.False(t, feature.KeyEnabled(ctx, "redis"))
	for _, key := range embeddedKeys(t) {
		for _, provider := range []string{"aws", "azure", "gcp"} {
			providerCtx := feature.ContextBuilderFromCtx(context.Background()).Provider(provider).Build(context.Background())
			assert.Equal(t, key == "nfs" && provider == "aws", feature.KeyEnabled(providerCtx, key),
				"%s/%s: the embedded config is replaced, not merged", key, provider)
		}
	}
}
