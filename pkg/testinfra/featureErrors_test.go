package testinfra

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"

	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/looper"
)

type recordedLines struct {
	mu    sync.Mutex
	lines []string
}

// add records the logger name and the arguments of a line.
func (r *recordedLines) add(name, args string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, name+" "+args)
}

func (r *recordedLines) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.lines)
}

// sinkLogger is a logger with the feature error sink in front of a recording base logger, which logs at debug level too, with the caller.
func sinkLogger() (*featureErrors, logr.Logger, *recordedLines) {
	base := &recordedLines{}
	collector, logger := newFeatureErrors(funcr.New(base.add, funcr.Options{Verbosity: 1, LogCaller: funcr.All}))
	return collector, logger, base
}

func newGateLoggingTo(logger logr.Logger) looper.FeatureGate {
	return looper.NewFeatureGate(func() logr.Logger { return logger })
}

func TestFeatureErrorsFailTheSuiteOnGateDefects(t *testing.T) {
	const pvSubject = "*v1.PersistentVolume"
	azure := []string{"azure"}

	testData := []struct {
		title   string
		binding looper.FeatureBinding
		names   []string
	}{
		{
			"unknownFeature names the object type",
			looper.BindingForObject(looper.BindingKindController, &corev1.PersistentVolume{}, commonscheme.SkrScheme),
			[]string{"unknownFeature", pvSubject},
		},
		{
			"unknownKey names the subject and the feature",
			looper.FeatureBinding{Kind: looper.BindingKindController, Subject: pvSubject, Feature: "azureRwxPv2", Providers: azure},
			[]string{"unknownKey", pvSubject, "azureRwxPv2"},
		},
		{
			"declaredWithoutProviders names the subject and the feature",
			looper.FeatureBinding{Kind: looper.BindingKindController, Subject: pvSubject, Feature: types.FeatureAzureRwxPv, Err: looper.ErrDeclaredWithoutProviders},
			[]string{"declaredWithoutProviders", pvSubject, string(types.FeatureAzureRwxPv)},
		},
	}
	for _, data := range testData {
		t.Run(data.title, func(t *testing.T) {
			collector, logger, _ := sinkLogger()

			newGateLoggingTo(logger).Decide(context.Background(), data.binding, "azure")

			err := collector.Err()
			require.Error(t, err)
			for _, name := range data.names {
				assert.Contains(t, err.Error(), name)
			}
			assert.Contains(t, err.Error(), feature.GuardDocPath)
		})
	}
}

func TestFeatureErrorsFailTheSuiteOnAFeatureEvaluatedWithoutAProvider(t *testing.T) {
	collector, logger, _ := sinkLogger()
	enabled := feature.NewRegistryEnabledFunc(logger, "")

	assert.False(t, enabled(context.Background(), types.FeatureNfs, ""))

	err := collector.Err()
	require.Error(t, err)
	assert.Contains(t, err.Error(), string(types.FeatureNfs))
	assert.Contains(t, err.Error(), "featureErrors_test.go", "names the caller")
}

func TestFeatureErrorsFailTheSuiteOnAPredicateGateDefect(t *testing.T) {
	collector, logger, _ := sinkLogger()

	logger.Error(nil, "defect", "event", feature.EventGateDefect, "key", "unknown", "caller", "somewhere:1")

	err := collector.Err()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown")
	assert.Contains(t, err.Error(), "somewhere:1", "names the caller")
}

func TestFeatureErrorsDoNotFailTheSuiteOnOtherLogs(t *testing.T) {
	testData := []struct {
		title string
		log   func(logr.Logger)
	}{
		{"a debug-level gate decision", func(l logr.Logger) {
			outcome, _ := newGateLoggingTo(l).Decide(context.Background(),
				looper.FeatureBinding{Kind: looper.BindingKindController, Subject: "x", Feature: types.FeatureNfs, Providers: []string{"aws"}}, "aws")
			assert.Equal(t, looper.FeatureGateEnabled, outcome)
		}},
		{"an unrelated controller error", func(l logr.Logger) {
			l.Error(errors.New("boom"), "reconcile failed", "event", "reconcileFailed")
		}},
		{"an error without an event", func(l logr.Logger) { l.Error(errors.New("boom"), "reconcile failed") }},
		{"a gate defect without a reason", func(l logr.Logger) {
			l.Error(nil, "defect", "event", looper.FeatureGateDefectEvent, "subject", "x")
		}},
		{"a defect event logged at info level", func(l logr.Logger) {
			l.Info("not an error", "event", looper.FeatureGateDefectEvent)
			l.Info("not an error", "event", feature.EventMissingProvider)
			l.Info("not an error", "event", feature.EventGateDefect)
		}},
	}
	for _, data := range testData {
		t.Run(data.title, func(t *testing.T) {
			collector, logger, base := sinkLogger()

			data.log(logger)

			assert.NoError(t, collector.Err())
			assert.Positive(t, base.count(), "the line still reaches the base logger")
		})
	}
}

