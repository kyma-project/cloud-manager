package feature

import (
	"fmt"
	"slices"

	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

const (
	GuardDocPath = "docs/contributor/adding-a-feature.md"

	GuardNotFeatureAware   = "guard: type does not implement FeatureAwareObject"
	GuardNotProviderAware  = "guard: type does not implement ProviderAwareObject"
	GuardFeatureNotAllowed = "guard: feature %q is not allowed"
	GuardProviderUnknown   = "guard: provider %q is not a known provider"
)

var (
	allowedFeatures   = slices.Concat([]types.FeatureName{types.FeatureModule, types.FeaturePrerequisite}, registryKeys())
	allowedFeatureSet = toSet(allowedFeatures)
)

// IsKnownFeature reports whether name is a feature the engine knows: module, prerequisite or a registry feature.
func IsKnownFeature(name types.FeatureName) bool {
	_, ok := allowedFeatureSet[name]
	return ok
}

// GuardAllowedFeatures are the features an object or builder may resolve to: module, prerequisite and the registry.
func GuardAllowedFeatures() []types.FeatureName {
	return slices.Clone(allowedFeatures)
}

func GuardFailure(subject, reason string) string {
	return fmt.Sprintf("%s: %s, see %s", subject, reason, GuardDocPath)
}
