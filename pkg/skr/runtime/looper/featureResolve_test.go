package looper

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/common/objkind"
	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/registry"
)

// bindingTestObject is a feature-aware object with the given feature and providers.
type bindingTestObject struct {
	corev1.ConfigMap
	feature   types.FeatureName
	providers []string
}

func (o *bindingTestObject) SpecificToFeature() types.FeatureName { return o.feature }
func (o *bindingTestObject) SpecificToProviders() []string        { return o.providers }

func TestBindingForBuilder(t *testing.T) {
	scheme := commonscheme.SkrScheme
	const noFeature = types.FeatureName("")

	cases := []struct {
		title     string
		obj       client.Object
		declared  types.FeatureName
		declProv  []string
		subject   string
		feature   types.FeatureName
		providers []string
		err       error
	}{
		{"PersistentVolume declared azureRwxPv", &corev1.PersistentVolume{}, types.FeatureAzureRwxPv, []string{"azure"}, "*v1.PersistentVolume", types.FeatureAzureRwxPv, []string{"azure"}, nil},
		{"PersistentVolume declared azureRwxPv with empty providers", &corev1.PersistentVolume{}, types.FeatureAzureRwxPv, []string{}, "*v1.PersistentVolume", types.FeatureAzureRwxPv, nil, ErrDeclaredWithoutProviders},
		{"PersistentVolume declared azureRwxPv with no providers", &corev1.PersistentVolume{}, types.FeatureAzureRwxPv, nil, "*v1.PersistentVolume", types.FeatureAzureRwxPv, nil, ErrDeclaredWithoutProviders},
		{"PersistentVolume declared azureRwxPv with an unknown provider", &corev1.PersistentVolume{}, types.FeatureAzureRwxPv, []string{"azur"}, "*v1.PersistentVolume", types.FeatureAzureRwxPv, []string{"azur"}, ErrUnknownDeclaredProvider},
		{"prerequisite declared with an unknown provider", &corev1.PersistentVolume{}, types.FeaturePrerequisite, []string{"azur"}, "*v1.PersistentVolume", types.FeaturePrerequisite, []string{"azur"}, ErrUnknownDeclaredProvider},
		{"PersistentVolume declared azureRwxPv with a known and an unknown provider", &corev1.PersistentVolume{}, types.FeatureAzureRwxPv, []string{"azure", "azur"}, "*v1.PersistentVolume", types.FeatureAzureRwxPv, []string{"azure", "azur"}, ErrUnknownDeclaredProvider},
		{"WafPolicy declared waf", &cloudresourcesv1beta1.WafPolicy{}, types.FeatureWAF, []string{"aws"}, "*v1beta1.WafPolicy", types.FeatureWAF, []string{"aws"}, ErrDeclaredOnFeatureAwareObject},
		{"WafPolicy declared waf with an unknown provider", &cloudresourcesv1beta1.WafPolicy{}, types.FeatureWAF, []string{"azur"}, "*v1beta1.WafPolicy", types.FeatureWAF, []string{"azur"}, ErrDeclaredOnFeatureAwareObject},
		{"WafPolicy declared waf with no providers", &cloudresourcesv1beta1.WafPolicy{}, types.FeatureWAF, nil, "*v1beta1.WafPolicy", types.FeatureWAF, nil, ErrDeclaredOnFeatureAwareObject},
		{"PersistentVolume declared module", &corev1.PersistentVolume{}, types.FeatureModule, nil, "*v1.PersistentVolume", types.FeatureModule, nil, nil},
		{"PersistentVolume declared prerequisite with a provider", &corev1.PersistentVolume{}, types.FeaturePrerequisite, []string{"aws"}, "*v1.PersistentVolume", types.FeaturePrerequisite, []string{"aws"}, nil},
		{"PersistentVolume with no declaration", &corev1.PersistentVolume{}, noFeature, nil, "*v1.PersistentVolume", types.FeatureUnknown, nil, nil},
		{"WafPolicy with no declaration", &cloudresourcesv1beta1.WafPolicy{}, noFeature, nil, "*v1beta1.WafPolicy", types.FeatureWAF, []string{"aws"}, nil},
		{"no for-object", nil, noFeature, nil, "<none>", types.FeatureUnknown, nil, nil},
		{"no for-object declared azureRwxPv with no providers", nil, types.FeatureAzureRwxPv, nil, "<none>", types.FeatureAzureRwxPv, nil, ErrDeclaredWithoutProviders},
		{"no for-object declared azureRwxPv", nil, types.FeatureAzureRwxPv, []string{"azure"}, "<none>", types.FeatureAzureRwxPv, []string{"azure"}, nil},
	}

	for _, c := range cases {
		t.Run(c.title, func(t *testing.T) {
			b := registry.New(scheme).Register()
			if c.obj != nil {
				b.For(c.obj)
			}
			if c.declared != noFeature {
				b.WithFeature(c.declared, c.declProv...)
			}

			binding := BindingForBuilder(b, scheme)

			if c.err == nil {
				assert.NoError(t, binding.Err)
			} else {
				assert.ErrorIs(t, binding.Err, c.err)
			}
			binding.Err = nil
			assert.Equal(t, FeatureBinding{Kind: BindingKindController, Subject: c.subject, Feature: c.feature, Providers: c.providers}, binding)
		})
	}

	t.Run("the unknown provider error carries the first unknown provider", func(t *testing.T) {
		b := registry.New(scheme).Register().For(&corev1.PersistentVolume{}).WithFeature(types.FeatureAzureRwxPv, "azure", "azur", "gc")

		binding := BindingForBuilder(b, scheme)

		var unknown *UnknownProviderError
		require.ErrorAs(t, binding.Err, &unknown)
		assert.Equal(t, "azur", unknown.Provider)
		assert.ErrorIs(t, binding.Err, ErrUnknownDeclaredProvider)
		assert.Contains(t, binding.Err.Error(), `"azur"`)
	})

	t.Run("returns a copy of the declared providers", func(t *testing.T) {
		b := registry.New(scheme).Register().For(&corev1.PersistentVolume{}).WithFeature(types.FeatureAzureRwxPv, "azure")

		first := BindingForBuilder(b, scheme).Providers
		first[0] = "mutated"
		second := BindingForBuilder(b, scheme).Providers

		assert.Equal(t, []string{"azure"}, second)
	})
}

