package feature

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"sync/atomic"

	"github.com/go-logr/logr"
)

//go:embed features_enabled.yaml
var embeddedEnabled []byte

const (
	embeddedConfigDirName = "the embedded config"

	envLegacyConfigFile   = "FEATURE_FLAG_CONFIG_FILE"
	eventLegacyConfigFile = "featureConfigLegacyFile"
)

type engineInitialization struct {
	dir string
}

var (
	currentEngine  atomic.Pointer[engine]
	firstEngineSet atomic.Pointer[engineInitialization]
)

func init() {
	currentEngine.Store(newEngineFromDir(logr.Discard(), ""))
}

// defaultEngineInput is the engine input of this binary's registry and embedded config.
func defaultEngineInput() engineInput {
	return engineInput{
		ToggleKeys:      registryKeys(),
		GateKeys:        behaviorGateKeys,
		EmbeddedEnabled: embeddedEnabled,
		Info:            featureInfos(),
	}
}

func newEngineFromDir(logger logr.Logger, dir string) *engine {
	in := defaultEngineInput()
	in.Logger, in.Dir = logger, dir
	return newEngine(in)
}

// InitializeFromDir replaces the embedded engine with one loaded from dir; only the first call succeeds.
// Readers before it returns see the previous engine, so call it before starting goroutines that evaluate features.
func InitializeFromDir(_ context.Context, logger logr.Logger, dir string) error {
	if !firstEngineSet.CompareAndSwap(nil, &engineInitialization{dir: dir}) {
		return fmt.Errorf("feature engine already initialized from %s", describeDir(firstEngineSet.Load().dir))
	}
	currentEngine.Store(newEngineFromDir(logger, dir))
	return nil
}

func describeDir(dir string) string {
	if dir == "" {
		return embeddedConfigDirName
	}
	return fmt.Sprintf("config dir %q", dir)
}

// Logger returns the logger of the current engine.
func Logger() logr.Logger {
	return currentEngine.Load().logger
}

// KeyEnabled evaluates a feature key on the current engine.
func KeyEnabled(ctx context.Context, key string) bool {
	return currentEngine.Load().value(ctx, key)
}

// Initialize builds the engine from the config dir resolved from the environment.
// It logs a warning when the removed FEATURE_FLAG_CONFIG_FILE is set.
func Initialize(ctx context.Context, logger logr.Logger) error {
	if err := InitializeFromDir(ctx, logger, envConfigDir(os.Getenv)); err != nil {
		return err
	}
	if os.Getenv(envLegacyConfigFile) != "" {
		logger.Info(fmt.Sprintf("%s is ignored, set %s to a feature config directory", envLegacyConfigFile, EnvFeatureConfigDir),
			LogKeyEvent, eventLegacyConfigFile,
			LogKeySeverity, string(severityWarning),
		)
	}
	return nil
}
