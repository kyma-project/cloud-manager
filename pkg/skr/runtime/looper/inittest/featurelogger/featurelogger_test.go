package featurelogger_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/looper"
)

// The engine can be initialized once per process, so this test has a package of its own.
func TestProductionGateReportsDefectsToTheFeatureLogger(t *testing.T) {
	const subject = "*v1.PersistentVolume"
	var mu sync.Mutex
	var lines []string
	logger := funcr.New(func(_, args string) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, args)
	}, funcr.Options{})
	require.NoError(t, feature.InitializeFromDir(t.Context(), logger, ""))
	gate := looper.NewFeatureGate(feature.Logger)
	binding := looper.FeatureBinding{Kind: looper.BindingKindController, Subject: subject, Feature: types.FeatureUnknown}

	outcome, _ := gate.Decide(context.Background(), binding, "aws")

	assert.Equal(t, looper.FeatureGateDisabled, outcome)
	mu.Lock()
	defer mu.Unlock()
	var defects []string
	for _, line := range lines {
		if strings.Contains(line, `"event"="`+looper.FeatureGateDefectEvent+`"`) {
			defects = append(defects, line)
		}
	}
	require.Len(t, defects, 1)
	assert.Contains(t, defects[0], `"error"=null`, "logged at error level")
	assert.Contains(t, defects[0], `"reason"="unknownFeature"`)
	assert.Contains(t, defects[0], `"subject"="`+subject+`"`)
}
