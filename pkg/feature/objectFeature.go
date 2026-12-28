package feature

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

// FeatureForObjectEnabledPredicate is true if the feature of the object is on for the provider of the context.
// Without a provider in the context it is true if the feature is on for any provider of the object.
// It is false on trial, and false for an object whose feature has no toggle, module included.
func FeatureForObjectEnabledPredicate(obj client.Object) composed.Predicate {
	return func(ctx context.Context, state composed.State) bool {
		return objectPredicate(currentEngine.Load(), obj)(ctx, state)
	}
}

func objectPredicate(e *engine, obj client.Object) composed.Predicate {
	return func(ctx context.Context, state composed.State) bool {
		if IsTrial(ctx) {
			return false
		}
		scheme := state.Cluster().Scheme()
		featureName := ObjectToFeature(obj, scheme)
		if featureName == types.FeatureModule {
			e.reportGateDefect(featureName)
			return false
		}
		decision := ObjectGate(GateInput{
			Feature:        featureName,
			ObjProviders:   ObjProviders(obj, scheme),
			RunnerProvider: NewContextReaderFromCtx(ctx).Provider(),
			Known:          IsKnownFeature(featureName),
			Enabled: func(provider string) bool {
				return registryEnabledFor(e, ctx, featureName, provider)
			},
		})
		if decision.IsDefect() {
			e.reportGateDefect(featureName)
		}
		return decision.On
	}
}

func (e *engine) reportGateDefect(featureName types.FeatureName) {
	caller := e.callerOutsideSkipPkg()
	if !e.claimFirstOccurrence(dedupKey{event: EventGateDefect, key: featureName, caller: caller}) {
		return
	}
	e.logger.Error(nil, "feature of the object has no toggle, treated as off",
		LogKeyEvent, EventGateDefect,
		LogKeyKey, featureName,
		LogKeyCaller, caller,
	)
}
