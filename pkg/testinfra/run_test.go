package testinfra

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kyma-project/cloud-manager/pkg/feature"
)

func envOf(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestCheckFeatureConfigDir(t *testing.T) {
	existing := t.TempDir()
	missing := filepath.Join(existing, "does-not-exist")
	file := filepath.Join(existing, "a-file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	t.Run("unset passes", func(t *testing.T) {
		assert.NoError(t, checkFeatureConfigDir(envOf(nil)))
	})
	t.Run("empty passes", func(t *testing.T) {
		assert.NoError(t, checkFeatureConfigDir(envOf(map[string]string{feature.EnvFeatureConfigDir: ""})))
	})
	t.Run("existing directory passes", func(t *testing.T) {
		assert.NoError(t, checkFeatureConfigDir(envOf(map[string]string{feature.EnvFeatureConfigDir: existing})))
	})
	t.Run("missing path fails naming the path", func(t *testing.T) {
		err := checkFeatureConfigDir(envOf(map[string]string{feature.EnvFeatureConfigDir: missing}))
		require.Error(t, err)
		assert.Contains(t, err.Error(), missing)
		assert.Contains(t, err.Error(), feature.EnvFeatureConfigDir)
	})
	t.Run("a file fails naming the path", func(t *testing.T) {
		err := checkFeatureConfigDir(envOf(map[string]string{feature.EnvFeatureConfigDir: file}))
		require.Error(t, err)
		assert.Contains(t, err.Error(), file)
	})
	t.Run("config dir is not checked", func(t *testing.T) {
		assert.NoError(t, checkFeatureConfigDir(envOf(map[string]string{feature.EnvConfigDir: missing})))
	})
}

func TestStartExFailsOnAMissingFeatureConfigDirBeforeStartingEnvtest(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	t.Setenv("PROJECTROOT", t.TempDir())
	t.Setenv("ENVTEST_K8S_VERSION", "0.0.0")
	t.Setenv(feature.EnvFeatureConfigDir, missing)

	infra, err := StartEx(StartOptions{CallerId: "run-test"})

	require.Error(t, err)
	assert.Nil(t, infra)
	assert.Contains(t, err.Error(), missing)
	assert.Contains(t, err.Error(), feature.EnvFeatureConfigDir)
}
