package looper

import (
	"context"
	"sync"

	"github.com/go-logr/logr"

	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

// FeatureGateOutcome is the decision of a FeatureGate.
type FeatureGateOutcome string

const (
	FeatureGateEnabled                FeatureGateOutcome = "enabled"
	FeatureGateDisabled               FeatureGateOutcome = "disabled"
	FeatureGateNotSupportedByProvider FeatureGateOutcome = "notSupportedByProvider"
)

const (
	featureGateReasonProviderNotSupported = "provider is not supported by the item"

	// FeatureGateDefectEvent is the "event" field of the error log of a code defect.
	FeatureGateDefectEvent = "featureGateDefect"

	featureGateDefectUnknownFeature               = "unknownFeature"
	featureGateDefectUnknownKey                   = "unknownKey"
	featureGateDefectDeclaredWithoutProviders     = "declaredWithoutProviders"
	featureGateDefectUnknownDeclaredProvider      = "unknownDeclaredProvider"
	featureGateDefectDeclaredOnFeatureAwareObject = "declaredOnFeatureAwareObject"
	featureGateDefectInvalidDeclaration           = "invalidDeclaration"
)

// FeatureGate decides whether the looper starts the item, and why.
// An empty provider means the runner has none.
type FeatureGate interface {
	Decide(ctx context.Context, binding FeatureBinding, provider string) (FeatureGateOutcome, string)
}

// featureGateDefect is a code defect: an item whose feature cannot be gated.
type featureGateDefect struct {
	kind    BindingKind
	subject string
	feature types.FeatureName
	reason  string
}

type featureGate struct {
	known    func(types.FeatureName) bool
	enabled  feature.RegistryEnabledFunc
	logger   func() logr.Logger
	report   func(featureGateDefect)
	reported sync.Map
}

// NewFeatureGate returns the gate for the looper. The logger is resolved per decision, never at construction.
func NewFeatureGate(logger func() logr.Logger) FeatureGate {
	return newFeatureGate(logger)
}

func newFeatureGate(logger func() logr.Logger) *featureGate {
	g := &featureGate{
		known:   feature.IsKnownFeature,
		enabled: feature.RegistryEnabledFor,
		logger:  logger,
	}
	g.report = g.logDefect
	return g
}

func (g *featureGate) Decide(ctx context.Context, binding FeatureBinding, provider string) (FeatureGateOutcome, string) {
	outcome, reason := g.decide(ctx, binding, provider)
	if l := g.logger().V(1); l.Enabled() {
		l.Info("feature gate decided",
			feature.LogKeyKind, binding.Kind, feature.LogKeySubject, binding.Subject, feature.LogKeyFeature, binding.Feature,
			"outcome", string(outcome), feature.LogKeyReason, reason)
	}
	return outcome, reason
}

func (g *featureGate) decide(ctx context.Context, binding FeatureBinding, provider string) (FeatureGateOutcome, string) {
	if defect, isDeclaration := binding.DeclarationDefect(); isDeclaration {
		g.reportOnce(binding, defect.Code())
		return FeatureGateDisabled, binding.Err.Error()
	}

	if !feature.SupportsProvider(binding.Providers, provider) {
		return FeatureGateNotSupportedByProvider, featureGateReasonProviderNotSupported
	}

	decision := feature.ObjectGate(feature.GateInput{
		Feature:        binding.Feature,
		ObjProviders:   binding.Providers,
		RunnerProvider: provider,
		Trial:          feature.IsTrial(ctx),
		Known:          g.known(binding.Feature),
		Enabled:        g.providerEnabledFunc(ctx, binding.Feature),
	})
	if decision.IsDefect() {
		g.reportOnce(binding, gateDefectCode(decision.Cause))
	}
	if decision.On {
		return FeatureGateEnabled, decision.Reason
	}
	return FeatureGateDisabled, decision.Reason
}

func (g *featureGate) providerEnabledFunc(ctx context.Context, featureName types.FeatureName) func(provider string) bool {
	return func(provider string) bool {
		return g.enabled(ctx, featureName, provider)
	}
}

func gateDefectCode(cause feature.GateCause) string {
	if cause == feature.GateCauseUnknownFeature {
		return BindingDefectUnknownFeature.Code()
	}
	return BindingDefectUnknownKey.Code()
}

func (g *featureGate) reportOnce(binding FeatureBinding, reason string) {
	defect := featureGateDefect{kind: binding.Kind, subject: binding.Subject, feature: binding.Feature, reason: reason}
	if _, isReported := g.reported.LoadOrStore(defect, struct{}{}); isReported {
		return
	}
	g.report(defect)
}

func (g *featureGate) logDefect(d featureGateDefect) {
	g.logger().Error(nil, FeatureGateDefectEvent,
		feature.LogKeyEvent, FeatureGateDefectEvent,
		feature.LogKeyKind, d.kind,
		feature.LogKeySubject, d.subject,
		feature.LogKeyFeature, d.feature,
		feature.LogKeyReason, d.reason,
		feature.LogKeySee, feature.GuardDocPath)
}
