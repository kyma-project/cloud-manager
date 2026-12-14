package feature

import (
	"slices"

	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

const (
	gateReasonModule             = "module feature is always on"
	gateReasonPrerequisite       = "prerequisite feature is on unless trial"
	gateReasonPrerequisiteTrial  = "prerequisite feature is off on trial"
	gateReasonUnknownFeature     = "object has no feature"
	gateReasonUnknownKey         = "feature key is unknown"
	gateReasonRunnerUnsupported  = "runner provider is not supported by the object"
	gateReasonRunnerEnabled      = "feature is enabled for the runner provider"
	gateReasonRunnerDisabled     = "feature is not enabled for the runner provider"
	gateReasonObjProviderEnabled = "feature is enabled for a provider of the object"
	gateReasonNoProviderEnabled  = "feature is not enabled for any provider of the object"
)

// GateInput is the input of ObjectGate.
type GateInput struct {
	Feature types.FeatureName
	// ObjProviders nil or empty means all providers.
	ObjProviders []string
	// RunnerProvider empty means the runner has no provider, so the object is on if any of its providers is enabled.
	RunnerProvider string
	// Trial only affects prerequisite, for other features it is left to Enabled.
	Trial bool
	// Known tells that the feature is known to the engine, module and prerequisite included.
	Known   bool
	Enabled func(provider string) bool
}

// GateCause is the branch of ObjectGate that produced a decision.
type GateCause int

const (
	GateCauseModule GateCause = iota + 1
	GateCausePrerequisite
	GateCausePrerequisiteTrial
	GateCauseUnknownFeature
	GateCauseUnknownKey
	GateCauseRunnerUnsupported
	GateCauseRunnerEnabled
	GateCauseRunnerDisabled
	GateCauseObjProviderEnabled
	GateCauseNoProviderEnabled
)

// GateDecision is the outcome of ObjectGate.
type GateDecision struct {
	On     bool
	Cause  GateCause
	Reason string
}

// IsDefect tells that the object's feature has no toggle, which is a code defect rather than a configuration choice.
func (d GateDecision) IsDefect() bool {
	return d.Cause == GateCauseUnknownFeature || d.Cause == GateCauseUnknownKey
}

// ObjectGate decides whether an object of the given feature is on, and why.
func ObjectGate(in GateInput) GateDecision {
	switch in.Feature {
	case types.FeatureModule:
		return GateDecision{true, GateCauseModule, gateReasonModule}
	case types.FeaturePrerequisite:
		if in.Trial {
			return GateDecision{false, GateCausePrerequisiteTrial, gateReasonPrerequisiteTrial}
		}
		return GateDecision{true, GateCausePrerequisite, gateReasonPrerequisite}
	case types.FeatureUnknown:
		return GateDecision{false, GateCauseUnknownFeature, gateReasonUnknownFeature}
	}
	if !in.Known {
		return GateDecision{false, GateCauseUnknownKey, gateReasonUnknownKey}
	}

	if in.RunnerProvider != "" {
		if !SupportsProvider(in.ObjProviders, in.RunnerProvider) {
			return GateDecision{false, GateCauseRunnerUnsupported, gateReasonRunnerUnsupported}
		}
		if in.Enabled(in.RunnerProvider) {
			return GateDecision{true, GateCauseRunnerEnabled, gateReasonRunnerEnabled}
		}
		return GateDecision{false, GateCauseRunnerDisabled, gateReasonRunnerDisabled}
	}

	if slices.ContainsFunc(ProvidersOrAll(in.ObjProviders), in.Enabled) {
		return GateDecision{true, GateCauseObjProviderEnabled, gateReasonObjProviderEnabled}
	}
	return GateDecision{false, GateCauseNoProviderEnabled, gateReasonNoProviderEnabled}
}
