package testinfra

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/looper"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/registry"
)

// enabledOnlyFor is on for the given providers of the one feature, and fails the test when asked about another.
func enabledOnlyFor(t *testing.T, featureName types.FeatureName, on ...string) feature.RegistryEnabledFunc {
	t.Helper()
	return func(_ context.Context, asked types.FeatureName, provider string) bool {
		if asked != featureName {
			t.Errorf("asked about feature %q, expected %q", asked, featureName)
			return false
		}
		return slices.Contains(on, provider)
	}
}

func bindingOf(featureName types.FeatureName, providers ...string) looper.FeatureBinding {
	return looper.FeatureBinding{Kind: looper.BindingKindController, Subject: "subject", Feature: featureName, Providers: providers}
}

func TestFeatureSkipDecision(t *testing.T) {
	testCases := []struct {
		name      string
		binding   looper.FeatureBinding
		on        []string
		isSkipped bool
	}{
		{"waf aws is skipped when off everywhere", bindingOf(types.FeatureWAF, "aws"), nil, true},
		{"waf aws runs when on for aws", bindingOf(types.FeatureWAF, "aws"), []string{"aws"}, false},
		{"nfs aws gcp runs when on only for gcp", bindingOf(types.FeatureNfs, "aws", "gcp"), []string{"gcp"}, false},
		{"redis all providers runs when on only for azure", bindingOf(types.FeatureRedis), []string{"azure"}, false},
		{"redis all providers is skipped when off everywhere", bindingOf(types.FeatureRedis), nil, true},
		{"module all providers runs when off everywhere", bindingOf(types.FeatureModule), nil, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reason, isSkipped, err := featureSkipReason(context.Background(), tc.binding, enabledOnlyFor(t, tc.binding.Feature, tc.on...))

			require.NoError(t, err)
			assert.Equal(t, tc.isSkipped, isSkipped)
			assert.Equal(t, tc.isSkipped, reason != "", "reason is set only when skipped")
		})
	}
}

func TestFeatureSkipMessage(t *testing.T) {
	testCases := []struct {
		name    string
		binding looper.FeatureBinding
		named   string
	}{
		{"specific provider", bindingOf(types.FeatureWAF, "aws"), "aws"},
		{"all providers", bindingOf(types.FeatureRedis), strings.Join(cloudcontrolv1beta1.AllProviders(), ", ")},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reason, isSkipped, err := featureSkipReason(context.Background(), tc.binding, enabledOnlyFor(t, tc.binding.Feature))

			require.NoError(t, err)
			require.True(t, isSkipped)
			assert.Contains(t, reason, "feature "+tc.binding.Feature)
			assert.Contains(t, reason, "providers "+tc.named+";")
			assert.Contains(t, reason, featureSkipHint)
		})
	}
}

func TestFeatureSkipUnknownFeatureIsAnError(t *testing.T) {
	testCases := []struct {
		name    string
		feature types.FeatureName
	}{
		{"feature resolves to unknown", types.FeatureUnknown},
		{"feature is not known to the registry", "bogus"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			binding := bindingOf(tc.feature)
			binding.Subject = "*testinfra.someObject"

			reason, isSkipped, err := featureSkipReason(context.Background(), binding, enabledOnlyFor(t, tc.feature, "aws"))

			require.Error(t, err)
			assert.False(t, isSkipped)
			assert.Empty(t, reason)
			assert.Contains(t, err.Error(), "*testinfra.someObject")
			assert.Contains(t, err.Error(), feature.GuardDocPath)
		})
	}
}

func TestFeatureSkipBindingWithErrIsAnError(t *testing.T) {
	binding := bindingOf(types.FeatureAzureRwxPv)
	binding.Err = looper.ErrDeclaredWithoutProviders

	_, isSkipped, err := featureSkipReason(context.Background(), binding, enabledOnlyFor(t, types.FeatureAzureRwxPv, "azure"))

	require.Error(t, err)
	assert.False(t, isSkipped)
	assert.Contains(t, err.Error(), "guard:")
	assert.Contains(t, err.Error(), looper.ErrDeclaredWithoutProviders.Error())
	assert.Contains(t, err.Error(), feature.GuardDocPath)
}

type fakeFeatureObject struct {
	corev1.ConfigMap
	feature   types.FeatureName
	providers []string
}

func (f *fakeFeatureObject) SpecificToFeature() types.FeatureName { return f.feature }
func (f *fakeFeatureObject) SpecificToProviders() []string        { return f.providers }

func TestFeatureSkipReasonForObjectResolvesTheBinding(t *testing.T) {
	scheme := runtime.NewScheme()

	t.Run("object feature and providers decide", func(t *testing.T) {
		obj := &fakeFeatureObject{feature: types.FeatureWAF, providers: []string{"aws"}}

		_, onSkipped, err := featureSkipReasonForObject(context.Background(), obj, scheme, enabledOnlyFor(t, types.FeatureWAF, "aws"))
		require.NoError(t, err)
		_, offSkipped, err := featureSkipReasonForObject(context.Background(), obj, scheme, enabledOnlyFor(t, types.FeatureWAF, "gcp"))
		require.NoError(t, err)

		assert.False(t, onSkipped)
		assert.True(t, offSkipped)
	})

	t.Run("object of unknown feature is an error naming its Go type", func(t *testing.T) {
		_, isSkipped, err := featureSkipReasonForObject(context.Background(), &fakeFeatureObject{feature: types.FeatureUnknown}, scheme, enabledOnlyFor(t, types.FeatureUnknown, "aws"))

		require.Error(t, err)
		assert.False(t, isSkipped)
		assert.Contains(t, err.Error(), "*testinfra.fakeFeatureObject")
		assert.Contains(t, err.Error(), feature.GuardDocPath)
	})

	t.Run("nil object is an error", func(t *testing.T) {
		_, isSkipped, err := featureSkipReasonForObject(context.Background(), nil, scheme, enabledOnlyFor(t, types.FeatureUnknown))

		require.Error(t, err)
		assert.False(t, isSkipped)
	})
}