func TestFeatureErrorsForwardEverythingToTheBaseLogger(t *testing.T) {
	collector, logger, base := sinkLogger()

	logger.Info("hello info", "infoKey", "infoValue")
	logger.Error(errors.New("boom"), "reconcile failed", "errKey", "errValue")
	logger.Error(nil, "defect", "event", looper.FeatureGateDefectEvent, "reason", "unknownFeature")

	require.Equal(t, 3, base.count())
	assert.Contains(t, base.lines[0], `"msg"="hello info"`)
	assert.Contains(t, base.lines[0], `"infoKey"="infoValue"`)
	assert.Contains(t, base.lines[1], `"msg"="reconcile failed"`)
	assert.Contains(t, base.lines[1], `"error"="boom"`)
	assert.Contains(t, base.lines[1], `"errKey"="errValue"`)
	assert.Contains(t, base.lines[2], `"event"="featureGateDefect"`)
	assert.Error(t, collector.Err())
}

func TestFeatureErrorsDerivedLoggersReachTheBaseLogger(t *testing.T) {
	collector, logger, base := sinkLogger()

	logger.WithName("child").WithValues("derivedKey", "derivedValue").Info("hello")
	logger.WithName("child").WithValues("derivedKey", "derivedValue").Error(errors.New("boom"), "failed")

	require.Equal(t, 2, base.count())
	for _, line := range base.lines {
		assert.True(t, strings.HasPrefix(line, "child "), line)
		assert.Contains(t, line, `"derivedKey"="derivedValue"`)
	}
	assert.NoError(t, collector.Err())
}

func TestFeatureErrorsKeepTheCallerOfTheLogCall(t *testing.T) {
	_, logger, base := sinkLogger()
	derived := logger.WithName("child").WithValues("k", "v")

	logger.Info("direct info")
	logger.Error(nil, "direct error")
	derived.Info("derived info")
	derived.Error(nil, "derived error")

	require.Equal(t, 4, base.count())
	for _, line := range base.lines {
		assert.Contains(t, line, "featureErrors_test.go", line)
	}
}

func TestFeatureErrorsSeeEventsThroughDerivedLoggers(t *testing.T) {
	collector, logger, _ := sinkLogger()

	logger.WithName("child").WithValues("event", looper.FeatureGateDefectEvent, "reason", "unknownFeature").Error(nil, "defect", "subject", "from-error-call")

	err := collector.Err()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "from-error-call")
	assert.Contains(t, err.Error(), "unknownFeature")
}

func TestInstallFeatureErrorsRecordsWhatInitializeLogs(t *testing.T) {
	var base recordedLines
	baseLogger := funcr.New(base.add, funcr.Options{})

	collector, err := installFeatureErrors(baseLogger, func(logger logr.Logger) error {
		logger.Error(nil, looper.FeatureGateDefectEvent, "event", looper.FeatureGateDefectEvent, "reason", "unknownFeature", "subject", "s")
		return nil
	})

	require.NoError(t, err)
	require.Error(t, collector.Err())
	assert.Equal(t, 1, base.count())
}

func TestInstallFeatureErrorsReturnsTheInitializeError(t *testing.T) {
	collector, err := installFeatureErrors(logr.Discard(), func(logr.Logger) error { return errors.New("init failed") })

	assert.EqualError(t, err, "init failed")
	assert.NoError(t, collector.Err())
}

func TestFeatureErrorsCollectConcurrently(t *testing.T) {
	collector, logger, _ := sinkLogger()
	const reporters = 50

	var wg sync.WaitGroup
	for i := range reporters {
		wg.Go(func() {
			logger.Error(nil, "defect", "event", feature.EventMissingProvider, "key", fmt.Sprintf("key%d", i), "caller", "somewhere:1")
		})
	}
	wg.Wait()

	err := collector.Err()
	require.Error(t, err)
	for i := range reporters {
		assert.Contains(t, err.Error(), fmt.Sprintf("key%d", i))
	}
	assert.Equal(t, reporters, strings.Count(err.Error(), "\n  - "))
}

func TestFeatureErrorsAreNilWhenNothingWasReported(t *testing.T) {
	collector, _, _ := sinkLogger()

	assert.NoError(t, collector.Err())
}

func TestFeatureErrorsOfANilCollectorAreNil(t *testing.T) {
	var collector *featureErrors

	assert.NoError(t, collector.Err())
}

func TestFeatureErrorsOverADiscardingBaseLogger(t *testing.T) {
	collector, logger := newFeatureErrors(logr.Discard())

	logger.Info("nothing to see")
	logger.Error(nil, looper.FeatureGateDefectEvent, "event", looper.FeatureGateDefectEvent, "reason", "unknownFeature")

	assert.Error(t, collector.Err())
}

// noStopControllersEnv lets infra.Stop run without a live environment.
type noStopControllersEnv struct{ InfraEnv }

func (noStopControllersEnv) stopControllers() {}

func TestInfraStopSurfacesTheCollectedFeatureErrors(t *testing.T) {
	collector, logger, _ := sinkLogger()
	feature.NewRegistryEnabledFunc(logger, "")(context.Background(), types.FeatureNfs, "")

	err := (&infra{InfraEnv: noStopControllersEnv{}, featureErrors: collector}).Stop()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "feature errors were logged during the suite")
	assert.Contains(t, err.Error(), string(types.FeatureNfs))
}

func TestInfraStopSucceedsWithoutFeatureErrors(t *testing.T) {
	collector, _, _ := sinkLogger()

	assert.NoError(t, (&infra{InfraEnv: noStopControllersEnv{}, featureErrors: collector}).Stop())
}
