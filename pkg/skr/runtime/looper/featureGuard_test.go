package looper_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/looper"
	skrreconcile "github.com/kyma-project/cloud-manager/pkg/skr/runtime/reconcile"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/registry"
	"github.com/kyma-project/cloud-manager/pkg/testinfra"
)

type guardParityFactory struct{}

func (guardParityFactory) New(skrreconcile.ReconcilerArguments) reconcile.Reconciler { return nil }

func noIndexValues(client.Object) []string { return nil }

type defectReport struct {
	kind    looper.BindingKind
	subject string
	feature types.FeatureName
	reason  string
}

func TestRegistryGuardAndGateRejectTheSameRegistrations(t *testing.T) {
	scheme := commonscheme.SkrScheme
	builder := func(reg registry.SkrRegistry, obj client.Object) registry.Builder {
		return reg.Register().WithFactory(guardParityFactory{}).For(obj)
	}

	cases := []struct {
		title    string
		setup    func(reg registry.SkrRegistry) error
		guardErr string
		outcome  looper.FeatureGateOutcome
		reports  int
	}{
		{"PV builder declared azureRwxPv", func(reg registry.SkrRegistry) error {
			return builder(reg, &corev1.PersistentVolume{}).WithFeature(types.FeatureAzureRwxPv, "azure").Complete()
		}, "", looper.FeatureGateEnabled, 0},
		{"PV builder with no declaration", func(reg registry.SkrRegistry) error {
			return builder(reg, &corev1.PersistentVolume{}).Complete()
		}, "*v1.PersistentVolume", looper.FeatureGateDisabled, 1},
		{"PV builder declared azureRwxPv with no providers", func(reg registry.SkrRegistry) error {
			return builder(reg, &corev1.PersistentVolume{}).WithFeature(types.FeatureAzureRwxPv).Complete()
		}, `"azureRwxPv"`, looper.FeatureGateDisabled, 1},
		{"PV builder declared azureRwxPv2", func(reg registry.SkrRegistry) error {
			return builder(reg, &corev1.PersistentVolume{}).WithFeature("azureRwxPv2", "azure").Complete()
		}, `"azureRwxPv2"`, looper.FeatureGateDisabled, 1},
		{"PV builder declared azureRwxPv with an unknown provider", func(reg registry.SkrRegistry) error {
			return builder(reg, &corev1.PersistentVolume{}).WithFeature(types.FeatureAzureRwxPv, "azur").Complete()
		}, `"azur"`, looper.FeatureGateDisabled, 1},
		{"WafPolicy builder declared waf", func(reg registry.SkrRegistry) error {
			return builder(reg, &cloudresourcesv1beta1.WafPolicy{}).WithFeature(types.FeatureWAF, "aws").Complete()
		}, "*v1beta1.WafPolicy", looper.FeatureGateDisabled, 1},
		{"indexer on WafPolicy", func(reg registry.SkrRegistry) error {
			reg.IndexField(&cloudresourcesv1beta1.WafPolicy{}, "f", noIndexValues)
			return nil
		}, "", looper.FeatureGateNotSupportedByProvider, 0},
		{"indexer on ConfigMap", func(reg registry.SkrRegistry) error {
			reg.IndexField(&corev1.ConfigMap{}, "f", noIndexValues)
			return nil
		}, "*v1.ConfigMap", looper.FeatureGateDisabled, 1},
	}

	for _, c := range cases {
		t.Run(c.title, func(t *testing.T) {
			reg := registry.New(scheme)
			require.NoError(t, c.setup(reg))
			var reports []defectReport
			gate := looper.NewFeatureGateWithEvaluator(
				func(ctx context.Context, _ types.FeatureName, provider string) bool {
					return !feature.IsTrial(ctx) && provider == "azure"
				},
				func(kind looper.BindingKind, subject string, f types.FeatureName, reason string) {
					reports = append(reports, defectReport{kind, subject, f, reason})
				},
			)
			var binding looper.FeatureBinding
			if len(reg.Builders()) > 0 {
				binding = looper.BindingForBuilder(reg.Builders()[0], scheme)
			} else {
				binding = looper.BindingForObject(looper.BindingKindIndexer, reg.Indexers()[0].Obj(), scheme)
			}

			guardErr := testinfra.CheckRegistryFeatures(reg, scheme)
			outcome, _ := gate.Decide(context.Background(), binding, "azure")

			if c.guardErr == "" {
				assert.NoError(t, guardErr)
			} else {
				require.Error(t, guardErr)
				assert.Contains(t, guardErr.Error(), c.guardErr)
				assert.Contains(t, guardErr.Error(), feature.GuardDocPath)
			}
			assert.Equal(t, c.outcome, outcome)
			assert.Len(t, reports, c.reports)
		})
	}
}
