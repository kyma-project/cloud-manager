package feature

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/common/objkind"
	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
)

func TestObjProviders(t *testing.T) {
	g := cloudresourcesv1beta1.GroupVersion.Group
	v := cloudresourcesv1beta1.GroupVersion.Version
	aws := string(cloudcontrolv1beta1.ProviderAws)
	gcp := string(cloudcontrolv1beta1.ProviderGCP)

	testData := []struct {
		title    string
		obj      client.Object
		scheme   *runtime.Scheme
		expected []string
	}{
		{"typed WafPolicy", &cloudresourcesv1beta1.WafPolicy{}, commonscheme.SkrScheme, []string{aws}},
		{"unstructured GcpNfsVolume", objkind.NewUnstructuredWithGVK(g, v, "GcpNfsVolume"), commonscheme.SkrScheme, []string{gcp}},
		{"typed CloudResources", &cloudresourcesv1beta1.CloudResources{}, commonscheme.SkrScheme, nil},
		{"unstructured CloudResources", objkind.NewUnstructuredWithGVK(g, v, "CloudResources"), commonscheme.SkrScheme, nil},
		{"unstructured kind unknown to scheme", objkind.NewUnstructuredWithGVK(g, v, "NoSuchKind"), commonscheme.SkrScheme, nil},
		{"unstructured with empty scheme", objkind.NewUnstructuredWithGVK(g, v, "WafPolicy"), runtime.NewScheme(), nil},
		{"typed WafPolicy with empty scheme", &cloudresourcesv1beta1.WafPolicy{}, runtime.NewScheme(), []string{aws}},
	}

	for _, data := range testData {
		t.Run(data.title, func(t *testing.T) {
			assert.Equal(t, data.expected, ObjProviders(data.obj, data.scheme))
		})
	}
}

func TestObjProvidersSupportedByRunnerProvider(t *testing.T) {
	const (
		aws = cloudcontrolv1beta1.ProviderAws
		gcp = cloudcontrolv1beta1.ProviderGCP
	)
	g := cloudresourcesv1beta1.GroupVersion.Group
	v := cloudresourcesv1beta1.GroupVersion.Version

	baseCrd := &unstructured.Unstructured{Object: map[string]any{}}
	baseCrd.SetAPIVersion(apiextensionsv1.SchemeGroupVersion.String())
	baseCrd.SetKind("CustomResourceDefinition")

	allProviders := cloudcontrolv1beta1.AllProviderTypes()

	testData := []struct {
		title     string
		obj       client.Object
		supported []cloudcontrolv1beta1.ProviderType
	}{
		{"IpRange typed", &cloudresourcesv1beta1.IpRange{}, allProviders},
		{"IpRange unstructured", objkind.NewUnstructuredWithGVK(g, v, "IpRange"), allProviders},
		{"IpRange CRD typed", objkind.NewCrdTypedV1WithKindGroup(t, "IpRange", g), allProviders},
		{"IpRange CRD unstructured", objkind.NewCrdUnstructuredWithKindGroup(t, baseCrd, "IpRange", g), allProviders},
		{"IpRange Busola typed", objkind.NewBusolaCmTypedKindGroup(t, "IpRange"), allProviders},
		{"IpRange Busola unstructured", objkind.NewBusolaCmUnstructuredKindGroup(t, "IpRange"), allProviders},
		{"WafPolicy CRD unstructured", objkind.NewCrdUnstructuredWithKindGroup(t, baseCrd, "WafPolicy", g), []cloudcontrolv1beta1.ProviderType{aws}},
		{"WafPolicy Busola unstructured", objkind.NewBusolaCmUnstructuredKindGroup(t, "WafPolicy"), []cloudcontrolv1beta1.ProviderType{aws}},
		{"GcpNfsVolumeBackup typed", &cloudresourcesv1beta1.GcpNfsVolumeBackup{}, []cloudcontrolv1beta1.ProviderType{gcp}},
	}

	for _, data := range testData {
		for _, provider := range allProviders {
			t.Run(fmt.Sprintf("%s %s", data.title, provider), func(t *testing.T) {
				providers := ObjProviders(data.obj, commonscheme.SkrScheme)
				assert.Equal(t, slices.Contains(data.supported, provider), SupportsProvider(providers, string(provider)))
			})
		}
		t.Run(data.title+" without runner provider", func(t *testing.T) {
			assert.True(t, SupportsProvider(ObjProviders(data.obj, commonscheme.SkrScheme), ""))
		})
	}

	t.Run("IpRange with an empty scheme", func(t *testing.T) {
		providers := ObjProviders(&cloudresourcesv1beta1.IpRange{}, runtime.NewScheme())
		for _, provider := range allProviders {
			assert.True(t, SupportsProvider(providers, string(provider)), provider)
		}
	})

	t.Run("typed object with an empty scheme", func(t *testing.T) {
		providers := ObjProviders(&cloudresourcesv1beta1.GcpNfsVolumeBackup{}, runtime.NewScheme())
		assert.True(t, SupportsProvider(providers, string(gcp)))
		assert.False(t, SupportsProvider(providers, string(aws)))
	})
}

func TestSupportsProvider(t *testing.T) {
	testData := []struct {
		providers []string
		runner    string
		supported bool
	}{
		{nil, "aws", true},
		{[]string{}, "aws", true},
		{[]string{"aws"}, "aws", true},
		{[]string{"aws", "gcp"}, "gcp", true},
		{[]string{"gcp"}, "aws", false},
		{[]string{"gcp"}, "", true},
		{nil, "", true},
		{[]string{}, "", true},
		{nil, "foo", false},
		{[]string{"aws"}, "foo", false},
	}
	for _, data := range testData {
		assert.Equal(t, data.supported, SupportsProvider(data.providers, data.runner), "providers %v runner %q", data.providers, data.runner)
	}
}

func TestProvidersOrAll(t *testing.T) {
	assert.Equal(t, cloudcontrolv1beta1.AllProviders(), ProvidersOrAll(nil))
	assert.Equal(t, cloudcontrolv1beta1.AllProviders(), ProvidersOrAll([]string{}))
	assert.Equal(t, []string{"gcp"}, ProvidersOrAll([]string{"gcp"}))
	assert.Equal(t, []string{"azur"}, ProvidersOrAll([]string{"azur"}))
}

func TestIsKnownProvider(t *testing.T) {
	for _, p := range cloudcontrolv1beta1.AllProviders() {
		assert.True(t, IsKnownProvider(p), p)
	}
	for _, p := range []string{"", "azur", "AWS", "foo"} {
		assert.False(t, IsKnownProvider(p), p)
	}
}