func TestBindingForObject(t *testing.T) {
	scheme := commonscheme.SkrScheme
	baseCrd := &unstructured.Unstructured{Object: map[string]any{}}
	baseCrd.SetAPIVersion("apiextensions.k8s.io/v1")
	baseCrd.SetKind("CustomResourceDefinition")
	group := cloudresourcesv1beta1.GroupVersion.Group
	crd := func(name, kind, g string) client.Object {
		u := objkind.NewCrdUnstructuredWithKindGroup(t, baseCrd, kind, g)
		u.SetName(name)
		return u
	}
	busola := objkind.NewBusolaCmUnstructuredKindGroup(t, "CloudResources")
	busola.SetName("cloudresources-busola")
	const crdPrefix = "apiextensions.k8s.io/v1, Kind=CustomResourceDefinition "

	cases := []struct {
		title     string
		kind      BindingKind
		obj       client.Object
		subject   string
		feature   types.FeatureName
		providers []string
	}{
		{"indexer on GcpNfsVolume", BindingKindIndexer, &cloudresourcesv1beta1.GcpNfsVolume{}, "*v1beta1.GcpNfsVolume", types.FeatureNfs, []string{"gcp"}},
		{"indexer on ConfigMap", BindingKindIndexer, &corev1.ConfigMap{}, "*v1.ConfigMap", types.FeatureUnknown, nil},
		{"indexer on a feature-aware type with empty providers", BindingKindIndexer, &bindingTestObject{feature: types.FeatureNfs, providers: []string{}}, "*looper.bindingTestObject", types.FeatureNfs, nil},
		{"installer CRD for IpRange", BindingKindInstallerManifest, crd("ipranges."+group, "IpRange", group), crdPrefix + "ipranges.cloud-resources.kyma-project.io", types.FeaturePrerequisite, nil},
		{"installer CRD for CloudResources", BindingKindInstallerManifest, crd("cloudresources."+group, "CloudResources", group), crdPrefix + "cloudresources.cloud-resources.kyma-project.io", types.FeatureModule, nil},
		{"installer Busola ConfigMap for CloudResources", BindingKindInstallerManifest, busola, "/v1, Kind=ConfigMap cloudresources-busola", types.FeatureModule, nil},
		{"installer CRD for WafPolicy", BindingKindInstallerManifest, crd("wafpolicies."+group, "WafPolicy", group), crdPrefix + "wafpolicies.cloud-resources.kyma-project.io", types.FeatureWAF, []string{"aws"}},
		{"installer CRD for example.com Foo", BindingKindInstallerManifest, crd("foos.example.com", "Foo", "example.com"), crdPrefix + "foos.example.com", types.FeatureUnknown, nil},
	}

	for _, c := range cases {
		t.Run(c.title, func(t *testing.T) {
			binding := BindingForObject(c.kind, c.obj, scheme)

			assert.Equal(t, c.kind, binding.Kind)
			assert.Equal(t, c.feature, binding.Feature)
			assert.Equal(t, c.providers, binding.Providers)
			assert.NoError(t, binding.Err)
			assert.Equal(t, c.subject, binding.Subject)
		})
	}
}

