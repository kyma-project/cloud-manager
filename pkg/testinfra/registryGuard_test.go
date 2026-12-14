package testinfra

import (
	"strings"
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
)

type guardTestFactory struct{}

func (guardTestFactory) New(skrreconcile.ReconcilerArguments) reconcile.Reconciler { return nil }

func guardTestRegistry() registry.SkrRegistry {
	return registry.New(commonscheme.SkrScheme)
}

func guardTestBuilder(reg registry.SkrRegistry, obj client.Object) registry.Builder {
	return reg.Register().WithFactory(guardTestFactory{}).For(obj)
}

type guardNfssObject struct{ corev1.ConfigMap }

func (*guardNfssObject) SpecificToFeature() types.FeatureName { return "nfss" }

func noIndexValues(client.Object) []string { return nil }

func TestCheckRegistryFeatures(t *testing.T) {
	scheme := commonscheme.SkrScheme

	t.Run("passes for valid registrations", func(t *testing.T) {
		reg := guardTestRegistry()
		require.NoError(t, guardTestBuilder(reg, &cloudresourcesv1beta1.WafPolicy{}).Complete())
		require.NoError(t, guardTestBuilder(reg, &corev1.PersistentVolume{}).WithFeature(types.FeatureAzureRwxPv, "azure").Complete())
		require.NoError(t, guardTestBuilder(reg, &corev1.PersistentVolumeClaim{}).WithFeature(types.FeatureModule).Complete())
		require.NoError(t, guardTestBuilder(reg, &corev1.ConfigMap{}).WithFeature(types.FeaturePrerequisite).Complete())
		reg.IndexField(&cloudresourcesv1beta1.AwsNfsVolume{}, "f", noIndexValues)

		assert.NoError(t, CheckRegistryFeatures(reg, scheme))
	})

	t.Run("Registry guard rejects bad registrations", func(t *testing.T) {
		cases := []struct {
			title  string
			setup  func(reg registry.SkrRegistry) error
			named  string
			reason string
		}{
			{
				"a PersistentVolume builder and no declared feature",
				func(reg registry.SkrRegistry) error {
					return guardTestBuilder(reg, &corev1.PersistentVolume{}).Complete()
				},
				"PersistentVolume",
				`guard: unknownFeature: builder resolves to feature "unknown", declare an allowed feature with WithFeature or make the type feature-aware`,
			},
			{
				"a declared feature azureRwxPv without providers",
				func(reg registry.SkrRegistry) error {
					return guardTestBuilder(reg, &corev1.PersistentVolume{}).WithFeature(types.FeatureAzureRwxPv).Complete()
				},
				"azureRwxPv",
				`guard: declaredWithoutProviders: feature "azureRwxPv": declared feature has no providers`,
			},
			{
				"a builder with no object",
				func(reg registry.SkrRegistry) error {
					return reg.Register().WithFactory(guardTestFactory{}).Complete()
				},
				"<none>",
				`guard: unknownFeature: builder resolves to feature "unknown", declare an allowed feature with WithFeature or make the type feature-aware`,
			},
			{
				"a builder whose type returns a feature outside the allowed set",
				func(reg registry.SkrRegistry) error {
					return guardTestBuilder(reg, &guardNfssObject{}).Complete()
				},
				"guardNfssObject",
				`guard: unknownKey: feature "nfss" is not in the registry`,
			},
			{
				"a declared feature outside the allowed set",
				func(reg registry.SkrRegistry) error {
					return guardTestBuilder(reg, &corev1.PersistentVolume{}).WithFeature("nfss", "azure").Complete()
				},
				"nfss",
				`guard: unknownKey: feature "nfss" is not in the registry`,
			},
			{
				"a declared provider that is not a provider type",
				func(reg registry.SkrRegistry) error {
					return guardTestBuilder(reg, &corev1.PersistentVolume{}).WithFeature(types.FeatureAzureRwxPv, "azur").Complete()
				},
				"azur",
				`guard: unknownDeclaredProvider: feature "azureRwxPv": declared provider is not a known provider: "azur"`,
			},
			{
				"a declaration on a feature-aware type",
				func(reg registry.SkrRegistry) error {
					return guardTestBuilder(reg, &cloudresourcesv1beta1.GcpNfsVolume{}).WithFeature(types.FeatureNfs, "gcp").Complete()
				},
				"GcpNfsVolume",
				`guard: declaredOnFeatureAwareObject: feature "nfs": feature is declared on an object that names its own feature`,
			},
			{
				"an indexer on an object that is not feature-aware",
				func(reg registry.SkrRegistry) error {
					reg.IndexField(&corev1.Secret{}, "f", noIndexValues)
					return nil
				},
				"Secret",
				"guard: unknownFeature: type does not implement FeatureAwareObject",
			},
		}

		for _, c := range cases {
			t.Run(c.title, func(t *testing.T) {
				reg := guardTestRegistry()
				require.NoError(t, guardTestBuilder(reg, &cloudresourcesv1beta1.WafPolicy{}).Complete())
				require.NoError(t, c.setup(reg))

				err := CheckRegistryFeatures(reg, scheme)

				require.Error(t, err)
				assert.Contains(t, err.Error(), c.named)
				assert.Contains(t, err.Error(), c.reason)
				assert.Contains(t, err.Error(), "guard:")
				assert.Contains(t, err.Error(), feature.GuardDocPath)
				assert.NotContains(t, err.Error(), "WafPolicy")
			})
		}
	})
}

func TestCheckRegistryFeaturesReportsEveryFailureAtOnce(t *testing.T) {
	reg := guardTestRegistry()
	require.NoError(t, guardTestBuilder(reg, &corev1.PersistentVolume{}).Complete())
	reg.IndexField(&corev1.ConfigMap{}, "f", noIndexValues)

	err := CheckRegistryFeatures(reg, commonscheme.SkrScheme)

	require.Error(t, err)
	lines := strings.Split(err.Error(), "\n")
	require.Len(t, lines, 2)
	assert.Contains(t, lines[0], "Controller *v1.PersistentVolume")
	assert.Contains(t, lines[0], "guard: unknownFeature: builder resolves to feature")
	assert.Contains(t, lines[1], "Indexer *v1.ConfigMap")
	assert.Contains(t, lines[1], "guard: unknownFeature: type does not implement FeatureAwareObject")
}

func TestProductionRegistrationsBindToTheirFeature(t *testing.T) {
	testData := []struct {
		title string
		setup func(reg registry.SkrRegistry) error
	}{
		{"test-only PersistentVolume setup", SetupPvController},
		{"test-only PVC setup", SetupPVCController},
	}

	for _, data := range testData {
		t.Run(data.title, func(t *testing.T) {
			reg := guardTestRegistry()
			require.NoError(t, data.setup(reg))
			require.Len(t, reg.Builders(), 1)

			binding := looper.BindingForBuilder(reg.Builders()[0], commonscheme.SkrScheme)

			assert.Equal(t, types.FeatureModule, binding.Feature)
			assert.Nil(t, binding.Providers)
			assert.NoError(t, binding.Err)
		})
	}
}
