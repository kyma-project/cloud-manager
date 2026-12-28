package oldenv_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/feature"
)

const (
	oldConfigVar    = "FEATURE_FLAG_CONFIG_FILE"
	legacyFileEvent = "featureConfigLegacyFile"
	childMarker     = "OLDENV_CHILD"
	wantWarningsVar = "OLDENV_WANT_WARNINGS"
	childLimit      = 30 * time.Second
)

// oldFormatConfig is a legacy-format file whose rules enable every flag it names, including the ones off in the embedded config.
const oldFormatConfig = `waf:
  variations:
    enabled: true
    disabled: false
  defaultRule:
    variation: enabled

redis:
  variations:
    enabled: true
    disabled: false
  defaultRule:
    variation: enabled

nfs:
  variations:
    enabled: true
    disabled: false
  defaultRule:
    variation: enabled
`

func loadEmbeddedEnabled(t *testing.T) map[string][]string {
	t.Helper()
	content, err := os.ReadFile("../../features_enabled.yaml")
	require.NoError(t, err)
	var enabled map[string][]string
	require.NoError(t, yaml.Unmarshal(content, &enabled))
	require.NotEmpty(t, enabled)
	return enabled
}

// errorCounter counts Error calls made on the logger.
type errorCounter struct {
	logr.LogSink
	n *atomic.Int32
}

func (c errorCounter) Error(err error, msg string, kv ...any) {
	c.n.Add(1)
	c.LogSink.Error(err, msg, kv...)
}

// TestChild runs only inside the subprocess started by TestOldConfigFileVariableIsIgnored.
// Initialize replaces the process-wide engine once, so every row needs its own process.
func TestChild(t *testing.T) {
	if os.Getenv(childMarker) == "" {
		t.Skip("runs only as a subprocess")
	}
	wantWarnings, err := strconv.Atoi(os.Getenv(wantWarningsVar))
	require.NoError(t, err)

	var mu sync.Mutex
	var lines []string
	var errorCalls atomic.Int32
	sink := funcr.NewJSON(func(line string) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, line)
	}, funcr.Options{}).GetSink()
	logger := logr.New(errorCounter{LogSink: sink, n: &errorCalls})

	require.NoError(t, feature.Initialize(context.Background(), logger))
	assert.Zero(t, errorCalls.Load(), "no error-level entry is logged")

	for key, enabledProviders := range loadEmbeddedEnabled(t) {
		for _, provider := range cloudcontrolv1beta1.AllProviders() {
			ctx := feature.ContextBuilderFromCtx(context.Background()).Provider(provider).Build(context.Background())
			assert.Equal(t, slices.Contains(enabledProviders, provider), feature.KeyEnabled(ctx, key), "%s/%s follows the embedded config", key, provider)
		}
	}
	awsCtx := feature.ContextBuilderFromCtx(context.Background()).Provider("aws").Build(context.Background())
	assert.False(t, feature.KeyEnabled(awsCtx, "waf"), "waf stays off although an old file would enable it")

	mu.Lock()
	raw := slices.Clone(lines)
	mu.Unlock()
	var warnings []map[string]any
	for _, line := range raw {
		entry := map[string]any{}
		require.NoError(t, json.Unmarshal([]byte(line), &entry), line)
		if entry[feature.LogKeySeverity] == "warning" {
			warnings = append(warnings, entry)
		}
	}
	require.Len(t, warnings, wantWarnings)
	for _, warning := range warnings {
		assert.Equal(t, legacyFileEvent, warning[feature.LogKeyEvent])
		assert.Contains(t, warning["msg"], oldConfigVar)
		assert.Contains(t, warning["msg"], feature.EnvFeatureConfigDir)
	}
}

func runChild(t *testing.T, env map[string]string, wantWarnings int) {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), childLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestChild$", "-test.v")
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains([]string{feature.EnvConfigDir, feature.EnvFeatureConfigDir, oldConfigVar, childMarker, wantWarningsVar}, name)
	})
	cmd.Env = append(cmd.Env, childMarker+"=1", wantWarningsVar+"="+strconv.Itoa(wantWarnings))
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	require.Contains(t, string(out), "--- PASS: TestChild", "the child test ran")
}

func TestOldConfigFileVariableIsIgnored(t *testing.T) {
	oldFile := filepath.Join(t.TempDir(), "ff.yaml")
	require.NoError(t, os.WriteFile(oldFile, []byte(oldFormatConfig), 0o600))

	tests := []struct {
		name         string
		env          map[string]string
		wantWarnings int
	}{
		{"set to an old format file", map[string]string{oldConfigVar: oldFile}, 1},
		{"unset", map[string]string{}, 0},
		{"empty", map[string]string{oldConfigVar: ""}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runChild(t, tt.env, tt.wantWarnings)
		})
	}
}