func TestFeatureBindingDefect(t *testing.T) {
	known := func(f types.FeatureName) bool { return f != "nfss" }
	tests := []struct {
		title   string
		binding FeatureBinding
		defect  BindingDefect
		isDecl  bool
	}{
		{"declared without providers", FeatureBinding{Feature: types.FeatureNfs, Err: ErrDeclaredWithoutProviders}, BindingDefectDeclaredWithoutProviders, true},
		{"unknown declared provider", FeatureBinding{Feature: types.FeatureNfs, Err: &UnknownProviderError{Provider: "azur"}}, BindingDefectUnknownDeclaredProvider, true},
		{"declared on feature aware object", FeatureBinding{Feature: types.FeatureNfs, Err: ErrDeclaredOnFeatureAwareObject}, BindingDefectDeclaredOnFeatureAwareObject, true},
		{"other error", FeatureBinding{Feature: types.FeatureNfs, Err: errors.New("x")}, BindingDefectInvalidDeclaration, true},
		{"unknown feature", FeatureBinding{Feature: types.FeatureUnknown}, BindingDefectUnknownFeature, false},
		{"feature not in registry", FeatureBinding{Feature: "nfss"}, BindingDefectUnknownKey, false},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			defect, ok := tt.binding.Defect(known)
			require.True(t, ok)
			assert.Equal(t, tt.defect, defect)
			assert.Equal(t, tt.isDecl, defect.IsDeclaration())
		})
	}

	t.Run("valid binding", func(t *testing.T) {
		_, ok := FeatureBinding{Feature: types.FeatureNfs}.Defect(known)
		assert.False(t, ok)
	})
}

func TestBindingDefectCode(t *testing.T) {
	tests := []struct {
		defect BindingDefect
		code   string
	}{
		{BindingDefectDeclaredWithoutProviders, "declaredWithoutProviders"},
		{BindingDefectUnknownDeclaredProvider, "unknownDeclaredProvider"},
		{BindingDefectDeclaredOnFeatureAwareObject, "declaredOnFeatureAwareObject"},
		{BindingDefectInvalidDeclaration, "invalidDeclaration"},
		{BindingDefectUnknownFeature, "unknownFeature"},
		{BindingDefectUnknownKey, "unknownKey"},
	}
	seen := map[string]BindingDefect{}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			assert.Equal(t, tt.code, tt.defect.Code())
			assert.NotContains(t, seen, tt.code)
			seen[tt.code] = tt.defect
		})
	}

	t.Run("every defect value has a code", func(t *testing.T) {
		for d := BindingDefectDeclaredWithoutProviders; d <= BindingDefectUnknownKey; d++ {
			assert.NotEmpty(t, d.Code(), "defect %d", d)
		}
	})
}
