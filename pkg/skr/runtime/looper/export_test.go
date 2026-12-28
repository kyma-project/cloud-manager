package looper

import (
	"context"

	"github.com/go-logr/logr"

	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

// NewFeatureGateWithEvaluator is a gate for looper's external test package: an injected evaluator and a defect reporter.
func NewFeatureGateWithEvaluator(
	enabled func(ctx context.Context, f types.FeatureName, provider string) bool,
	report func(kind BindingKind, subject string, f types.FeatureName, reason string),
) FeatureGate {
	g := newFeatureGate(logr.Discard)
	g.enabled = enabled
	g.report = func(d featureGateDefect) { report(d.kind, d.subject, d.feature, d.reason) }
	return g
}