func TestFeatureSkipByRegisteredFeatureName(t *testing.T) {
	newReg := func(declarations ...[]string) registry.SkrRegistry {
		reg := guardTestRegistry()
		for _, providers := range declarations {
			b := guardTestBuilder(reg, &corev1.PersistentVolume{}).WithFeature(types.FeatureAzureRwxPv, providers...)
			require.NoError(t, b.Complete())
		}
		return reg
	}
	azure := []string{"azure"}

	type decision int
	const (
		runs decision = iota
		skipped
		fails
	)

	edgeDir, err := filepath.Abs(filepath.Join("..", "feature", "edge"))
	require.NoError(t, err)
	stub := func(t *testing.T) feature.RegistryEnabledFunc {
		return enabledOnlyFor(t, types.FeatureAzureRwxPv, azure...)
	}
	engineOf := func(dir string) func(*testing.T) feature.RegistryEnabledFunc {
		return func(*testing.T) feature.RegistryEnabledFunc {
			return feature.NewRegistryEnabledFunc(logr.Discard(), dir)
		}
	}

	testCases := []struct {
		name    string
		reg     registry.SkrRegistry
		enabled func(*testing.T) feature.RegistryEnabledFunc
		decide  decision
	}{
		{"a PV builder declared azureRwxPv, edge config", newReg(azure), engineOf(edgeDir), runs},
		{"a PV builder declared azureRwxPv, embedded config", newReg(azure), engineOf(""), skipped},
		{"no builder declaring azureRwxPv", newReg(), stub, fails},
		{"two builders declaring azureRwxPv", newReg(azure, azure), stub, fails},
		{"a PV builder declared azureRwxPv with no providers", newReg(nil), stub, fails},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reason, isSkipped, err := featureSkipReasonForName(context.Background(), tc.reg, commonscheme.SkrScheme, types.FeatureAzureRwxPv, tc.enabled(t))

			switch tc.decide {
			case runs:
				require.NoError(t, err)
				assert.False(t, isSkipped)
			case skipped:
				require.NoError(t, err)
				require.True(t, isSkipped)
				assert.Contains(t, reason, types.FeatureAzureRwxPv)
				assert.Contains(t, reason, "azure")
				assert.Contains(t, reason, featureSkipHint)
			case fails:
				require.Error(t, err)
				assert.False(t, isSkipped)
				assert.Contains(t, err.Error(), "guard:")
				assert.Contains(t, err.Error(), types.FeatureAzureRwxPv)
				assert.Contains(t, err.Error(), feature.GuardDocPath)
			default:
				t.Fatalf("unexpected decision %d", tc.decide)
			}
		})
	}
}

func TestFeatureSkipByNameUnderTheDefaultEngine(t *testing.T) {
	reg := guardTestRegistry()
	require.NoError(t, guardTestBuilder(reg, &corev1.PersistentVolume{}).WithFeature(types.FeatureAzureRwxPv, "azure").Complete())

	reason, isSkipped, err := featureSkipReasonForName(context.Background(), reg, commonscheme.SkrScheme, types.FeatureAzureRwxPv, feature.RegistryEnabledFor)

	require.NoError(t, err)
	assert.True(t, isSkipped, "embedded GA has azureRwxPv off")
	assert.Contains(t, reason, types.FeatureAzureRwxPv)
}

func TestFeatureSkipForARealCrdUnderTheDefaultEngine(t *testing.T) {
	_, nfsSkipped, err := featureSkipReasonForObject(context.Background(), &cloudresourcesv1beta1.AwsNfsVolume{}, commonscheme.SkrScheme, feature.RegistryEnabledFor)
	require.NoError(t, err)
	_, wafSkipped, err := featureSkipReasonForObject(context.Background(), &cloudresourcesv1beta1.WafPolicy{}, commonscheme.SkrScheme, feature.RegistryEnabledFor)
	require.NoError(t, err)

	assert.False(t, nfsSkipped, "nfs is GA on aws")
	assert.True(t, wafSkipped, "waf is not GA")
}

func TestSkipFailure(t *testing.T) {
	guardErr := errors.New("guard: broken")
	testCases := []struct {
		name          string
		isSkipped     bool
		err           error
		skipForbidden bool
		want          string
	}{
		{"runs", false, nil, false, ""},
		{"runs with skip forbidden", false, nil, true, ""},
		{"skips", true, nil, false, ""},
		{"skip forbidden fails", true, nil, true, EnvFeatureSkipForbidden + " is set, so the feature config must enable this: feature waf is off"},
		{"error fails", false, guardErr, false, "guard: broken"},
		{"error fails with skip forbidden", false, guardErr, true, "guard: broken"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reason := ""
			if tc.isSkipped {
				reason = "feature waf is off"
			}
			assert.Equal(t, tc.want, skipFailure(reason, tc.isSkipped, tc.err, tc.skipForbidden))
		})
	}
}
