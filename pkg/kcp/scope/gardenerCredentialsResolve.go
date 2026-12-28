package scope

import (
	"context"

	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/util"
)

// gardenerCredentialsResolve turns the loaded gardener credentials into the provider
// subscription identity. The shoot region is used for AWS STS, so it works in every partition.
func gardenerCredentialsResolve(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	info, err := state.credentialsResolver.Resolve(ctx, state.credentials, state.shoot.Spec.Region)
	if err != nil {
		return composed.LogErrorAndReturn(
			err,
			"Error resolving gardener credentials",
			composed.StopWithRequeueDelay(util.Timing.T300000ms()),
			ctx,
		)
	}

	state.subscriptionInfo = info

	return nil, ctx
}
