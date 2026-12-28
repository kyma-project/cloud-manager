package testinfra

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/onsi/ginkgo/v2"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/looper"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/registry"
	"github.com/kyma-project/cloud-manager/pkg/testinfra/infraScheme"
	"github.com/kyma-project/cloud-manager/pkg/testinfra/infraTypes"
)

const (
	guardBuilderDeclarations = "guard: expected exactly one registered builder declaring feature %q, found %d"

	featureSkipHint = "set " + feature.EnvFeatureConfigDir + " to the absolute path of pkg/feature/edge (or run make test)"

	// EnvFeatureSkipForbidden makes a feature skip fail the spec, for runs whose config must enable every feature.
	EnvFeatureSkipForbidden = "FEATURE_SKIP_FORBIDDEN"
)

// featureSkipReason returns the reason to skip a test of the binding's feature, and whether to skip.
// There is no runner provider: the test is on if the feature is on for any provider of the binding.
// It returns a guard error if the binding is invalid or its feature is not known to the engine.
func featureSkipReason(
	ctx context.Context,
	binding looper.FeatureBinding,
	enabled feature.RegistryEnabledFunc,
) (string, bool, error) {
	if err := checkBinding(binding); err != nil {
		return "", false, err
	}

	decision := feature.ObjectGate(feature.GateInput{
		Feature:      binding.Feature,
		ObjProviders: binding.Providers,
		Known:        feature.IsKnownFeature(binding.Feature),
		Enabled: func(provider string) bool {
			return enabled(ctx, binding.Feature, provider)
		},
	})
	if decision.On {
		return "", false, nil
	}

	return fmt.Sprintf("feature %s is off for providers %s; %s",
		binding.Feature, strings.Join(feature.ProvidersOrAll(binding.Providers), ", "), featureSkipHint), true, nil
}

// featureSkipReasonForObject decides for the feature and providers the object resolves to.
func featureSkipReasonForObject(
	ctx context.Context,
	obj client.Object,
	scheme *runtime.Scheme,
	enabled feature.RegistryEnabledFunc,
) (string, bool, error) {
	if obj == nil {
		return "", false, errors.New("cannot decide feature skip for nil object")
	}
	binding := looper.BindingForObject(looper.BindingKindController, obj, scheme)
	return featureSkipReason(ctx, binding, enabled)
}

// featureSkipReasonForName decides for the one builder of the registry that declares the feature.
func featureSkipReasonForName(
	ctx context.Context,
	reg registry.SkrRegistry,
	scheme *runtime.Scheme,
	name types.FeatureName,
	enabled feature.RegistryEnabledFunc,
) (string, bool, error) {
	var declaring []registry.Builder
	for _, b := range reg.Builders() {
		if declared, _ := b.DeclaredFeature(); declared == name {
			declaring = append(declaring, b)
		}
	}
	if len(declaring) != 1 {
		return "", false, errors.New(feature.GuardFailure(
			name,
			fmt.Sprintf(guardBuilderDeclarations, name, len(declaring)),
		))
	}
	return featureSkipReason(ctx, looper.BindingForBuilder(declaring[0], scheme), enabled)
}

// SkipIfFeatureDisabled skips the current spec if the feature of the object is off for all providers
// of the object, and fails it if the object has no known feature or its type is in no test scheme.
func SkipIfFeatureDisabled(obj client.Object) {
	ginkgo.GinkgoHelper()
	if obj == nil {
		ginkgo.Fail("cannot decide feature skip for nil object")
	}
	scheme := infraScheme.SchemeMap[infraScheme.ObjToClusterType(obj)]
	if scheme == nil {
		ginkgo.Fail(fmt.Sprintf("%T is not registered in any test scheme", obj))
	}
	failOrSkip(featureSkipReasonForObject(context.Background(), obj, scheme, feature.RegistryEnabledFor))
}

// SkipIfRegisteredFeatureDisabled skips the current spec if the feature is off for all providers of the one
// builder in the registry that declares it, and fails it if there is none or more than one, or if the
// declaration is invalid. Use it for controllers on objects that name no feature themselves.
func SkipIfRegisteredFeatureDisabled(reg registry.SkrRegistry, name types.FeatureName) {
	ginkgo.GinkgoHelper()
	scheme := infraScheme.SchemeMap[infraTypes.ClusterTypeSkr]
	failOrSkip(featureSkipReasonForName(context.Background(), reg, scheme, name, feature.RegistryEnabledFor))
}

func failOrSkip(reason string, shouldSkip bool, err error) {
	ginkgo.GinkgoHelper()
	if msg := skipFailure(reason, shouldSkip, err, os.Getenv(EnvFeatureSkipForbidden) != ""); msg != "" {
		ginkgo.Fail(msg)
	}
	if shouldSkip {
		ginkgo.Skip(reason)
	}
}

// skipFailure returns why the spec fails instead of running or skipping, or "" if it does not.
func skipFailure(reason string, shouldSkip bool, err error, skipForbidden bool) string {
	if err != nil {
		return err.Error()
	}
	if shouldSkip && skipForbidden {
		return EnvFeatureSkipForbidden + " is set, so the feature config must enable this: " + reason
	}
	return ""
}
