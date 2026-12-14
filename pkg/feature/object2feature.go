package feature

import (
	"github.com/kyma-project/cloud-manager/pkg/common/objkind"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func tryFeatureAwareOnGK(gk schema.GroupKind, scheme *runtime.Scheme) (types.FeatureName, bool) {
	versions := scheme.VersionsForGroupKind(schema.GroupKind{
		Group: gk.Group,
		Kind:  gk.Kind,
	})
	for _, version := range versions {
		x, err := scheme.New(schema.GroupVersionKind{
			Group:   version.Group,
			Version: version.Version,
			Kind:    gk.Kind,
		})
		if err == nil {
			if fa, ok := x.(types.FeatureAwareObject); ok {
				return fa.SpecificToFeature(), true
			}
		}
	}
	return "", false
}

// ObjectToFeature returns FeatureName specific to the object.
// It first checks if the object implements types.FeatureAwareObject. If not, it resolves the object's
// kind through the scheme, falling back to the kind and group of a CRD or Busola ConfigMap, and takes the
// feature from the scheme's types.FeatureAwareObject. It returns types.FeatureUnknown if none matches.
func ObjectToFeature(obj client.Object, scheme *runtime.Scheme) types.FeatureName {
	if fa, ok := obj.(types.FeatureAwareObject); ok {
		return fa.SpecificToFeature()
	}

	if u, ok := obj.(*unstructured.Unstructured); ok {
		x, err := scheme.New(u.GroupVersionKind())
		if err == nil {
			if ufa, ok := x.(types.FeatureAwareObject); ok {
				return ufa.SpecificToFeature()
			}
		}
	}

	kindInfo := objkind.ObjectKinds(obj, scheme)

	if kindInfo.CrdOK {
		if f, ok := tryFeatureAwareOnGK(kindInfo.CrdGK, scheme); ok {
			return f
		}
	}

	if kindInfo.BusolaOK {
		if f, ok := tryFeatureAwareOnGK(kindInfo.BusolaGK, scheme); ok {
			return f
		}
	}

	return types.FeatureUnknown
}
