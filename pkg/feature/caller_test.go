package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kyma-project/cloud-manager/pkg/feature"
)

const (
	callerChildMarker = "CALLER_CHILD"
	wantPrefix        = "WANT "
	loggedPrefix      = "LOGGED "
	callerChildLimit  = 30 * time.Second
)

// TestCallerChild runs only inside the subprocess started by TestMissingProviderErrorNamesTheCaller.
// The subprocess initializes the process-wide engine, which other tests in this package require to be untouched.
func TestCallerChild(t *testing.T) {
	if os.Getenv(callerChildMarker) == "" {
		t.Skip("runs only as a subprocess")
	}
	logger := funcr.NewJSON(func(line string) {
		if strings.Contains(line, feature.EventMissingProvider) {
			fmt.Println(loggedPrefix + line)
		}
	}, funcr.Options{})
	require.NoError(t, feature.Initialize(context.Background(), logger))

	// The Value call must stay on the line right after runtime.Caller: the expected line is line+1.
	_, file, line, ok := runtime.Caller(0)
	feature.Nfs41Gcp.Value(context.Background())
	require.True(t, ok, "runtime.Caller")
	fmt.Printf("%s%s:%d\n", wantPrefix, filepath.Base(file), line+1)
}

func runCallerChild(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), callerChildLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestCallerChild$", "-test.v")
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains([]string{feature.EnvConfigDir, feature.EnvFeatureConfigDir}, name)
	})
	cmd.Dir = t.TempDir()
	cmd.Env = append(cmd.Env, callerChildMarker+"=1")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return string(out)
}

func TestMissingProviderErrorNamesTheCaller(t *testing.T) {
	out := runCallerChild(t)

	var want string
	var logged []map[string]any
	for line := range strings.SplitSeq(out, "\n") {
		if w, ok := strings.CutPrefix(line, wantPrefix); ok {
			want = strings.TrimSpace(w)
		}
		if l, ok := strings.CutPrefix(line, loggedPrefix); ok {
			entry := map[string]any{}
			require.NoError(t, json.Unmarshal([]byte(l), &entry))
			logged = append(logged, entry)
		}
	}
	require.NotEmpty(t, want, out)
	require.Len(t, logged, 1, out)
	assert.Equal(t, "nfs41Gcp", logged[0][feature.LogKeyKey])

	caller, ok := logged[0][feature.LogKeyCaller].(string)
	require.True(t, ok, "caller field is a string: %v", logged[0])
	sep := strings.LastIndex(caller, ":")
	require.Positive(t, sep, "caller is file:line: %q", caller)
	assert.Equal(t, want, filepath.Base(caller[:sep])+caller[sep:])
}
