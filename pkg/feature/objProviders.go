package feature

import (
	"slices"

	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/common/objkind"
	featuretypes "github.com/kyma-project/cloud-manager/pkg/feature/types"
)

// ObjProviders returns the providers the object is specific to; nil or empty means all providers.
func ObjProviders(o client.Object, scheme *runtime.Scheme) []string {
	if pa, ok := o.(featuretypes.ProviderAwareObject); ok {
		return pa.SpecificToProviders()
	}
	providers, _ := providersFromScheme(o, scheme)
	return providers
}

// IsKnownProvider reports whether p is one of the known provider types.
func IsKnownProvider(p string) bool {
	return slices.Contains(cloudcontrolv1beta1.AllProviders(), p)
}

// ProvidersOrAll returns providers, or all known providers when providers is nil or empty.
func ProvidersOrAll(providers []string) []string {
	if len(providers) == 0 {
		return cloudcontrolv1beta1.AllProviders()
	}
	return providers
}

// SupportsProvider reports whether runnerProvider is supported by objProviders. An empty runnerProvider is always
// supported, and nil or empty objProviders mean all known providers.
func SupportsProvider(objProviders []string, runnerProvider string) bool {
	if runnerProvider == "" {
		return true
	}
	return slices.Contains(ProvidersOrAll(objProviders), runnerProvider)
}

func providersFromScheme(o client.Object, scheme *runtime.Scheme) ([]string, bool) {
	kindInfo := objkind.ObjectKinds(o, scheme)
	if !kindInfo.AnyOK() {
		return nil, false
	}
	gk := kindInfo.RealObjGK()
	versions := scheme.VersionsForGroupKind(gk)
	if len(versions) == 0 {
		return nil, false
	}
	obj, err := scheme.New(versions[0].WithKind(gk.Kind))
	if err != nil {
		return nil, false
	}
	pa, ok := obj.(featuretypes.ProviderAwareObject)
	if !ok {
		return nil, false
	}
	return pa.SpecificToProviders(), true
}
