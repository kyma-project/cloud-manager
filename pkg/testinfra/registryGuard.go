package testinfra

import (
	"errors"
	"fmt"

	"github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/looper"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/registry"
)

const (
	guardPrefix = "guard: "

	guardDetailIndexerNotFeatureAware = "type does not implement FeatureAwareObject"
	guardDetailBuilderNoFeature       = "builder resolves to feature %q, declare an allowed feature with WithFeature or make the type feature-aware"
	guardDetailKeyNotInRegistry       = "feature %q is not in the registry"
	guardDetailDeclared               = "feature %q: %v"
)

// CheckRegistryFeatures returns the guard failures of the registered builders and indexers, one line per item.
func CheckRegistryFeatures(reg registry.SkrRegistry, scheme *runtime.Scheme) error {
	var errs []error
	for _, b := range reg.Builders() {
		if err := checkBinding(looper.BindingForBuilder(b, scheme)); err != nil {
			errs = append(errs, err)
		}
	}
	for _, i := range reg.Indexers() {
		if err := checkBinding(looper.BindingForObject(looper.BindingKindIndexer, i.Obj(), scheme)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func checkBinding(b looper.FeatureBinding) error {
	subject := fmt.Sprintf("%s %s", b.Kind, b.Subject)
	if reason := bindingGuardReason(b); reason != "" {
		return errors.New(feature.GuardFailure(subject, reason))
	}
	return nil
}

func bindingGuardReason(b looper.FeatureBinding) string {
	defect, isDefect := b.Defect(feature.IsKnownFeature)
	if !isDefect {
		return ""
	}
	return guardPrefix + defect.Code() + ": " + bindingGuardDetail(b, defect)
}

func bindingGuardDetail(b looper.FeatureBinding, defect looper.BindingDefect) string {
	switch {
	case b.Err != nil:
		return fmt.Sprintf(guardDetailDeclared, b.Feature, b.Err)
	case defect == looper.BindingDefectUnknownFeature && b.Kind == looper.BindingKindIndexer:
		return guardDetailIndexerNotFeatureAware
	case defect == looper.BindingDefectUnknownFeature:
		return fmt.Sprintf(guardDetailBuilderNoFeature, b.Feature)
	}
	return fmt.Sprintf(guardDetailKeyNotInRegistry, b.Feature)
}

func ExpectRegistryFeatures(reg registry.SkrRegistry, scheme *runtime.Scheme) {
	gomega.ExpectWithOffset(1, CheckRegistryFeatures(reg, scheme)).To(gomega.Succeed())
}
