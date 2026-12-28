package initdir_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kyma-project/cloud-manager/pkg/feature"
)

const childMarker = "INITDIR_CHILD"

var inheritedConfigVars = []string{
	feature.EnvConfigDir,
	feature.EnvFeatureConfigDir,
	childMarker,
}

func fixtureDir(t *testing.T, enabled string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "features_enabled.yaml"), []byte(enabled), 0o600))
	return dir
}

func onOff(v bool) string {
	if v {
		return "on"
	}
	return "off"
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

// TestChild runs only inside the subprocess started by TestInitializeReadsTheResolvedDirectory.
func TestChild(t *testing.T) {
	if os.Getenv(childMarker) == "" {
		t.Skip("runs only as a subprocess")
	}
	var errs atomic.Int32
	logger := logr.New(errorCounter{LogSink: funcr.New(func(string, string) {}, funcr.Options{}).GetSink(), n: &errs})
	require.NoError(t, feature.Initialize(context.Background(), logger))
	ctx := feature.ContextBuilderFromCtx(context.Background()).Provider("aws").Build(context.Background())
	fmt.Printf("RESULT redis=%s nfs=%s waf=%s errors=%d\n", onOff(feature.KeyEnabled(ctx, "redis")), onOff(feature.KeyEnabled(ctx, "nfs")), onOff(feature.KeyEnabled(ctx, "waf")), errs.Load())
}

func runChild(t *testing.T, cwd string, env map[string]string) string {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestChild$", "-test.v")
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(inheritedConfigVars, name)
	})
	cmd.Dir = cwd
	cmd.Env = append(cmd.Env, childMarker+"=1")
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	for line := range strings.SplitSeq(string(out), "\n") {
		if result, ok := strings.CutPrefix(line, "RESULT "); ok {
			return strings.TrimSpace(result)
		}
	}
	require.Fail(t, "child printed no result", string(out))
	return ""
}

func TestInitializeReadsTheResolvedDirectory(t *testing.T) {
	redisOnly := fixtureDir(t, "redis: [aws]\n")
	nfsOnly := fixtureDir(t, "nfs: [aws]\n")
	missing := filepath.Join(t.TempDir(), "missing")

	tests := []struct {
		name string
		env  map[string]string
		// defaultDirEnabled, when set, becomes features_enabled.yaml in ./config/config of the child's working dir.
		defaultDirEnabled string
		want              string
	}{
		{"config dir only", map[string]string{feature.EnvConfigDir: redisOnly}, "", "redis=on nfs=off waf=off errors=0"},
		{"feature dir overrides config dir", map[string]string{feature.EnvConfigDir: redisOnly, feature.EnvFeatureConfigDir: nfsOnly}, "", "redis=off nfs=on waf=off errors=0"},
		{"feature dir only", map[string]string{feature.EnvFeatureConfigDir: nfsOnly}, "", "redis=off nfs=on waf=off errors=0"},
		{"empty feature dir falls back to config dir", map[string]string{feature.EnvConfigDir: redisOnly, feature.EnvFeatureConfigDir: ""}, "", "redis=on nfs=off waf=off errors=0"},
		{"neither set and no default dir uses the embedded config silently", map[string]string{}, "", "redis=on nfs=on waf=off errors=0"},
		{"neither set reads the default dir when it exists", map[string]string{}, "redis: [aws]\n", "redis=on nfs=off waf=off errors=0"},
		{"explicit missing dir logs an error and uses the embedded config", map[string]string{feature.EnvFeatureConfigDir: missing}, "", "redis=on nfs=on waf=off errors=1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cwd := t.TempDir()
			if tt.defaultDirEnabled != "" {
				defaultDir := filepath.Join(cwd, filepath.FromSlash(feature.DefaultConfigDir))
				require.NoError(t, os.MkdirAll(defaultDir, 0o700))
				require.NoError(t, os.WriteFile(filepath.Join(defaultDir, "features_enabled.yaml"), []byte(tt.defaultDirEnabled), 0o600))
			}
			assert.Equal(t, tt.want, runChild(t, cwd, tt.env))
		})
	}
}
