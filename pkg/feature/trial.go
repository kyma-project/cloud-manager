package feature

import (
	"context"

	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

// IsTrial reports whether the context carries the trial broker plan.
func IsTrial(ctx context.Context) bool {
	return NewContextReaderFromCtx(ctx).IsTrial()
}

// IsTrial reports whether the read context carries the trial broker plan.
func (r *ContextReader) IsTrial() bool {
	return r.BrokerPlan() == types.BrokerPlanTrial
}
