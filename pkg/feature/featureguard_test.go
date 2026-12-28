package feature

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

var guardSkipKinds = regexp.MustCompile(`^(CreateOptions|GetOptions|ListOptions|WatchOptions|PatchOptions|DeleteOptions|UpdateOptions|WatchEvent.*|.*List)$`)

func guardScheme(scheme *runtime.Scheme, group string) (failures, visited []string) {
	allowed := GuardAllowedFeatures()
	providers := cloudcontrolv1beta1.AllProviders()

	for gvk := range scheme.AllKnownTypes() {
		if gvk.Group != group || guardSkipKinds.MatchString(gvk.Kind) {
			continue
		}
		visited = append(visited, gvk.Kind)
		obj, err := scheme.New(gvk)
		if err != nil {
			failures = append(failures, GuardFailure(gvk.Kind, err.Error()))
			continue
		}

		if fa, ok := obj.(types.FeatureAwareObject); !ok {
			failures = append(failures, GuardFailure(gvk.Kind, GuardNotFeatureAware))
		} else if f := fa.SpecificToFeature(); !slices.Contains(allowed, f) {
			failures = append(failures, GuardFailure(gvk.Kind, fmt.Sprintf(GuardFeatureNotAllowed, f)))
		}

		if pa, ok := obj.(types.ProviderAwareObject); !ok {
			failures = append(failures, GuardFailure(gvk.Kind, GuardNotProviderAware))
		} else {
			for _, p := range pa.SpecificToProviders() {
				if !slices.Contains(providers, p) {
					failures = append(failures, GuardFailure(gvk.Kind, fmt.Sprintf(GuardProviderUnknown, p)))
				}
			}
		}
	}

	slices.Sort(failures)
	slices.Sort(visited)
	return failures, visited
}

type guardBase struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata"`
}

func (in *guardBase) DeepCopyObject() runtime.Object {
	out := *in
	return &out
}

type guardValid struct{ guardBase }

func (in *guardValid) SpecificToFeature() types.FeatureName { return types.FeatureNfs }
func (in *guardValid) SpecificToProviders() []string        { return []string{"aws"} }

type guardEmptyFeature struct{ guardBase }

func (in *guardEmptyFeature) SpecificToFeature() types.FeatureName { return "" }
func (in *guardEmptyFeature) SpecificToProviders() []string        { return nil }

type guardUnknownFeature struct{ guardBase }

func (in *guardUnknownFeature) SpecificToFeature() types.FeatureName { return types.FeatureUnknown }
func (in *guardUnknownFeature) SpecificToProviders() []string        { return nil }

type guardTypoFeature struct{ guardBase }

func (in *guardTypoFeature) SpecificToFeature() types.FeatureName { return "nfss" }
func (in *guardTypoFeature) SpecificToProviders() []string        { return nil }

type guardNoFeatureMethod struct{ guardBase }

func (in *guardNoFeatureMethod) SpecificToProviders() []string { return nil }

type guardNoProvidersMethod struct{ guardBase }

func (in *guardNoProvidersMethod) SpecificToFeature() types.FeatureName { return types.FeatureNfs }

type guardTypoProvider struct{ guardBase }

func (in *guardTypoProvider) SpecificToFeature() types.FeatureName { return types.FeatureNfs }
func (in *guardTypoProvider) SpecificToProviders() []string        { return []string{"azur"} }

func TestFeatureGuard(t *testing.T) {
	const group = "guard.test.io"

	t.Run("Every cloud-resources type declares a valid feature and providers", func(t *testing.T) {
		scheme := runtime.NewScheme()
		require.NoError(t, cloudresourcesv1beta1.AddToScheme(scheme))

		failures, visited := guardScheme(scheme, cloudresourcesv1beta1.GroupVersion.Group)

		assert.Empty(t, failures)
		for _, kind := range []string{"CloudResources", "IpRange", "GcpSubnet"} {
			assert.Contains(t, visited, kind)
		}
	})

	t.Run("Guard rejects bad declarations", func(t *testing.T) {
		cases := []struct {
			title  string
			obj    runtime.Object
			reason string
		}{
			{`returns feature ""`, &guardEmptyFeature{}, fmt.Sprintf(GuardFeatureNotAllowed, "")},
			{`returns feature "unknown"`, &guardUnknownFeature{}, fmt.Sprintf(GuardFeatureNotAllowed, types.FeatureUnknown)},
			{`returns feature "nfss"`, &guardTypoFeature{}, fmt.Sprintf(GuardFeatureNotAllowed, "nfss")},
			{"does not implement FeatureAwareObject", &guardNoFeatureMethod{}, GuardNotFeatureAware},
			{"does not implement ProviderAwareObject", &guardNoProvidersMethod{}, GuardNotProviderAware},
			{`lists provider "azur"`, &guardTypoProvider{}, fmt.Sprintf(GuardProviderUnknown, "azur")},
		}

		for _, c := range cases {
			t.Run(c.title, func(t *testing.T) {
				scheme := runtime.NewScheme()
				scheme.AddKnownTypeWithName(schema.GroupVersionKind{Group: group, Version: "v1", Kind: "Good"}, &guardValid{})
				scheme.AddKnownTypeWithName(schema.GroupVersionKind{Group: group, Version: "v1", Kind: "Bad"}, c.obj)

				failures, _ := guardScheme(scheme, group)

				require.Len(t, failures, 1)
				assert.Contains(t, failures[0], "Bad")
				assert.Contains(t, failures[0], c.reason)
				assert.Contains(t, failures[0], "guard:")
				assert.Contains(t, failures[0], GuardDocPath)
				assert.NotContains(t, failures[0], "Good")
			})
		}
	})

	t.Run("Module and prerequisite assignments", func(t *testing.T) {
		assert.Equal(t, types.FeatureModule, (&cloudresourcesv1beta1.CloudResources{}).SpecificToFeature())
		assert.Equal(t, types.FeaturePrerequisite, (&cloudresourcesv1beta1.IpRange{}).SpecificToFeature())
		assert.Equal(t, types.FeatureRedisCluster, (&cloudresourcesv1beta1.GcpSubnet{}).SpecificToFeature())
	})

	t.Run("Allowed features equal the types feature constants but unknown", func(t *testing.T) {
		constants := slices.DeleteFunc(featureNameConstants(t), func(f string) bool { return f == types.FeatureUnknown })

		require.NotEmpty(t, constants)
		assert.ElementsMatch(t, constants, GuardAllowedFeatures())
	})

	t.Run("Allowed features include module and prerequisite but not unknown", func(t *testing.T) {
		allowed := GuardAllowedFeatures()

		assert.Contains(t, allowed, types.FeatureModule)
		assert.Contains(t, allowed, types.FeaturePrerequisite)
		assert.NotContains(t, allowed, types.FeatureUnknown)
	})

	t.Run("Linked doc exists", func(t *testing.T) {
		_, err := os.Stat("../../" + GuardDocPath)
		assert.NoError(t, err)
	})
}

func TestIsKnownFeature(t *testing.T) {
	for _, name := range []types.FeatureName{types.FeatureNfs, types.FeatureWAF, types.FeatureAzureRwxPv, types.FeatureModule, types.FeaturePrerequisite} {
		assert.True(t, IsKnownFeature(name), name)
	}
	for _, name := range []types.FeatureName{types.FeatureUnknown, "azureRwxPv2", "NFS"} {
		assert.False(t, IsKnownFeature(name), name)
	}
}
